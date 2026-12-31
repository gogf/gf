// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2/test/gtest"

	"github.com/gogf/gf/cmd/gf/v2/internal/runstate"
)

// fakeRunProcess implements runProcessHandle for run tool tests.
type fakeRunProcess struct {
	mu             sync.Mutex
	once           sync.Once
	pid            int
	done           chan struct{}
	exitCode       int
	waitErr        error
	terminateCalls int
	killCalls      int
	terminateErr   error
}

// newFakeRunProcess creates a fake run process with an open done channel.
func newFakeRunProcess(pid int) *fakeRunProcess {
	return &fakeRunProcess{
		pid:  pid,
		done: make(chan struct{}),
	}
}

// PID returns the fake process identifier.
func (p *fakeRunProcess) PID() int {
	return p.pid
}

// Done returns the channel closed after the fake process exits.
func (p *fakeRunProcess) Done() <-chan struct{} {
	return p.done
}

// Wait waits for the fake process to exit and returns its result.
func (p *fakeRunProcess) Wait() (int, error) {
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exitCode, p.waitErr
}

// finish records exit values and closes the done channel once.
func (p *fakeRunProcess) finish(exitCode int, waitErr error) {
	p.mu.Lock()
	p.exitCode = exitCode
	p.waitErr = waitErr
	p.mu.Unlock()
	p.once.Do(func() {
		close(p.done)
	})
}

// Terminate records the call and finishes the fake process.
func (p *fakeRunProcess) Terminate(_ context.Context, _ time.Duration) error {
	p.mu.Lock()
	p.terminateCalls++
	terminateErr := p.terminateErr
	p.mu.Unlock()
	if terminateErr != nil {
		return terminateErr
	}
	p.finish(0, nil)
	return nil
}

// Kill records the call and finishes the fake process.
func (p *fakeRunProcess) Kill() error {
	p.mu.Lock()
	p.killCalls++
	p.mu.Unlock()
	p.finish(-1, errors.New("killed"))
	return nil
}

// terminateCount returns the number of Terminate calls.
func (p *fakeRunProcess) terminateCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.terminateCalls
}

// isolateRunTestTempDir points discovery paths at a per-test temporary directory.
func isolateRunTestTempDir(t *gtest.T) string {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	return dir
}

// newRunTestServer creates a synthetic MCP server with a custom run starter.
func newRunTestServer(t *gtest.T, starter runProcessStarter, timeout time.Duration) *Server {
	server, err := NewServer(Config{
		Command:        newTestCommandTree(t),
		Root:           t.TempDir(),
		Version:        "test",
		Timeout:        timeout,
		MaxOutputBytes: 256,
		runner:         &fakeRunner{},
		allowlist:      newTestAllowlist(),
		runStarter:     starter,
	})
	t.AssertNil(err)
	return server
}

// callRunTestTool invokes a run tool directly and returns its response and error flag.
func callRunTestTool(t *gtest.T, server *Server, name, arguments string) (toolResponse, bool) {
	definition, ok := server.runTools[name]
	t.Assert(ok, true)
	return server.callRunTool(context.Background(), definition, json.RawMessage(arguments))
}

