// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"

	"github.com/gogf/gf/cmd/gf/v2/internal/runstate"
)

// fakeRunProcess simulates an application process in run lifecycle tests.
type fakeRunProcess struct {
	mu         sync.Mutex
	pid        int
	done       chan struct{}
	finishOnce sync.Once
	terminated bool
	killed     bool
	waitCode   int
	waitErr    error
}

// newFakeRunProcess creates a fake process with the given PID.
func newFakeRunProcess(pid int) *fakeRunProcess {
	return &fakeRunProcess{
		pid:  pid,
		done: make(chan struct{}),
	}
}

// PID returns the fake process ID.
func (p *fakeRunProcess) PID() int {
	return p.pid
}

// Done returns the channel closed when the fake process finishes.
func (p *fakeRunProcess) Done() <-chan struct{} {
	return p.done
}

// Wait waits for the fake process to finish.
func (p *fakeRunProcess) Wait() (int, error) {
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.waitCode, p.waitErr
}

// Terminate marks the fake process as terminated and finishes it.
func (p *fakeRunProcess) Terminate(_ context.Context, _ time.Duration) error {
	p.mu.Lock()
	p.terminated = true
	p.mu.Unlock()
	p.finish(0, nil)
	return nil
}

// Kill marks the fake process as killed and finishes it.
func (p *fakeRunProcess) Kill() error {
	p.mu.Lock()
	p.killed = true
	p.mu.Unlock()
	p.finish(0, nil)
	return nil
}

// finish completes the fake process exactly once.
func (p *fakeRunProcess) finish(code int, err error) {
	p.finishOnce.Do(func() {
		p.mu.Lock()
		p.waitCode = code
		p.waitErr = err
		p.mu.Unlock()
		close(p.done)
	})
}

// callbackRunProcess invokes a hook when Terminate is called.
type callbackRunProcess struct {
	*fakeRunProcess
	onTerminate func()
}

// Terminate records the hook before delegating to the fake process.
func (p *callbackRunProcess) Terminate(ctx context.Context, grace time.Duration) error {
	if p.onTerminate != nil {
		p.onTerminate()
	}
	return p.fakeRunProcess.Terminate(ctx, grace)
}

// wasTerminated reports whether Terminate was called.
func (p *fakeRunProcess) wasTerminated() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.terminated
}

func TestRunApp_RebuildRestartAndCrash(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Setenv("TMPDIR", t.TempDir())
		root := t.TempDir()
		manager := runstate.NewManager(root)
		app := &cRunApp{
			File:          "main.go",
			Args:          "server -p 8080",
			WorkspaceRoot: root,
			State:         manager,
		}
		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{Success: true, ExitCode: 0, Output: "build ok"}, nil
		}
		var (
			procs     []*fakeRunProcess
			callbacks []runstate.ProcessCallbacks
			started   [][]string
		)
		nextPID := 100
		app.startFunc = func(_ context.Context, _ string, args []string, cb runstate.ProcessCallbacks) (runProcess, error) {
			proc := newFakeRunProcess(nextPID)
			nextPID++
			procs = append(procs, proc)
			callbacks = append(callbacks, cb)
			started = append(started, append([]string{}, args...))
			return proc, nil
		}

		outputPath := filepath.Join(root, "app")
		app.Rebuild(context.Background(), outputPath)
		status := manager.Status()
		t.Assert(status.Phase, runstate.PhaseRunning)
		t.Assert(status.PID, 100)
		t.Assert(status.Port, 8080)
		t.Assert(status.RestartCount, 0)
		t.Assert(status.Build.Success, true)
		t.Assert(started[0], []string{"server", "-p", "8080"})

		page := manager.Logs(0, 100)
		messages := make([]string, 0, len(page.Entries))
		sources := make([]string, 0, len(page.Entries))
		for _, entry := range page.Entries {
			messages = append(messages, entry.Message)
			sources = append(sources, string(entry.Source))
		}
		joined := strings.Join(messages, "\n")
		t.Assert(strings.Contains(joined, "build: main.go"), true)
		t.Assert(strings.Contains(joined, "build ok"), true)
		t.Assert(strings.Contains(joined, "run: "+outputPath), true)
		t.Assert(strings.Contains(strings.Join(sources, ","), "build"), true)

		app.Rebuild(context.Background(), outputPath)
		status = manager.Status()
		t.Assert(status.PID, 101)
		t.Assert(status.RestartCount, 1)
		t.Assert(procs[0].wasTerminated(), true)

		procs[1].finish(2, errors.New("exit status 2"))
		callbacks[1].OnExit(2, errors.New("exit status 2"))
		status = manager.Status()
		t.Assert(status.Phase, runstate.PhaseCrashed)
		t.Assert(status.PID, 0)
		t.Assert(strings.Contains(status.LastError, "exit status 2"), true)

		app.Rebuild(context.Background(), outputPath)
		status = manager.Status()
		t.Assert(status.Phase, runstate.PhaseRunning)
		t.Assert(status.PID, 102)
		t.Assert(status.RestartCount, 2)
	})
}

