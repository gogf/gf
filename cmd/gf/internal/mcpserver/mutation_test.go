// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/pathguard"
)

// envValue returns the value of key from a KEY=VALUE environment slice.
func envValue(environment []string, key string) (string, bool) {
	prefix := key + "="
	for _, entry := range environment {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix), true
		}
	}
	return "", false
}

func TestCallTool_DryRunPlan(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		planFile := ""
		runner := &fakeRunner{}
		runner.runFunc = func(_ context.Context, input runnerInput) (runnerResult, error) {
			var ok bool
			planFile, ok = envValue(input.Env, pathguard.EnvPlanFile)
			if !ok {
				return runnerResult{ExitCode: 1}, nil
			}
			entry := `{"path":"internal/model/dao.go","action":"overwrite"}` + "\n"
			if err := os.WriteFile(planFile, []byte(entry), 0o644); err != nil {
				return runnerResult{}, err
			}
			return runnerResult{ExitCode: 0, Stdout: "planned"}, nil
		}
		server, rootDir := newTestServer(t, runner, time.Second)
		definition := server.tools["gf_gen_dao"]

		result := server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out","dryRun":true}`))
		t.Assert(result.IsError, false)
		response := decodeToolResponse(t, result)
		t.Assert(response.PlannedChanges, []pathguard.PlanEntry{
			{Path: "internal/model/dao.go", Action: pathguard.ActionOverwrite},
		})
		t.Assert(len(response.Steps), 1)
		t.Assert(response.Steps[0].PlannedChanges, response.PlannedChanges)

		calls := runner.Calls()
		t.Assert(len(calls), 1)
		t.Assert(calls[0].Args, []string{"gen", "dao", "-path=out"})
		rootValue, ok := envValue(calls[0].Env, pathguard.EnvAllowedRoot)
		t.Assert(ok, true)
		t.Assert(rootValue, rootDir)
		dryRunValue, ok := envValue(calls[0].Env, pathguard.EnvDryRun)
		t.Assert(ok, true)
		t.Assert(dryRunValue, "1")

		// The temporary plan file is removed once the tool call completes.
		_, err := os.Stat(planFile)
		t.Assert(os.IsNotExist(err), true)
	})
}

func TestCallTool_DryRunPlanFileError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{}
		runner.runFunc = func(_ context.Context, input runnerInput) (runnerResult, error) {
			planFile, ok := envValue(input.Env, pathguard.EnvPlanFile)
			if !ok {
				return runnerResult{ExitCode: 1}, nil
			}
			if err := os.WriteFile(planFile, []byte("invalid-json\n"), 0o644); err != nil {
				return runnerResult{}, err
			}
			return runnerResult{ExitCode: 0}, nil
		}
		server, _ := newTestServer(t, runner, time.Second)
		definition := server.tools["gf_gen_dao"]

		result := server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out","dryRun":true}`))
		t.Assert(result.IsError, true)
		response := decodeToolResponse(t, result)
		t.Assert(strings.Contains(response.Error, "decode write plan entry"), true)
	})
}

func TestCallTool_OverwriteFlag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{}
		server, _ := newTestServer(t, runner, time.Second)
		definition := server.tools["gf_gen_dao"]

		result := server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out","overwrite":true}`))
		t.Assert(result.IsError, false)
		result = server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out"}`))
		t.Assert(result.IsError, false)
		result = server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out","dryRun":false}`))
		t.Assert(result.IsError, false)

		calls := runner.Calls()
		t.Assert(len(calls), 3)
		overwriteValue, ok := envValue(calls[0].Env, pathguard.EnvAllowOverwrite)
		t.Assert(ok, true)
		t.Assert(overwriteValue, "1")
		overwriteValue, ok = envValue(calls[1].Env, pathguard.EnvAllowOverwrite)
		t.Assert(ok, true)
		t.Assert(overwriteValue, "0")
		dryRunValue, ok := envValue(calls[2].Env, pathguard.EnvDryRun)
		t.Assert(ok, true)
		t.Assert(dryRunValue, "0")
		_, hasPlanFile := envValue(calls[2].Env, pathguard.EnvPlanFile)
		t.Assert(hasPlanFile, false)
	})
}