func TestRunTools_ContractsAndAnnotations(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		server := newRunTestServer(t, nil, time.Second)
		t.Assert(len(server.runTools), 4)

		startTool := server.runTools[runStartTool]
		t.Assert(startTool.Name, runStartTool)
		startAnnotations := startTool.annotations()
		t.Assert(startAnnotations.ReadOnlyHint, false)
		t.Assert(startAnnotations.DestructiveHint != nil && *startAnnotations.DestructiveHint, true)
		t.Assert(startAnnotations.OpenWorldHint != nil && *startAnnotations.OpenWorldHint, true)

		statusTool := server.runTools[runStatusTool]
		statusAnnotations := statusTool.annotations()
		t.Assert(statusAnnotations.ReadOnlyHint, true)
		t.Assert(statusAnnotations.DestructiveHint != nil && !*statusAnnotations.DestructiveHint, true)

		logsAnnotations := server.runTools[runLogsTool].annotations()
		t.Assert(logsAnnotations.ReadOnlyHint, true)
		t.Assert(logsAnnotations.DestructiveHint != nil && !*logsAnnotations.DestructiveHint, true)

		stopAnnotations := server.runTools[runStopTool].annotations()
		t.Assert(stopAnnotations.DestructiveHint != nil && *stopAnnotations.DestructiveHint, true)
		t.Assert(stopAnnotations.OpenWorldHint != nil && *stopAnnotations.OpenWorldHint, false)

		startSchema := server.runTools[runStartTool].inputSchema()
		required, ok := startSchema["required"].([]string)
		t.Assert(ok, true)
		t.Assert(required, []string{runFileArgument})
		properties, ok := startSchema["properties"].(map[string]any)
		t.Assert(ok, true)
		_, hasFile := properties[runFileArgument]
		t.Assert(hasFile, true)
		_, hasWorkingDir := properties[workingDirectoryArgument]
		t.Assert(hasWorkingDir, true)

		logsSchema := server.runTools[runLogsTool].inputSchema()
		logsProperties, ok := logsSchema["properties"].(map[string]any)
		t.Assert(ok, true)
		_, hasCursor := logsProperties[runCursorArgument]
		t.Assert(hasCursor, true)
		_, hasLimit := logsProperties[runLimitArgument]
		t.Assert(hasLimit, true)

		contracts := server.ToolContracts()
		foundStart := false
		for _, contract := range contracts {
			if contract.Name == runStartTool {
				foundStart = true
				t.Assert(contract.Annotations != nil, true)
			}
		}
		t.Assert(foundStart, true)

		response, isError := callRunTestTool(t, server, runStartTool, `{"FILE":"../main.go","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "outside the allowed root"), true)

		response, isError = callRunTestTool(t, server, runStartTool, `{"FILE":"  ","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "must not be empty"), true)

		response, isError = callRunTestTool(t, server, runStartTool, `{"cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, `missing required argument "FILE"`), true)

		response, isError = callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","unknown":true}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, `unknown argument "unknown"`), true)

		response, isError = callRunTestTool(t, server, runStatusTool, `{"taskId":123}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, `argument "taskId" must be a string`), true)

		response, isError = callRunTestTool(t, server, runStatusTool, `{"taskId":null}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "no active gf run session"), true)

		response, isError = callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","path":"../bin","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "output path"), true)

		response, isError = callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","watchPaths":"internal,../outside","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "watch path"), true)

		response, isError = callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","extra":"-o /tmp/outside","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "unsupported go build option"), true)

		t.Assert(sharedRunHTTPClient() == sharedRunHTTPClient(), true)
	})
}

func TestRunTools_ManagedLifecycle(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var (
			manager      *runstate.Manager
			control      *runstate.ControlServer
			fakeProc     *fakeRunProcess
			startedArgs  []string
			startedDir   string
			startedCount int
		)
		starter := func(_ context.Context, _ string, args []string, dir string, callbacks runstate.ProcessCallbacks) (runProcessHandle, error) {
			startedCount++
			startedArgs = append([]string{}, args...)
			startedDir = dir
			fakeProc = newFakeRunProcess(os.Getpid())
			if callbacks.OnLine != nil {
				callbacks.OnLine("stdout", "starting fake run")
			}
			manager = runstate.NewManager(dir)
			manager.MarkProcessStarted(0, 8080)
			manager.AppendLog("app", "stdout", "first line")
			var err error
			control, err = runstate.StartControl(runstate.ControlOptions{
				Root:    dir,
				Manager: manager,
				Stop: func(_ context.Context) error {
					manager.MarkStopped()
					manager.AppendLog("run", "info", "stopped")
					fakeProc.finish(0, nil)
					return nil
				},
			})
			if err != nil {
				return nil, err
			}
			return fakeProc, nil
		}
		server := newRunTestServer(t, starter, time.Second)
		rootDir := server.workspace.root
		t.AssertNil(os.WriteFile(filepath.Join(rootDir, "main.go"), []byte("package main"), 0o644))
		defer func() {
			if control != nil {
				t.AssertNil(control.Close(context.Background()))
			}
		}()

		started := time.Now()
		response, isError := callRunTestTool(t, server, runStartTool, `{
			"FILE":"main.go",
			"path":"bin",
			"extra":"-mod=vendor -trimpath",
			"args":"server -p 8080",
			"watchPaths":"internal,api",
			"ignorePatterns":".git,tmp",
			"cwd":"."
		}`)
		t.Assert(isError, false)
		t.Assert(time.Since(started) < time.Second, true)
		t.Assert(startedCount, 1)
		t.Assert(startedDir, rootDir)
		t.Assert(startedArgs, []string{
			"run",
			"-control=true",
			"-path=bin",
			"-extra=-mod=vendor -trimpath",
			"-args=server -p 8080",
			"-watchPaths=internal,api",
			"-ignorePatterns=.git,tmp",
			"main.go",
		})
		t.Assert(response.ExitCode, 0)
		t.AssertNE(response.TaskID, "")
		t.AssertNE(response.Run, nil)
		t.Assert(response.Run.Phase, runstate.PhaseRunning)
		t.Assert(response.Run.Port, 8080)
		taskID := response.TaskID

		// A second start for the same workspace is rejected without spawning another process.
		duplicate, duplicateErr := callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","cwd":"."}`)
		t.Assert(duplicateErr, true)
		t.Assert(strings.Contains(duplicate.Error, "already active"), true)
		t.Assert(duplicate.TaskID, taskID)
		t.Assert(startedCount, 1)

		manager.MarkProcessStarted(0, 9090)
		manager.AppendLog("app", "stdout", "second line")
		statusResponse, statusErr := callRunTestTool(t, server, runStatusTool, `{"taskId":"`+taskID+`"}`)
		t.Assert(statusErr, false)
		t.AssertNE(statusResponse.Run, nil)
		t.Assert(statusResponse.TaskID, taskID)
		t.Assert(statusResponse.Run.Port, 9090)
		t.Assert(statusResponse.Run.RestartCount, 1)

		buildOutput := "main.go:3:2: undefined: missingSymbol"
		manager.CompleteBuild(runstate.BuildResult{
			Success:  false,
			ExitCode: 1,
			Output:   buildOutput,
			Errors:   runstate.ParseBuildErrors(buildOutput),
		})
		statusResponse, statusErr = callRunTestTool(t, server, runStatusTool, `{"taskId":"`+taskID+`"}`)
		t.Assert(statusErr, false)
		t.Assert(statusResponse.Run.Phase, runstate.PhaseCrashed)
		t.Assert(statusResponse.Run.LastError, "build failed")
		t.Assert(statusResponse.Run.Build.Success, false)
		t.Assert(len(statusResponse.Run.Build.Errors), 1)
		t.Assert(statusResponse.Run.Build.Errors[0].File, "main.go")
		t.Assert(statusResponse.Run.Build.Errors[0].Line, 3)
		t.Assert(statusResponse.Run.Build.Errors[0].Column, 2)

		logsResponse, logsErr := callRunTestTool(t, server, runLogsTool, `{"taskId":"`+taskID+`","cursor":0,"limit":1}`)
		t.Assert(logsErr, false)
		t.AssertNE(logsResponse.Logs, nil)
		t.Assert(len(logsResponse.Logs.Entries), 1)
		t.Assert(logsResponse.Logs.Entries[0].Message, "first line")
		t.Assert(logsResponse.Logs.NextCursor, int64(1))
		t.Assert(logsResponse.Logs.LastCursor, int64(2))

		logsResponse, logsErr = callRunTestTool(t, server, runLogsTool, `{"cwd":".","cursor":1}`)
		t.Assert(logsErr, false)
		t.Assert(len(logsResponse.Logs.Entries), 1)
		t.Assert(logsResponse.Logs.Entries[0].Message, "second line")
		t.Assert(logsResponse.Logs.NextCursor, int64(2))

		logsResponse, logsErr = callRunTestTool(t, server, runLogsTool, `{"taskId":"`+taskID+`","cursor":2}`)
		t.Assert(logsErr, false)
		t.Assert(len(logsResponse.Logs.Entries), 0)
		t.Assert(logsResponse.Logs.Truncated, false)

		logsResponse, logsErr = callRunTestTool(t, server, runLogsTool, `{"taskId":"`+taskID+`","cursor":-1}`)
		t.Assert(logsErr, true)
		t.Assert(strings.Contains(logsResponse.Error, "non-negative"), true)

		logsResponse, logsErr = callRunTestTool(t, server, runLogsTool, `{"taskId":"`+taskID+`","limit":0}`)
		t.Assert(logsErr, true)
		t.Assert(strings.Contains(logsResponse.Error, "between 1 and 1000"), true)

		logsResponse, logsErr = callRunTestTool(t, server, runLogsTool, `{"taskId":"`+taskID+`","limit":1001}`)
		t.Assert(logsErr, true)
		t.Assert(strings.Contains(logsResponse.Error, "between 1 and 1000"), true)

		logsResponse, logsErr = callRunTestTool(t, server, runLogsTool, `{"taskId":"`+taskID+`","cursor":"bad"}`)
		t.Assert(logsErr, true)
		t.Assert(strings.Contains(logsResponse.Error, "must be an integer"), true)

		stopResponse, stopErr := callRunTestTool(t, server, runStopTool, `{"taskId":"`+taskID+`"}`)
		t.Assert(stopErr, false)
		t.Assert(stopResponse.Stopped, true)
		t.AssertNE(stopResponse.Run, nil)
		t.Assert(stopResponse.Run.Phase, runstate.PhaseStopped)
		t.Assert(stopResponse.Run.PID, 0)
		t.Assert(stopResponse.Run.Port, 0)
		t.Assert(manager.Status().Phase, runstate.PhaseStopped)
		select {
		case <-fakeProc.Done():
		default:
			t.Fatal("managed process was not finished by stop")
		}
		discovery, err := runstate.ReadDiscovery(rootDir)
		t.AssertNil(err)
		t.Assert(discovery, nil)
		_, tracked := server.runTasks[taskID]
		t.Assert(tracked, false)

		_, unknownErr := callRunTestTool(t, server, runStopTool, `{"taskId":"`+taskID+`"}`)
		t.Assert(unknownErr, true)
		missingResponse, missingErr := callRunTestTool(t, server, runStatusTool, `{"cwd":"."}`)
		t.Assert(missingErr, true)
		t.Assert(strings.Contains(missingResponse.Error, "no active gf run session"), true)

		// Closing the server after the task is removed is a no-op.
		server.Close(context.Background())
	})
}