func TestRunApp_DetectedPortPreserved(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		manager := runstate.NewManager(root)
		app := &cRunApp{
			File:          "main.go",
			Args:          "server",
			WorkspaceRoot: root,
			State:         manager,
		}
		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{Success: true, ExitCode: 0}, nil
		}
		app.startFunc = func(_ context.Context, _ string, _ []string, cb runstate.ProcessCallbacks) (runProcess, error) {
			// Simulate the application printing its listen port before StartProcess returns.
			cb.OnLine("stdout", "Server started at :9090")
			return newFakeRunProcess(42), nil
		}
		app.Rebuild(context.Background(), filepath.Join(root, "app"))
		status := manager.Status()
		t.Assert(status.Phase, runstate.PhaseRunning)
		t.Assert(status.PID, 42)
		t.Assert(status.Port, 9090)
	})
}

// TestRunApp_ReloadIgnoresOldPort covers late output during the build and shutdown.
func TestRunApp_ReloadIgnoresOldPort(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			root = t.TempDir()
			app  = &cRunApp{File: "main.go", WorkspaceRoot: root, State: runstate.NewManager(root)}
			old  runstate.ProcessCallbacks
		)
		app.buildFunc = func(context.Context, string) (runstate.BuildResult, error) {
			if old.OnLine != nil {
				old.OnLine("stdout", "Server started at :8080")
			}
			return runstate.BuildResult{Success: true}, nil
		}
		app.startFunc = func(_ context.Context, _ string, _ []string, cb runstate.ProcessCallbacks) (runProcess, error) {
			if old.OnLine != nil {
				return newFakeRunProcess(43), nil
			}
			old = cb
			return &callbackRunProcess{
				fakeRunProcess: newFakeRunProcess(42),
				onTerminate:    func() { cb.OnLine("stdout", "Server started at :9090") },
			}, nil
		}
		app.Rebuild(context.Background(), filepath.Join(root, "app"))
		app.Rebuild(context.Background(), filepath.Join(root, "app"))
		t.Assert(app.State.Status().PID, 43)
		t.Assert(app.State.Status().Port, 0)
		old.OnLine("stdout", "Server started at :7070")
		t.Assert(app.State.Status().Port, 0)
	})
}

func TestRunApp_ExitBeforeAttachStaysCrashed(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		manager := runstate.NewManager(root)
		app := &cRunApp{
			File:          "main.go",
			Args:          "server",
			WorkspaceRoot: root,
			State:         manager,
		}
		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{Success: true, ExitCode: 0}, nil
		}
		app.startFunc = func(_ context.Context, _ string, _ []string, cb runstate.ProcessCallbacks) (runProcess, error) {
			proc := newFakeRunProcess(43)
			// Simulate the process exiting before Rebuild attaches and marks it running.
			cb.OnExit(2, errors.New("exit status 2"))
			return proc, nil
		}
		app.Rebuild(context.Background(), filepath.Join(root, "app"))
		status := manager.Status()
		t.Assert(status.Phase, runstate.PhaseCrashed)
		t.Assert(status.PID, 0)
		t.Assert(strings.Contains(status.LastError, "exit status 2"), true)
	})
}

