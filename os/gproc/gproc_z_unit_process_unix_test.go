// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build !windows

// This file tests that Process.Kill and Manager.KillAll reap the processes they kill, without
// taking the exit status away from a goroutine that is already waiting.

package gproc

import (
	"bytes"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/test/gtest"
)

// assertReaped asserts that the child process `pid` has already been reaped. The kernel
// reports ECHILD only for a child that no longer exists, a zombie is still waitable.
func assertReaped(t *gtest.T, pid int) {
	_, err := syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
	t.Assert(errors.Is(err, syscall.ECHILD), true)
}

// waitUntilWaiting blocks until another goroutine holds the lock taken by Wait, from then on
// Kill leaves the process to that goroutine.
func waitUntilWaiting(t *gtest.T, p *Process) {
	deadline := time.Now().Add(10 * time.Second)
	for p.waitMu.TryLock() {
		p.waitMu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("timeout: no goroutine is waiting for the process")
		}
		time.Sleep(time.Millisecond)
	}
}

func Test_Process_Kill_ReapsProcess(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := NewProcessCmd("sleep 60")
		pid, err := p.Start(gctx.New())
		t.AssertNil(err)
		t.AssertNil(p.Kill())
		assertReaped(t, pid)
	})
}

// A process that has exited on its own is a zombie until it is reaped.
func Test_Process_Kill_ReapsExitedProcess(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := NewProcessCmd("exit 1")
		pid, err := p.Start(gctx.New())
		t.AssertNil(err)
		// Let the process exit.
		time.Sleep(200 * time.Millisecond)
		t.AssertNil(p.Kill())
		assertReaped(t, pid)
	})
}

func Test_Process_Kill_NotStarted(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNE(NewProcessCmd("sleep 60").Kill(), nil)
	})
}

// The exit status belongs to the goroutine that is already waiting for the process,
// Kill must not take it away.
func Test_Process_Kill_KeepsExitStatusForWaiter(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for i := 0; i < 50; i++ {
			p := NewProcessCmd("sleep 60")
			pid, err := p.Start(gctx.New())
			t.AssertNil(err)

			done := make(chan error, 1)
			go func() {
				done <- p.Wait()
			}()
			waitUntilWaiting(t, p)
			t.AssertNil(p.Kill())

			var exitErr *exec.ExitError
			t.Assert(errors.As(<-done, &exitErr), true)
			t.Assert(exitErr.Sys().(syscall.WaitStatus).Signal(), syscall.SIGKILL)
			// Kill must not wait for the process again and release it, which resets the pid.
			t.Assert(p.Pid(), pid)
			assertReaped(t, pid)
		}
	})
}

// A grandchild that inherited the output pipe outlives the killed process. Kill waits for
// the process only, not for the pipe to be closed.
func Test_Process_Kill_IgnoresInheritedPipe(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		p := NewProcessCmd("sleep 5 & wait")
		p.Stdout = &bytes.Buffer{}
		pid, err := p.Start(gctx.New())
		t.AssertNil(err)
		// Let the shell start the grandchild.
		time.Sleep(200 * time.Millisecond)

		start := time.Now()
		t.AssertNil(p.Kill())
		t.AssertLT(time.Since(start), 3*time.Second)
		assertReaped(t, pid)
	})
}

// A process that is not a child of the current one cannot be waited for. Kill ignores that,
// it does not report a killed process as an error.
func Test_Process_Kill_NotChild(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// The shell exits right away and leaves the grandchild behind.
		out, err := exec.Command("sh", "-c", "sleep 60 >/dev/null 2>&1 & echo $!").Output()
		t.AssertNil(err)
		pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
		t.AssertNil(err)

		manager := NewManager()
		manager.AddProcess(pid)
		t.Assert(manager.Size(), 1)
		t.AssertNil(manager.GetProcess(pid).Kill())
		t.Assert(manager.Size(), 0)
	})
}

func Test_Manager_KillAll_ReapsProcesses(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			manager = NewManager()
			pids    []int
		)
		for i := 0; i < 3; i++ {
			p := NewProcessCmd("sleep 60")
			p.Manager = manager
			pid, err := p.Start(gctx.New())
			t.AssertNil(err)
			pids = append(pids, pid)
		}
		t.Assert(manager.Size(), 3)
		t.AssertNil(manager.KillAll())
		t.Assert(manager.Size(), 0)
		for _, pid := range pids {
			assertReaped(t, pid)
		}
	})
}