func TestRunTools_ExternalDiscovery(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		startedCount := 0
		starter := func(_ context.Context, _ string, _ []string, _ string, _ runstate.ProcessCallbacks) (runProcessHandle, error) {
			startedCount++
			return newFakeRunProcess(os.Getpid()), nil
		}
		server := newRunTestServer(t, starter, time.Second)
		rootDir := server.workspace.root
		manager := runstate.NewManager(rootDir)
		manager.MarkProcessStarted(0, 7000)
		manager.AppendLog("app", "stdout", "external log")
		control, err := runstate.StartControl(runstate.ControlOptions{
			Root:    rootDir,
			Manager: manager,
			Stop: func(_ context.Context) error {
				manager.MarkStopped()
				manager.AppendLog("run", "info", "stopped")
				return nil
			},
		})
		t.AssertNil(err)
		defer func() {
			t.AssertNil(control.Close(context.Background()))
		}()

		duplicateResponse, duplicateErr := callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","cwd":"."}`)
		t.Assert(duplicateErr, true)
		t.Assert(strings.Contains(duplicateResponse.Error, "already active"), true)
		t.Assert(duplicateResponse.TaskID, manager.Status().SessionID)
		t.Assert(startedCount, 0)

		statusResponse, statusErr := callRunTestTool(t, server, runStatusTool, `{"cwd":"."}`)
		t.Assert(statusErr, false)
		t.Assert(statusResponse.TaskID, manager.Status().SessionID)
		t.AssertNE(statusResponse.Run, nil)
		t.Assert(statusResponse.Run.Phase, runstate.PhaseRunning)
		t.Assert(statusResponse.Run.Port, 7000)

		logsResponse, logsErr := callRunTestTool(t, server, runLogsTool, `{"taskId":"`+statusResponse.TaskID+`","cursor":0,"limit":10}`)
		t.Assert(logsErr, false)
		t.Assert(len(logsResponse.Logs.Entries), 1)
		t.Assert(logsResponse.Logs.Entries[0].Message, "external log")

		// An unknown task id falls back to discovery only when the session matches.
		unknownResponse, unknownErr := callRunTestTool(t, server, runStatusTool, `{"taskId":"missing-task","cwd":"."}`)
		t.Assert(unknownErr, true)
		t.Assert(strings.Contains(unknownResponse.Error, `unknown run task "missing-task"`), true)

		stopResponse, stopErr := callRunTestTool(t, server, runStopTool, `{"cwd":"."}`)
		t.Assert(stopErr, false)
		t.Assert(stopResponse.Stopped, true)
		t.AssertNE(stopResponse.Run, nil)
		t.Assert(stopResponse.Run.Phase, runstate.PhaseStopped)
		t.Assert(manager.Status().Phase, runstate.PhaseStopped)
		discovery, err := runstate.ReadDiscovery(rootDir)
		t.AssertNil(err)
		t.Assert(discovery, nil)
	})
}