func TestRunApp_BuildFailure(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		manager := runstate.NewManager(root)
		app := &cRunApp{
			File:          "main.go",
			WorkspaceRoot: root,
			State:         manager,
		}
		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{
				Success:  false,
				ExitCode: 1,
				Output:   "main.go:5:2: undefined: x\n",
			}, errors.New("exit status 1")
		}
		startCalled := false
		app.startFunc = func(_ context.Context, _ string, _ []string, _ runstate.ProcessCallbacks) (runProcess, error) {
			startCalled = true
			return newFakeRunProcess(1), nil
		}
		app.Rebuild(context.Background(), filepath.Join(root, "app"))
		status := manager.Status()
		t.Assert(status.Phase, runstate.PhaseCrashed)
		t.Assert(status.LastError, "build failed")
		t.Assert(status.Build.Success, false)
		t.Assert(status.Build.ExitCode, 1)
		t.Assert(len(status.Build.Errors), 1)
		t.Assert(status.Build.Errors[0], runstate.BuildError{
			File:    "main.go",
			Line:    5,
			Column:  2,
			Message: "undefined: x",
		})
		t.Assert(startCalled, false)
		page := manager.Logs(0, 100)
		foundOutput := false
		for _, entry := range page.Entries {
			if entry.Source == runstate.LogSourceBuild && strings.Contains(entry.Message, "undefined: x") {
				foundOutput = true
			}
		}
		t.Assert(foundOutput, true)
	})
}

func TestRunApp_BuildFailureKeepsPreviousProcess(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		manager := runstate.NewManager(root)
		app := &cRunApp{
			File:          "main.go",
			WorkspaceRoot: root,
			State:         manager,
		}
		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{Success: true, ExitCode: 0}, nil
		}
		var proc *fakeRunProcess
		app.startFunc = func(_ context.Context, _ string, _ []string, _ runstate.ProcessCallbacks) (runProcess, error) {
			proc = newFakeRunProcess(42)
			return proc, nil
		}
		outputPath := filepath.Join(root, "app")
		app.Rebuild(context.Background(), outputPath)
		t.Assert(manager.Status().PID, 42)

		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{
				Success:  false,
				ExitCode: 1,
				Output:   "main.go:1:1: syntax error\n",
			}, errors.New("exit status 1")
		}
		app.Rebuild(context.Background(), outputPath)
		status := manager.Status()
		t.Assert(proc.wasTerminated(), false)
		t.Assert(status.Phase, runstate.PhaseRunning)
		t.Assert(status.PID, 42)
		t.Assert(status.LastError, "build failed")
		t.Assert(status.Build.Success, false)
		t.Assert(len(status.Build.Errors), 1)
	})
}

// TestRunApp_ExitDuringFailedBuild verifies that a detached process cannot be restored.
func TestRunApp_ExitDuringFailedBuild(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			root = t.TempDir()
			app  = &cRunApp{File: "main.go", WorkspaceRoot: root, State: runstate.NewManager(root)}
			proc = newFakeRunProcess(42)
		)
		app.process = proc
		app.generation = 1
		app.State.MarkProcessStarted(proc.PID(), 8080)
		app.buildFunc = func(context.Context, string) (runstate.BuildResult, error) {
			app.handleProcessExit(1, 1, errors.New("exited"))
			return runstate.BuildResult{ExitCode: 1}, errors.New("build failed")
		}
		app.Rebuild(context.Background(), filepath.Join(root, "app"))
		t.Assert(app.State.Status().PID, 0)
		t.Assert(app.State.Status().Phase, runstate.PhaseCrashed)
	})
}

func TestRunApp_StartFailure(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		manager := runstate.NewManager(root)
		app := &cRunApp{
			File:          "main.go",
			WorkspaceRoot: root,
			State:         manager,
		}
		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{Success: true, ExitCode: 0}, nil
		}
		app.startFunc = func(_ context.Context, _ string, _ []string, _ runstate.ProcessCallbacks) (runProcess, error) {
			return nil, errors.New("start failed")
		}
		app.Rebuild(context.Background(), filepath.Join(root, "app"))
		status := manager.Status()
		t.Assert(status.Phase, runstate.PhaseCrashed)
		t.Assert(strings.Contains(status.LastError, "start failed"), true)
	})
}