func TestCallTool_MutationArgumentValidation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		server, _ := newTestServer(t, &fakeRunner{}, time.Second)
		definition := server.tools["gf_gen_dao"]

		result := server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out","dryRun":"yes"}`))
		t.Assert(result.IsError, true)
		response := decodeToolResponse(t, result)
		t.Assert(strings.Contains(response.Error, `argument "dryRun" must be a boolean`), true)

		result = server.callTool(context.Background(), definition, json.RawMessage(`{"path":"out","overwrite":1}`))
		t.Assert(result.IsError, true)
		response = decodeToolResponse(t, result)
		t.Assert(strings.Contains(response.Error, `argument "overwrite" must be a boolean`), true)
	})
}

func TestComposite_DryRunForwardsToSteps(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &fakeRunner{}
		runner.runFunc = func(_ context.Context, input runnerInput) (runnerResult, error) {
			dryRunValue, ok := envValue(input.Env, pathguard.EnvDryRun)
			if !ok || dryRunValue != "1" {
				return runnerResult{ExitCode: 1}, nil
			}
			planFile, ok := envValue(input.Env, pathguard.EnvPlanFile)
			if !ok {
				return runnerResult{ExitCode: 1}, nil
			}
			entry := `{"path":"internal/controller/ctrl.go","action":"create"}` + "\n"
			file, err := os.OpenFile(planFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				return runnerResult{}, err
			}
			if _, err = file.WriteString(entry); err != nil {
				return runnerResult{}, errors.Join(err, file.Close())
			}
			if err = file.Close(); err != nil {
				return runnerResult{}, err
			}
			return runnerResult{ExitCode: 0}, nil
		}
		server, _ := newTestServer(t, runner, time.Second)
		composite := server.composites[workflowSyncAPITool]

		response, isError := server.callComposite(context.Background(), composite, json.RawMessage(`{"srcFolder":"api","dryRun":true}`))
		t.Assert(isError, false)
		t.Assert(len(response.Steps), 2)
		t.Assert(len(response.Steps[0].PlannedChanges), 1)
		t.Assert(len(response.Steps[1].PlannedChanges), 1)
		t.Assert(len(response.PlannedChanges), 2)
		t.Assert(len(runner.Calls()), 2)

		response, isError = server.callComposite(context.Background(), composite, json.RawMessage(`{"srcFolder":"api","overwrite":true}`))
		t.Assert(isError, true)
		t.Assert(len(response.Steps), 1)
	})
}

func TestServer_DiagnosticLogging(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var buffer bytes.Buffer
		root := newTestCommandTree(t)
		server, err := NewServer(Config{
			Command:        root,
			Root:           t.TempDir(),
			Timeout:        time.Second,
			MaxOutputBytes: 256,
			Logger:         slog.New(slog.NewTextHandler(&buffer, &slog.HandlerOptions{Level: slog.LevelDebug})),
			runner:         &fakeRunner{result: runnerResult{ExitCode: 0, Stdout: "ok"}},
			allowlist:      newTestAllowlist(),
		})
		t.AssertNil(err)
		definition := server.tools["gf_version"]

		result := server.callTool(context.Background(), definition, json.RawMessage(`{}`))
		t.Assert(result.IsError, false)
		logged := buffer.String()
		t.Assert(strings.Contains(logged, "mcp tool call"), true)
		t.Assert(strings.Contains(logged, "tool=gf_version"), true)
		t.Assert(strings.Contains(logged, "durationMs="), true)
		t.Assert(strings.Contains(logged, "exitCode=0"), true)
		t.Assert(strings.Contains(logged, "isError=false"), true)

		buffer.Reset()
		result = server.callTool(context.Background(), definition, json.RawMessage(`{"unknown":1}`))
		t.Assert(result.IsError, true)
		logged = buffer.String()
		t.Assert(strings.Contains(logged, "isError=true"), true)
		t.Assert(strings.Contains(logged, "error="), true)
	})

	gtest.C(t, func(t *gtest.T) {
		t.Setenv(EnvLogLevel, "debug")
		t.Assert(diagnosticLogLevel(), slog.LevelDebug)
		t.Setenv(EnvLogLevel, "info")
		t.Assert(diagnosticLogLevel(), slog.LevelInfo)
		t.Setenv(EnvLogLevel, "error")
		t.Assert(diagnosticLogLevel(), slog.LevelError)
		t.Setenv(EnvLogLevel, "unknown")
		t.Assert(diagnosticLogLevel(), slog.LevelWarn)
		t.Setenv(EnvLogLevel, "")
		t.Assert(diagnosticLogLevel(), slog.LevelWarn)
	})
}