func TestRunTools_StopFallsBackToManagedCleanup(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var (
			fakeProc *fakeRunProcess
			control  *runstate.ControlServer
		)
		starter := func(_ context.Context, _ string, _ []string, dir string, _ runstate.ProcessCallbacks) (runProcessHandle, error) {
			fakeProc = newFakeRunProcess(os.Getpid())
			manager := runstate.NewManager(dir)
			manager.MarkProcessStarted(0, 8100)
			var err error
			control, err = runstate.StartControl(runstate.ControlOptions{
				Root:    dir,
				Manager: manager,
				// No stop callback: /v1/stop returns 501 and forces managed cleanup.
			})
			if err != nil {
				return nil, err
			}
			return fakeProc, nil
		}
		server := newRunTestServer(t, starter, time.Second)
		rootDir := server.workspace.root
		defer func() {
			if control != nil {
				t.AssertNil(control.Close(context.Background()))
			}
		}()

		startResponse, startErr := callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","cwd":"."}`)
		t.Assert(startErr, false)
		t.AssertNE(startResponse.TaskID, "")

		stopResponse, stopErr := callRunTestTool(t, server, runStopTool, `{"taskId":"`+startResponse.TaskID+`"}`)
		t.Assert(stopErr, false)
		t.Assert(stopResponse.Stopped, true)
		t.Assert(fakeProc.terminateCount(), 1)
		discovery, err := runstate.ReadDiscovery(rootDir)
		t.AssertNil(err)
		t.Assert(discovery, nil)
	})
}

