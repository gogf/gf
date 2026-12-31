// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file executes gf subprocesses for MCP tools and captures bounded output.

package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// commandWaitDelay bounds how long Wait waits for output pipes after the process is killed.
const commandWaitDelay = 2 * time.Second

// runnerInput describes one gf subprocess invocation.
type runnerInput struct {
	Args           []string // Args holds the complete command arguments, excluding the executable name.
	Dir            string   // Dir is the resolved working directory for the process.
	Env            []string // Env lists extra environment variables appended to the process environment.
	MaxOutputBytes int      // MaxOutputBytes limits each captured output stream; zero means unlimited.
}

// runnerResult describes the outcome of one gf subprocess invocation.
type runnerResult struct {
	ExitCode        int    `json:"exitCode"`                  // ExitCode is the process exit code, or -1 when no exit code was produced.
	Stdout          string `json:"stdout"`                    // Stdout is the captured standard output.
	Stderr          string `json:"stderr"`                    // Stderr is the captured standard error.
	TimedOut        bool   `json:"timedOut"`                  // TimedOut reports whether the command exceeded its timeout.
	StdoutTruncated bool   `json:"stdoutTruncated,omitempty"` // StdoutTruncated reports whether standard output was truncated.
	StderrTruncated bool   `json:"stderrTruncated,omitempty"` // StderrTruncated reports whether standard error was truncated.
}

// commandRunner executes gf commands for tool calls.
type commandRunner interface {
	Run(ctx context.Context, input runnerInput) (runnerResult, error)
}

// osCommandRunner executes the current gf executable as a child process.
type osCommandRunner struct {
	executable string // executable is the absolute path of the gf binary.
}

// Run executes the command without a shell, with stdin closed, capturing output and honoring cancellation.
func (r *osCommandRunner) Run(ctx context.Context, input runnerInput) (runnerResult, error) {
	command := exec.CommandContext(ctx, r.executable, input.Args...)
	command.Dir = input.Dir
	if len(input.Env) > 0 {
		command.Env = append(os.Environ(), input.Env...)
	}
	command.Stdin = nil
	command.WaitDelay = commandWaitDelay
	stdout := newLimitedBuffer(input.MaxOutputBytes)
	stderr := newLimitedBuffer(input.MaxOutputBytes)
	command.Stdout = stdout
	command.Stderr = stderr

	runErr := command.Run()
	result := runnerResult{
		ExitCode:        -1,
		Stdout:          stdout.String(),
		Stderr:          stderr.String(),
		StdoutTruncated: stdout.Truncated(),
		StderrTruncated: stderr.Truncated(),
	}
	if runErr == nil {
		result.ExitCode = 0
		return result, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			result.TimedOut = true
			return result, nil
		}
		return result, ctxErr
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		result.ExitCode = exitErr.ExitCode()
		return result, nil
	}
	return result, fmt.Errorf("start gf command: %w", runErr)
}

// limitedBuffer stores output up to a byte limit and records whether more output was discarded.
type limitedBuffer struct {
	buffer    bytes.Buffer // buffer stores the retained output.
	limit     int          // limit is the maximum retained byte count; non-positive means unlimited.
	truncated bool         // truncated reports whether any output was discarded.
}

// newLimitedBuffer creates a buffer retaining at most limit bytes.
func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{
		limit: limit,
	}
}

// Write retains output up to the configured limit and reports all input as consumed.
func (b *limitedBuffer) Write(data []byte) (int, error) {
	originalLength := len(data)
	if b.limit > 0 {
		remaining := b.limit - b.buffer.Len()
		if remaining <= 0 {
			b.truncated = b.truncated || originalLength > 0
			return originalLength, nil
		}
		if len(data) > remaining {
			data = data[:remaining]
			b.truncated = true
		}
	}
	if _, err := b.buffer.Write(data); err != nil {
		return 0, err
	}
	return originalLength, nil
}

// String returns the retained output.
func (b *limitedBuffer) String() string {
	return b.buffer.String()
}

// Truncated reports whether output was discarded.
func (b *limitedBuffer) Truncated() bool {
	return b.truncated
}
