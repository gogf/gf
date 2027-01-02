// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package runstate

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestStartProcess_StreamsOutputAndExit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell script test is unix-only")
		}
		var (
			mu       sync.Mutex
			lines    []string
			exitCode = -99
			exited   bool
		)
		process, err := StartProcess(context.Background(), "sh", []string{"-c", "echo hello; echo err >&2; exit 3"}, ProcessCallbacks{
			OnLine: func(stream, line string) {
				mu.Lock()
				defer mu.Unlock()
				lines = append(lines, stream+":"+line)
			},
			OnExit: func(code int, _ error) {
				mu.Lock()
				defer mu.Unlock()
				exitCode = code
				exited = true
			},
		})
		t.AssertNil(err)
		t.AssertGT(process.PID(), 0)
		code, waitErr := process.Wait()
		t.Assert(code, 3)
		t.AssertNE(waitErr, nil)
		mu.Lock()
		defer mu.Unlock()
		t.Assert(exited, true)
		t.Assert(exitCode, 3)
		joined := strings.Join(lines, "|")
		t.Assert(strings.Contains(joined, "stdout:hello"), true)
		t.Assert(strings.Contains(joined, "stderr:err"), true)
	})
}

func TestReadProcessLines_DrainsLongLines(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		longLine := strings.Repeat("x", maxProcessLogLineBytes*2)
		input := longLine + "\nsecond\r\nlast"
		lines := make([]string, 0)
		err := readProcessLines(strings.NewReader(input), maxProcessLogLineBytes, func(line string) {
			lines = append(lines, line)
		})
		t.AssertNil(err)
		t.Assert(len(lines), 3)
		t.Assert(strings.HasSuffix(lines[0], "... (truncated)"), true)
		t.Assert(len(lines[0]) < maxProcessLogLineBytes+32, true)
		t.Assert(lines[1], "second")
		t.Assert(lines[2], "last")
	})
}

func TestManagedProcess_TerminateAndKill(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell script test is unix-only")
		}
		process, err := StartProcess(context.Background(), "sh", []string{"-c", "sleep 30"}, ProcessCallbacks{})
		t.AssertNil(err)
		t.AssertNil(process.Terminate(context.Background(), 200*time.Millisecond))
		_, waitErr := process.Wait()
		t.AssertNE(waitErr, nil)
		select {
		case <-process.Done():
		default:
			t.Fatal("process did not stop")
		}
		t.AssertNil(process.Terminate(context.Background(), time.Second))

		second, err := StartProcess(context.Background(), "sh", []string{"-c", "sleep 30"}, ProcessCallbacks{})
		t.AssertNil(err)
		t.AssertNil(second.Kill())
		select {
		case <-second.Done():
		case <-time.After(3 * time.Second):
			t.Fatal("killed process did not exit")
		}
	})
}

func TestManagedProcess_TerminatesProcessTree(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell script test is unix-only")
		}
		childPID := make(chan int, 1)
		process, err := StartProcess(context.Background(), "sh", []string{"-c", "sleep 30 & echo $!; wait"}, ProcessCallbacks{
			OnLine: func(_ string, line string) {
				if pid, parseErr := strconv.Atoi(strings.TrimSpace(line)); parseErr == nil && pid > 0 {
					select {
					case childPID <- pid:
					default:
					}
				}
			},
		})
		t.AssertNil(err)
		var pid int
		select {
		case pid = <-childPID:
		case <-time.After(3 * time.Second):
			t.Fatal("child process ID was not reported")
		}
		t.Assert(processAlive(pid), true)
		t.AssertNil(process.Terminate(context.Background(), 200*time.Millisecond))
		_, waitErr := process.Wait()
		t.AssertNE(waitErr, nil)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if !processAlive(pid) {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Assert(processAlive(pid), false)
	})
}

func TestManagedProcess_TerminateEscalatesToKill(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell script test is unix-only")
		}
		ready := make(chan struct{}, 1)
		process, err := StartProcess(context.Background(), "sh", []string{"-c", "trap '' TERM; echo ready; sleep 30"}, ProcessCallbacks{
			OnLine: func(_ string, line string) {
				if strings.TrimSpace(line) == "ready" {
					select {
					case ready <- struct{}{}:
					default:
					}
				}
			},
		})
		t.AssertNil(err)
		select {
		case <-ready:
		case <-time.After(3 * time.Second):
			t.Fatal("shell did not arm signal trap")
		}
		started := time.Now()
		t.AssertNil(process.Terminate(context.Background(), 150*time.Millisecond))
		t.AssertGT(time.Since(started), 100*time.Millisecond)
		_, waitErr := process.Wait()
		t.AssertNE(waitErr, nil)
	})
}

func TestManagedProcess_ContextCancellationAndErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell script test is unix-only")
		}
		ctx, cancel := context.WithCancel(context.Background())
		process, err := StartProcess(ctx, "sh", []string{"-c", "sleep 30"}, ProcessCallbacks{})
		t.AssertNil(err)
		cancel()
		select {
		case <-process.Done():
		case <-time.After(3 * time.Second):
			t.Fatal("process did not exit after context cancellation")
		}

		_, err = StartProcess(context.Background(), "/non/existent/binary", nil, ProcessCallbacks{})
		t.AssertNE(err, nil)
	})
}

func TestManagedProcess_DoneClosesWhenChildHoldsPipe(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			t.Skip("shell script test is unix-only")
		}
		// The shell exits immediately, but the background child inherits and holds stdout/stderr open.
		process, err := StartProcess(context.Background(), "sh", []string{"-c", "echo parent; sleep 4 &"}, ProcessCallbacks{})
		t.AssertNil(err)
		select {
		case <-process.Done():
		case <-time.After(processWaitDelay + 3*time.Second):
			t.Fatal("Done did not close while a child process still held the output pipe")
		}
	})
}

func TestManagedProcess_NilReceiver(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var process *ManagedProcess
		t.Assert(process.PID(), 0)
		select {
		case <-process.Done():
		default:
			t.Fatal("nil process Done channel should be closed")
		}
		code, err := process.Wait()
		t.Assert(code, 0)
		t.AssertNil(err)
		t.AssertNil(process.Terminate(context.Background(), time.Second))
		t.AssertNil(process.Kill())
	})
}