func TestRunTools_StartFailureAndCancellation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		starter := func(_ context.Context, _ string, _ []string, _ string, callbacks runstate.ProcessCallbacks) (runProcessHandle, error) {
			process := newFakeRunProcess(123456)
			if callbacks.OnLine != nil {
				callbacks.OnLine("stderr", "main.go: file not found")
			}
			process.finish(1, errors.New("exit status 1"))
			return process, nil
		}
		server := newRunTestServer(t, starter, time.Second)
		response, isError := callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(response.ExitCode, -1)
		t.Assert(strings.Contains(response.Error, "exited with code 1"), true)
		t.Assert(strings.Contains(response.Error, "main.go: file not found"), true)
		t.Assert(response.TaskID, "")
		t.Assert(len(server.runTasks), 0)
	})
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var fakeProc *fakeRunProcess
		starter := func(_ context.Context, _ string, _ []string, _ string, _ runstate.ProcessCallbacks) (runProcessHandle, error) {
			fakeProc = newFakeRunProcess(123459)
			fakeProc.terminateErr = errors.New("graceful stop failed")
			return fakeProc, nil
		}
		server := newRunTestServer(t, starter, 100*time.Millisecond)
		response, isError := callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "timed out waiting for gf run control endpoint"), true)
		t.Assert(fakeProc.terminateCount(), 1)
		fakeProc.mu.Lock()
		killCalls := fakeProc.killCalls
		fakeProc.mu.Unlock()
		t.Assert(killCalls, 1)
	})
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var fakeProc *fakeRunProcess
		starter := func(_ context.Context, _ string, _ []string, _ string, _ runstate.ProcessCallbacks) (runProcessHandle, error) {
			fakeProc = newFakeRunProcess(123457)
			return fakeProc, nil
		}
		server := newRunTestServer(t, starter, 100*time.Millisecond)
		started := time.Now()
		response, isError := callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(time.Since(started) < time.Second, true)
		t.Assert(strings.Contains(response.Error, "timed out waiting for gf run control endpoint"), true)
		t.Assert(fakeProc.terminateCount(), 1)
		select {
		case <-fakeProc.Done():
		default:
			t.Fatal("timed out start process was not terminated")
		}
	})
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var fakeProc *fakeRunProcess
		starter := func(_ context.Context, _ string, _ []string, _ string, _ runstate.ProcessCallbacks) (runProcessHandle, error) {
			fakeProc = newFakeRunProcess(123458)
			return fakeProc, nil
		}
		server := newRunTestServer(t, starter, time.Second)
		callCtx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(30 * time.Millisecond)
			cancel()
		}()
		definition := server.runTools[runStartTool]
		response, isError := server.callRunTool(callCtx, definition, json.RawMessage(`{"FILE":"main.go","cwd":"."}`))
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "canceled"), true)
		t.Assert(fakeProc.terminateCount(), 1)
	})
}

