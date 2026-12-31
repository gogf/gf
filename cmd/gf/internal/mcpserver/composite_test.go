// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestComposite_InitProjectWorkflow(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{}
		runner.runFunc = func(_ context.Context, input runnerInput) (runnerResult, error) {
			if input.Args[0] == "init" {
				projectDir := filepath.Join(input.Dir, "demo")
				if err := os.MkdirAll(projectDir, 0o755); err != nil {
					return runnerResult{}, err
				}
				if err := os.WriteFile(filepath.Join(projectDir, "main.go"), []byte("package main"), 0o644); err != nil {
					return runnerResult{}, err
				}
			}
			return runnerResult{ExitCode: 0, Stdout: strings.Join(input.Args, " ")}, nil
		}
		server, rootDir := newTestServer(t, runner, time.Second)
		composite, ok := server.composites[workflowInitProjectTool]
		t.Assert(ok, true)

		response, isError := server.callComposite(context.Background(), composite, json.RawMessage(`{"NAME":"demo","mono":true}`))
		t.Assert(isError, false)
		t.Assert(response.ExitCode, 0)
		t.Assert(len(response.Steps), 2)
		t.Assert(response.Steps[0].Name, "init")
		t.Assert(response.Steps[1].Name, "gen enums")
		t.Assert(response.Artifacts, []string{"demo/main.go"})
		t.Assert(len(response.NextSteps) > 0, true)

		calls := runner.Calls()
		t.Assert(len(calls), 2)
		t.Assert(calls[0].Dir, rootDir)
		t.Assert(strings.Contains(strings.Join(calls[0].Args, " "), "demo"), true)
		t.Assert(calls[1].Dir, filepath.Join(rootDir, "demo"))
	})

	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{}
		server, _ := newTestServer(t, runner, time.Second)
		composite := server.composites[workflowInitProjectTool]
		response, isError := server.callComposite(context.Background(), composite, json.RawMessage(`{}`))
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, `missing required argument "NAME"`), true)

		response, isError = server.callComposite(context.Background(), composite, json.RawMessage(`{"NAME":"demo","unknown":true}`))
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, `unknown argument "unknown"`), true)

		response, isError = server.callComposite(context.Background(), composite, json.RawMessage(`{"NAME":"../outside"}`))
		t.Assert(isError, true)
		t.Assert(strings.Contains(response.Error, `".." path segments`), true)
	})
}

func TestComposite_SyncAPIWorkflowFailureStops(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{
			result: runnerResult{ExitCode: 1, Stderr: "failed"},
		}
		server, _ := newTestServer(t, runner, time.Second)
		composite := server.composites[workflowSyncAPITool]

		response, isError := server.callComposite(context.Background(), composite, json.RawMessage(`{"srcFolder":"api","clear":true}`))
		t.Assert(isError, true)
		t.Assert(response.ExitCode, 1)
		t.Assert(len(response.Steps), 1)
		t.Assert(response.Steps[0].Name, "gen ctrl")
		t.Assert(strings.Contains(response.Error, `workflow step "gen ctrl" failed`), true)
		t.Assert(len(runner.Calls()), 1)
		callArgs := strings.Join(runner.Calls()[0].Args, " ")
		t.Assert(strings.Contains(callArgs, "gen ctrl"), true)
		t.Assert(strings.Contains(callArgs, "-srcFolder=api"), true)
		t.Assert(strings.Contains(callArgs, "-clear"), true)
	})
}

func TestCallTool_ArtifactsAndSteps(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{}
		runner.runFunc = func(_ context.Context, input runnerInput) (runnerResult, error) {
			if err := os.MkdirAll(filepath.Join(input.Dir, "internal", "packed"), 0o755); err != nil {
				return runnerResult{}, err
			}
			if err := os.WriteFile(filepath.Join(input.Dir, "internal", "packed", "packed_enums.go"), []byte("package packed"), 0o644); err != nil {
				return runnerResult{}, err
			}
			return runnerResult{ExitCode: 0, Stdout: "generated"}, nil
		}
		server, _ := newTestServer(t, runner, time.Second)
		definition := server.tools["gf_gen_enums"]
		result := server.callTool(context.Background(), definition, json.RawMessage(`{}`))
		t.Assert(result.IsError, false)
		response := decodeToolResponse(t, result)
		t.Assert(response.Artifacts, []string{"internal/packed/packed_enums.go"})
		t.Assert(len(response.Steps), 1)
		t.Assert(response.Steps[0].Name, "gf_gen_enums")
		t.Assert(response.Steps[0].Artifacts, []string{"internal/packed/packed_enums.go"})
		t.Assert(response.Steps[0].Stdout, "generated")
	})
}

func TestWorkspaceSnapshot_Artifacts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		t.AssertNil(os.MkdirAll(filepath.Join(root, ".git"), 0o755))
		t.AssertNil(os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: main"), 0o644))
		t.AssertNil(os.WriteFile(filepath.Join(root, "existing.go"), []byte("old"), 0o644))

		before, err := takeWorkspaceSnapshot(root)
		t.AssertNil(err)
		t.AssertNil(os.WriteFile(filepath.Join(root, "created.go"), []byte("new"), 0o644))
		t.AssertNil(os.WriteFile(filepath.Join(root, "existing.go"), []byte("changed-content"), 0o644))
		t.AssertNil(os.WriteFile(filepath.Join(root, ".git", "index"), []byte("x"), 0o644))
		after, err := takeWorkspaceSnapshot(root)
		t.AssertNil(err)
		changed, truncated := changedPaths(before, after)
		t.Assert(truncated, false)
		t.Assert(changed, []string{"created.go", "existing.go"})

		truncatedBefore := workspaceSnapshot{files: map[string]fileSignature{}, truncated: true}
		_, truncated = changedPaths(truncatedBefore, after)
		t.Assert(truncated, true)
	})
}

func TestWorkspaceSnapshot_ReturnsWalkErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		missingRoot := filepath.Join(t.TempDir(), "missing")
		_, err := takeWorkspaceSnapshot(missingRoot)
		t.AssertNE(err, nil)

		actionRan := false
		response, isError, artifacts, truncated := captureArtifacts(missingRoot, func() (toolResponse, bool) {
			actionRan = true
			return toolResponse{ExitCode: 0}, false
		})
		t.Assert(isError, true)
		t.Assert(actionRan, false)
		t.Assert(response.ExitCode, -1)
		t.Assert(strings.Contains(response.Error, "snapshot workspace before tool call"), true)
		t.Assert(artifacts, nil)
		t.Assert(truncated, false)
	})
}