func TestRunApp_StopTerminatesBeforeCancel(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		manager := runstate.NewManager(root)
		app := &cRunApp{
			File:          "main.go",
			WorkspaceRoot: root,
			State:         manager,
			stopCh:        make(chan struct{}),
		}
		canceled := false
		app.cancel = func() {
			canceled = true
		}
		proc := newFakeRunProcess(7)
		terminatedBeforeCancel := false
		app.process = &callbackRunProcess{
			fakeRunProcess: proc,
			onTerminate: func() {
				terminatedBeforeCancel = !canceled
			},
		}
		app.Stop(context.Background())
		t.Assert(terminatedBeforeCancel, true)
		t.Assert(canceled, true)
		t.Assert(manager.Status().Phase, runstate.PhaseStopped)
	})
}

func TestRunApp_StopCleansResources(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Setenv("TMPDIR", t.TempDir())
		root := t.TempDir()
		manager := runstate.NewManager(root)
		lock, err := runstate.AcquireLock(root, manager.Status().SessionID)
		t.AssertNil(err)
		outputPath := filepath.Join(root, "app")
		t.AssertNil(os.WriteFile(outputPath, []byte("binary"), 0o755))
		app := &cRunApp{
			File:          "main.go",
			WorkspaceRoot: root,
			State:         manager,
			outputPath:    outputPath,
			lock:          lock,
			stopCh:        make(chan struct{}),
		}
		app.buildFunc = func(_ context.Context, _ string) (runstate.BuildResult, error) {
			return runstate.BuildResult{Success: true}, nil
		}
		var proc *fakeRunProcess
		app.startFunc = func(_ context.Context, _ string, _ []string, _ runstate.ProcessCallbacks) (runProcess, error) {
			proc = newFakeRunProcess(1)
			return proc, nil
		}
		app.Rebuild(context.Background(), outputPath)
		app.Stop(context.Background())
		t.Assert(proc.wasTerminated(), true)
		t.Assert(manager.Status().Phase, runstate.PhaseStopped)
		_, err = os.Stat(outputPath)
		t.Assert(os.IsNotExist(err), true)
		_, err = os.Stat(runstate.LockPath(root))
		t.Assert(os.IsNotExist(err), true)
		select {
		case <-app.stopCh:
		default:
			t.Fatal("stop channel was not closed")
		}
		// A second Stop call is a no-op.
		app.Stop(context.Background())
	})
}

func TestRunApp_WatchIgnoreRules(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		outputPath := filepath.Join(root, "app")
		t.Assert(shouldIgnoreWatchEvent(outputPath, root, outputPath, defaultIgnorePatterns), true)
		t.Assert(shouldIgnoreWatchEvent(filepath.Join(root, "tmp", "main.go"), root, outputPath, defaultIgnorePatterns), true)
		t.Assert(shouldIgnoreWatchEvent(filepath.Join(root, ".codebuddy", "main.go"), root, outputPath, defaultIgnorePatterns), true)
		t.Assert(shouldIgnoreWatchEvent(filepath.Join(root, ".claude", "main.go"), root, outputPath, defaultIgnorePatterns), true)
		t.Assert(shouldIgnoreWatchEvent(filepath.Join(root, "internal", "main.go~"), root, outputPath, defaultIgnorePatterns), true)
		t.Assert(shouldIgnoreWatchEvent(filepath.Join(root, "internal", "main.go"), root, outputPath, defaultIgnorePatterns), false)
		t.Assert(shouldIgnoreWatchEvent(filepath.Join(root, "..", "outside.go"), root, outputPath, defaultIgnorePatterns), false)

		app := &cRunApp{}
		t.Assert(len(app.effectiveIgnorePatterns()) > 0, true)
		app.IgnorePatterns = []string{"custom"}
		t.Assert(app.effectiveIgnorePatterns(), []string{"custom"})
		t.Assert(isIgnoredDirName("tmp", defaultIgnorePatterns), true)
		t.Assert(isIgnoredDirName("temp", defaultIgnorePatterns), true)
		t.Assert(isIgnoredDirName(".codebuddy", defaultIgnorePatterns), true)
	})
}