func TestRunTools_DiscoveryValidation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		server := newRunTestServer(t, nil, time.Second)
		rootDir := server.workspace.root
		t.AssertNil(runstate.WriteDiscovery(rootDir, runstate.Discovery{
			Root:      rootDir,
			Address:   "192.0.2.1:1234",
			Token:     "token",
			PID:       os.Getpid(),
			SessionID: "remote-session",
			StartedAt: time.Now().Format(time.RFC3339Nano),
		}))
		response, isError := callRunTestTool(t, server, runStatusTool, `{"taskId":"remote-session","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "not a loopback address"), true)
		t.AssertNil(runstate.RemoveDiscovery(rootDir, "remote-session"))
	})
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		server := newRunTestServer(t, nil, time.Second)
		rootDir := server.workspace.root
		manager := runstate.NewManager(rootDir)
		control, err := runstate.StartControl(runstate.ControlOptions{
			Root:    rootDir,
			Manager: manager,
			Stop:    func(_ context.Context) error { return nil },
		})
		t.AssertNil(err)
		defer func() {
			t.AssertNil(control.Close(context.Background()))
		}()
		t.AssertNil(runstate.WriteDiscovery(rootDir, runstate.Discovery{
			Root:      rootDir,
			Address:   control.Address(),
			Token:     "wrong-token",
			PID:       os.Getpid(),
			SessionID: manager.Status().SessionID,
			StartedAt: time.Now().Format(time.RFC3339Nano),
		}))
		response, isError := callRunTestTool(t, server, runStatusTool, `{"cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "invalid bearer token"), true)
	})
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		server := newRunTestServer(t, nil, time.Second)
		rootDir := server.workspace.root
		t.AssertNil(os.WriteFile(runstate.DiscoveryPath(rootDir), []byte(`{"root":"/somewhere/else"}`), 0o600))
		defer func() {
			t.AssertNil(os.Remove(runstate.DiscoveryPath(rootDir)))
		}()
		response, isError := callRunTestTool(t, server, runStatusTool, `{"cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "does not match workspace"), true)
	})
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		server := newRunTestServer(t, nil, time.Second)
		rootDir := server.workspace.root
		deadPID := 999999
		for runstate.ProcessAlive(deadPID) {
			deadPID--
		}
		t.AssertNil(runstate.WriteDiscovery(rootDir, runstate.Discovery{
			Root:      rootDir,
			Address:   "127.0.0.1:1",
			Token:     "token",
			PID:       deadPID,
			SessionID: "stale-session",
			StartedAt: time.Now().Format(time.RFC3339Nano),
		}))
		response, isError := callRunTestTool(t, server, runStatusTool, `{"cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "no active gf run session"), true)
		discovery, err := runstate.ReadDiscovery(rootDir)
		t.AssertNil(err)
		t.Assert(discovery, nil)
	})
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		server := newRunTestServer(t, nil, time.Second)
		rootDir := server.workspace.root
		manager := runstate.NewManager(rootDir)
		manager.MarkProcessStarted(0, 8300)
		stopCtx, cancel := context.WithCancel(context.Background())
		defer cancel()
		control, err := runstate.StartControl(runstate.ControlOptions{
			Root:    rootDir,
			Manager: manager,
			Stop: func(_ context.Context) error {
				cancel()
				return nil
			},
		})
		t.AssertNil(err)
		defer func() {
			t.AssertNil(control.Close(context.Background()))
		}()
		response, isError := server.callRunTool(stopCtx, server.runTools[runStopTool], json.RawMessage(`{"cwd":"."}`))
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, "canceled"), true)
	})
}

