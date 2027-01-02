// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file manages application child processes, output streaming and process-tree termination.

package runstate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

const (
	// maxProcessLogLineBytes bounds one scanned application output line.
	maxProcessLogLineBytes = 1024 * 1024
	// processWaitDelay bounds Wait after a process is cancelled.
	processWaitDelay = 2 * time.Second
	// defaultTerminateGrace is the default graceful stop duration.
	defaultTerminateGrace = 5 * time.Second
	// terminateWaitTimeout bounds waiting for a killed process to exit.
	terminateWaitTimeout = 2 * time.Second
)

// ProcessCallbacks receives streamed application output and exit notifications.
type ProcessCallbacks struct {
	OnLine func(stream, line string)     // OnLine receives each stdout or stderr line.
	OnExit func(exitCode int, err error) // OnExit runs once after the process exits.
}

// ManagedProcess is a child application process with streamed output and tree cleanup.
type ManagedProcess struct {
	cmd      *exec.Cmd     // cmd is the underlying command.
	pid      int           // pid is the child process ID.
	done     chan struct{} // done closes after the process exits and is reaped.
	mu       sync.Mutex    // mu protects exitCode and exitErr.
	exitCode int           // exitCode is the process exit code.
	exitErr  error         // exitErr is the raw wait error.
}

// StartProcess starts a child process and streams its stdout and stderr lines.
func StartProcess(ctx context.Context, binary string, args []string, callbacks ProcessCallbacks) (*ManagedProcess, error) {
	return StartProcessInDir(ctx, "", binary, args, callbacks)
}

// StartProcessInDir starts a child process in dir and streams its stdout and stderr lines.
func StartProcessInDir(ctx context.Context, dir, binary string, args []string, callbacks ProcessCallbacks) (*ManagedProcess, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	command := exec.CommandContext(ctx, binary, args...)
	if dir != "" {
		command.Dir = dir
	}
	configureProcess(command)
	command.WaitDelay = processWaitDelay
	command.Cancel = func() error {
		if command.Process == nil {
			return nil
		}
		return forceStopProcess(command.Process.Pid)
	}
	stdoutWriter := newProcessLineWriter(maxProcessLogLineBytes, func(line string) {
		if callbacks.OnLine != nil {
			callbacks.OnLine(string(LogStreamStdout), line)
		}
	})
	stderrWriter := newProcessLineWriter(maxProcessLogLineBytes, func(line string) {
		if callbacks.OnLine != nil {
			callbacks.OnLine(string(LogStreamStderr), line)
		}
	})
	command.Stdout = stdoutWriter
	command.Stderr = stderrWriter
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start application process: %w", err)
	}
	process := &ManagedProcess{
		cmd:  command,
		pid:  command.Process.Pid,
		done: make(chan struct{}),
	}
	go func() {
		waitErr := command.Wait()
		stdoutWriter.Flush()
		stderrWriter.Flush()
		exitCode := 0
		if command.ProcessState != nil {
			exitCode = command.ProcessState.ExitCode()
		}
		if waitErr != nil {
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else if command.ProcessState == nil {
				exitCode = -1
			}
		}
		process.mu.Lock()
		process.exitCode = exitCode
		process.exitErr = waitErr
		process.mu.Unlock()
		if callbacks.OnExit != nil {
			callbacks.OnExit(exitCode, waitErr)
		}
		close(process.done)
	}()
	return process, nil
}

// processLineWriter splits streamed output into lines while draining arbitrarily
// long lines and truncating only the retained content, so a child never blocks on
// a full pipe when it writes a line larger than the configured maximum.
type processLineWriter struct {
	mu           sync.Mutex // mu protects line and truncated from concurrent Write and Flush calls.
	maxLineBytes int        // maxLineBytes bounds one retained output line.
	emit         func(string)
	line         []byte // line buffers the current incomplete line.
	truncated    bool   // truncated reports whether the current line exceeded maxLineBytes.
}

// newProcessLineWriter creates a line writer that emits complete lines to emit.
func newProcessLineWriter(maxLineBytes int, emit func(string)) *processLineWriter {
	return &processLineWriter{
		maxLineBytes: maxLineBytes,
		emit:         emit,
		line:         make([]byte, 0, 1024),
	}
}

// Write buffers p and emits every completed line.
func (w *processLineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, char := range p {
		if char == '\n' {
			w.emitLineLocked()
			continue
		}
		if len(w.line) < w.maxLineBytes {
			w.line = append(w.line, char)
		} else {
			w.truncated = true
		}
	}
	return len(p), nil
}

// Flush emits any buffered trailing line without a newline terminator.
func (w *processLineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emitLineLocked()
}

// emitLineLocked emits the current line and resets the buffer.
func (w *processLineWriter) emitLineLocked() {
	line := w.line
	if len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	if w.truncated {
		line = append(append([]byte{}, line...), "... (truncated)"...)
	}
	if len(line) > 0 || w.truncated {
		w.emit(string(line))
	}
	w.line = w.line[:0]
	w.truncated = false
}

// readProcessLines emits newline-delimited output lines while draining arbitrarily
// long lines, truncating only the retained content so the child never blocks on a
// full pipe when it writes a line larger than maxLineBytes.
func readProcessLines(reader io.Reader, maxLineBytes int, emit func(string)) error {
	writer := newProcessLineWriter(maxLineBytes, emit)
	if _, err := io.Copy(writer, reader); err != nil {
		return err
	}
	writer.Flush()
	return nil
}

// PID returns the child process ID.
func (p *ManagedProcess) PID() int {
	if p == nil {
		return 0
	}
	return p.pid
}

// Done returns a channel closed after the process exits.
func (p *ManagedProcess) Done() <-chan struct{} {
	if p == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return p.done
}

// Wait blocks until the process exits and returns its exit code and wait error.
func (p *ManagedProcess) Wait() (int, error) {
	if p == nil {
		return 0, nil
	}
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exitCode, p.exitErr
}

// Terminate stops the process tree with a graceful signal followed by forced kill.
func (p *ManagedProcess) Terminate(ctx context.Context, grace time.Duration) error {
	if p == nil || p.pid <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-p.done:
		return nil
	default:
	}
	if grace <= 0 {
		grace = defaultTerminateGrace
	}
	if err := gracefulStopProcess(p.pid); err != nil {
		select {
		case <-p.done:
			return nil
		default:
		}
	}
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-p.done:
		return nil
	case <-timer.C:
	case <-ctx.Done():
	}
	if err := forceStopProcess(p.pid); err != nil {
		select {
		case <-p.done:
			return nil
		default:
			return err
		}
	}
	waitTimer := time.NewTimer(terminateWaitTimeout)
	defer waitTimer.Stop()
	select {
	case <-p.done:
		return nil
	case <-waitTimer.C:
		return fmt.Errorf("application process %d did not exit after termination", p.pid)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Kill force-stops the process tree without waiting for graceful exit.
func (p *ManagedProcess) Kill() error {
	if p == nil || p.pid <= 0 {
		return nil
	}
	select {
	case <-p.done:
		return nil
	default:
	}
	return forceStopProcess(p.pid)
}

// ForceKillProcess force-stops a PID that is the leader of a managed process group.
// When the PID is not a group leader it is killed individually.
func ForceKillProcess(pid int) error {
	if pid <= 0 {
		return nil
	}
	return forceStopProcess(pid)
}
