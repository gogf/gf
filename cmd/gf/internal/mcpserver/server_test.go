// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2/test/gtest"
)

// newTestAllowlist returns the allowlist used by synthetic MCP test servers.
func newTestAllowlist() []allowEntry {
	return []allowEntry{
		{Command: []string{"version"}, Risks: []commandRisk{riskReadOnly}},
		{Command: []string{"env"}, Risks: []commandRisk{riskReadOnly}},
		{Command: []string{"init"}, Required: []string{"NAME"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
		{Command: []string{"gen", "dao"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
		{Command: []string{"gen", "enums"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
		{Command: []string{"gen", "ctrl"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
	}
}

// newTestServer creates a server over the synthetic command tree.
func newTestServer(t *gtest.T, runner commandRunner, timeout time.Duration) (*Server, string) {
	root := newTestCommandTree(t)
	rootDir := t.TempDir()
	server, err := NewServer(Config{
		Command:        root,
		Root:           rootDir,
		Version:        "test",
		Timeout:        timeout,
		MaxOutputBytes: 256,
		runner:         runner,
		allowlist:      newTestAllowlist(),
	})
	t.AssertNil(err)
	return server, rootDir
}

// decodeToolResponse decodes the JSON text content of a tool result.
func decodeToolResponse(t *gtest.T, result *sdkmcp.CallToolResult) toolResponse {
	t.Assert(len(result.Content), 1)
	textContent, ok := result.Content[0].(*sdkmcp.TextContent)
	t.Assert(ok, true)
	var response toolResponse
	t.AssertNil(json.Unmarshal([]byte(textContent.Text), &response))
	return response
}

func TestServer_ListAndCallTools(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{
			result: runnerResult{
				ExitCode: 0,
				Stdout:   "generated",
			},
		}
		server, rootDir := newTestServer(t, runner, time.Second)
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

		listed, err := clientSession.ListTools(ctx, &sdkmcp.ListToolsParams{})
		t.AssertNil(err)
		names := make([]string, 0, len(listed.Tools))
		for _, listedTool := range listed.Tools {
			names = append(names, listedTool.Name)
		}
		sort.Strings(names)
		t.Assert(names, []string{
			"gf_env",
			"gf_gen_ctrl",
			"gf_gen_dao",
			"gf_gen_enums",
			"gf_init",
			"gf_run_logs",
			"gf_run_start",
			"gf_run_status",
			"gf_run_stop",
			"gf_version",
			"gf_workflow_init_project",
			"gf_workflow_sync_api",
		})

		result, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
			Name: "gf_gen_dao",
			Arguments: map[string]any{
				"path":  "out",
				"count": 2,
				"cwd":   ".",
			},
		})
		t.AssertNil(err)
		t.Assert(result.IsError, false)
		response := decodeToolResponse(t, result)
		t.Assert(response.ExitCode, 0)
		t.Assert(response.Stdout, "generated")
		t.Assert(response.Error, "")
		calls := runner.Calls()
		t.Assert(len(calls), 1)
		t.Assert(calls[0].Args, []string{"gen", "dao", "-path=out", "-count=2"})
		t.Assert(calls[0].Dir, rootDir)

		_, err = clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
			Name: "gf_run",
		})
		t.AssertNE(err, nil)

		result, err = clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      "gf_gen_dao",
			Arguments: map[string]any{"unknown": "value"},
		})
		t.AssertNil(err)
		t.Assert(result.IsError, true)
		response = decodeToolResponse(t, result)
		t.Assert(strings.Contains(response.Error, `unknown argument "unknown"`), true)
		t.Assert(len(runner.Calls()), 1)
	})
}

func TestServer_CallToolErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{
			result: runnerResult{
				ExitCode: 2,
				Stdout:   "partial",
				Stderr:   "failure",
			},
		}
		server, _ := newTestServer(t, runner, time.Second)
		definition := server.tools["gf_gen_dao"]

		result := server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out"}`))
		t.Assert(result.IsError, true)
		response := decodeToolResponse(t, result)
		t.Assert(response.ExitCode, 2)
		t.Assert(response.Stdout, "partial")
		t.Assert(response.Stderr, "failure")

		runner.result = runnerResult{
			ExitCode: -1,
			TimedOut: true,
		}
		result = server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out"}`))
		t.Assert(result.IsError, true)
		response = decodeToolResponse(t, result)
		t.Assert(response.TimedOut, true)
		t.Assert(strings.Contains(response.Error, "timed out"), true)

		runner.result = runnerResult{ExitCode: 2}
		runner.err = context.Canceled
		result = server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out"}`))
		t.Assert(result.IsError, true)
		response = decodeToolResponse(t, result)
		t.Assert(response.Error, context.Canceled.Error())
		runner.err = nil

		runner.result = runnerResult{ExitCode: 0}
		before := len(runner.Calls())
		result = server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out","cwd":".."}`))
		t.Assert(result.IsError, true)
		response = decodeToolResponse(t, result)
		t.Assert(strings.Contains(response.Error, "outside the allowed root"), true)
		t.Assert(len(runner.Calls()), before)
	})
}

func TestServer_CancellationPropagatesToRunner(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		callCtx, cancel := context.WithCancel(context.Background())
		runner := &fakeRunner{
			runFunc: func(ctx context.Context, _ runnerInput) (runnerResult, error) {
				cancel()
				<-ctx.Done()
				return runnerResult{ExitCode: -1}, ctx.Err()
			},
		}
		server, _ := newTestServer(t, runner, time.Minute)
		definition := server.tools["gf_gen_dao"]
		result := server.callTool(callCtx, definition, json.RawMessage(`{"path":"out"}`))
		t.Assert(result.IsError, true)
		response := decodeToolResponse(t, result)
		t.Assert(response.Error, context.Canceled.Error())
	})
}

func TestNewServer_ValidationErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, err := NewServer(Config{})
		t.AssertNE(err, nil)

		root := newTestCommandTree(t)
		rootDir := t.TempDir()
		_, err = NewServer(Config{
			Command: root,
			Root:    rootDir + "/missing",
			runner:  &fakeRunner{},
		})
		t.AssertNE(err, nil)
	})
}