func TestRunTools_InMemoryProtocol(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var (
			fakeProc *fakeRunProcess
			control  *runstate.ControlServer
		)
		starter := func(_ context.Context, _ string, _ []string, dir string, _ runstate.ProcessCallbacks) (runProcessHandle, error) {
			fakeProc = newFakeRunProcess(os.Getpid())
			manager := runstate.NewManager(dir)
			manager.MarkProcessStarted(0, 8400)
			manager.AppendLog("app", "stdout", "protocol log")
			var err error
			control, err = runstate.StartControl(runstate.ControlOptions{
				Root:    dir,
				Manager: manager,
				Stop: func(_ context.Context) error {
					manager.MarkStopped()
					manager.AppendLog("run", "info", "stopped")
					fakeProc.finish(0, nil)
					return nil
				},
			})
			if err != nil {
				return nil, err
			}
			return fakeProc, nil
		}
		server := newRunTestServer(t, starter, time.Second)
		defer func() {
			if control != nil {
				t.AssertNil(control.Close(context.Background()))
			}
		}()
		ctx := context.Background()
		serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
		serverSession, err := server.sdkServer.Connect(ctx, serverTransport, nil)
		t.AssertNil(err)
		defer func() {
			t.AssertNil(serverSession.Close())
		}()
		client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
		clientSession, err := client.Connect(ctx, clientTransport, nil)
		t.AssertNil(err)
		defer func() {
			t.AssertNil(clientSession.Close())
		}()

		startResult, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      runStartTool,
			Arguments: map[string]any{"FILE": "main.go", "cwd": "."},
		})
		t.AssertNil(err)
		t.Assert(startResult.IsError, false)
		startResponse := decodeToolResponse(t, startResult)
		t.AssertNE(startResponse.TaskID, "")

		statusResult, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      runStatusTool,
			Arguments: map[string]any{"taskId": startResponse.TaskID, "cwd": "."},
		})
		t.AssertNil(err)
		t.Assert(statusResult.IsError, false)
		statusResponse := decodeToolResponse(t, statusResult)
		t.AssertNE(statusResponse.Run, nil)
		t.Assert(statusResponse.Run.Phase, runstate.PhaseRunning)

		logsResult, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      runLogsTool,
			Arguments: map[string]any{"taskId": startResponse.TaskID, "cursor": 0},
		})
		t.AssertNil(err)
		t.Assert(logsResult.IsError, false)
		logsResponse := decodeToolResponse(t, logsResult)
		t.AssertNE(logsResponse.Logs, nil)
		t.Assert(len(logsResponse.Logs.Entries), 1)
		t.Assert(logsResponse.Logs.Entries[0].Message, "protocol log")

		stopResult, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      runStopTool,
			Arguments: map[string]any{"taskId": startResponse.TaskID, "cwd": "."},
		})
		t.AssertNil(err)
		t.Assert(stopResult.IsError, false)
		stopResponse := decodeToolResponse(t, stopResult)
		t.Assert(stopResponse.Stopped, true)
		t.AssertNE(stopResponse.Run, nil)
		t.Assert(stopResponse.Run.Phase, runstate.PhaseStopped)

		handler := server.runToolHandler(server.runTools[runStartTool])
		missingResult, handlerErr := handler(ctx, nil)
		t.AssertNil(handlerErr)
		t.Assert(missingResult.IsError, true)
		missingResponse := decodeToolResponse(t, missingResult)
		t.Assert(strings.Contains(missingResponse.Error, "parameters are missing"), true)

		unknownResponse, unknownErr := server.callRunTool(ctx, runTool{tool: tool{Name: "gf_run_unknown"}}, json.RawMessage(`{}`))
		t.Assert(unknownErr, true)
		t.Assert(strings.Contains(unknownResponse.Error, "unknown run tool"), true)
	})
}

func TestRunTools_ServerCloseStopsManagedTask(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var (
			fakeProc *fakeRunProcess
			control  *runstate.ControlServer
		)
		starter := func(_ context.Context, _ string, _ []string, dir string, _ runstate.ProcessCallbacks) (runProcessHandle, error) {
			fakeProc = newFakeRunProcess(os.Getpid())
			manager := runstate.NewManager(dir)
			manager.MarkProcessStarted(0, 8200)
			var err error
			control, err = runstate.StartControl(runstate.ControlOptions{
				Root:    dir,
				Manager: manager,
				Stop: func(_ context.Context) error {
					manager.MarkStopped()
					fakeProc.finish(0, nil)
					return nil
				},
			})
			if err != nil {
				return nil, err
			}
			return fakeProc, nil
		}
		server := newRunTestServer(t, starter, time.Second)
		rootDir := server.workspace.root
		defer func() {
			if control != nil {
				t.AssertNil(control.Close(context.Background()))
			}
		}()
		response, isError := callRunTestTool(t, server, runStartTool, `{"FILE":"main.go","cwd":"."}`)
		t.Assert(isError, false)
		t.AssertNE(response.TaskID, "")
		server.Close(context.Background())
		select {
		case <-fakeProc.Done():
		default:
			t.Fatal("server close did not stop the managed run task")
		}
		discovery, err := runstate.ReadDiscovery(rootDir)
		t.AssertNil(err)
		t.Assert(discovery, nil)
		t.Assert(len(server.runTasks), 0)
	})
}

// TestRunTools_DiscoveryBeforeRegistration checks ownership when a status request wins the race.
func TestRunTools_DiscoveryBeforeRegistration(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateRunTestTempDir(t)
		var (
			server  = newRunTestServer(t, nil, time.Second)
			root    = server.workspace.root
			manager = runstate.NewManager(root)
			proc    = newFakeRunProcess(os.Getpid())
			stops   atomic.Int32
		)
		control, err := runstate.StartControl(runstate.ControlOptions{
			Root: root, Manager: manager,
			Stop: func(context.Context) error {
				stops.Add(1)
				manager.MarkStopped()
				proc.finish(0, nil)
				return nil
			},
		})
		t.AssertNil(err)
		defer func() { t.AssertNil(control.Close(context.Background())) }()
		discovery, err := runstate.ReadDiscovery(root)
		t.AssertNil(err)
		t.AssertNE(discovery, nil)
		t.Assert(server.taskFromDiscovery(discovery).managed, false)
		server.registerRunTask(&runTask{
			id: discovery.SessionID, root: root, managed: true, process: proc, discovery: *discovery,
		})
		server.Close(context.Background())
		server.Close(context.Background())
		t.Assert(stops.Load(), 1)
		t.Assert(len(server.runTasks), 0)
	})
}

func TestRunTools_ValidateBuildExtra(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, value := range []string{
			"",
			"-trimpath",
			"-mod=vendor -tags 'integration test'",
			"-gcflags \"all=-N -l\"",
			"-ldflags '-s -w'",
		} {
			t.AssertNil(validateBuildExtra(value))
		}
		for _, value := range []string{
			"-o /tmp/out",
			"-toolexec /bin/sh",
			"main.go",
			"-tags 'unterminated",
			"-mod=invalid",
		} {
			err := validateBuildExtra(value)
			t.AssertNE(err, nil)
		}
	})
}

func TestRunTools_ResolveExistingAncestor(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		resolvedRoot, err := filepath.EvalSymlinks(root)
		t.AssertNil(err)
		outside := t.TempDir()
		resolvedOutside, err := filepath.EvalSymlinks(outside)
		t.AssertNil(err)

		plain, err := resolveExistingAncestor(filepath.Join(root, "newdir", "main.go"))
		t.AssertNil(err)
		t.Assert(plain, filepath.Join(resolvedRoot, "newdir", "main.go"))

		link := filepath.Join(root, "escape")
		t.AssertNil(os.Symlink(outside, link))
		resolved, err := resolveExistingAncestor(filepath.Join(link, "missing", "main.go"))
		t.AssertNil(err)
		t.Assert(resolved, filepath.Join(resolvedOutside, "missing", "main.go"))

		dangling := filepath.Join(root, "dangling")
		t.AssertNil(os.Symlink(filepath.Join(outside, "missing-target"), dangling))
		_, err = resolveExistingAncestor(filepath.Join(dangling, "child.txt"))
		t.AssertNE(err, nil)
	})
}

func TestRunTools_ValidateRunFilePathRejectsSymlinkEscape(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		server := newRunTestServer(t, nil, time.Second)
		root := server.workspace.root
		outside := t.TempDir()

		link := filepath.Join(root, "escape")
		t.AssertNil(os.Symlink(outside, link))
		err := server.validateRunFilePath(root, filepath.Join("escape", "new", "main.go"), "source file")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		dangling := filepath.Join(root, "dangling")
		t.AssertNil(os.Symlink(filepath.Join(outside, "missing.txt"), dangling))
		err = server.validateRunFilePath(root, filepath.Join("dangling", "main.go"), "source file")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "resolve source file path"), true)
	})
}

func TestRunTools_RejectsTaskFromAnotherWorkspace(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		server := newRunTestServer(t, nil, time.Second)
		otherRoot := t.TempDir()
		server.registerRunTask(&runTask{
			id:      "other-task",
			root:    otherRoot,
			managed: true,
			process: newFakeRunProcess(os.Getpid()),
		})

		response, isError := callRunTestTool(t, server, runStatusTool, `{"taskId":"other-task","cwd":"."}`)
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, `belongs to workspace`), true)
	})
}
