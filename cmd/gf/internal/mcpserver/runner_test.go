// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

const helperProcessEnv = "GF_MCP_HELPER_PROCESS"

// TestMCPHelperProcess is executed as a child process by runner tests.
func TestMCPHelperProcess(_ *testing.T) {
	if os.Getenv(helperProcessEnv) != "1" {
		return
	}
	mode := ""
	for index, argument := range os.Args {
		if argument == "--" && index+1 < len(os.Args) {
			mode = os.Args[index+1]
			break
		}
	}
	switch mode {
	case "success":
		writeHelperOutput("hello world", "warnings", 0)
	case "fail":
		writeHelperOutput("failed output", "failure detail", 3)
	case "sleep":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	default:
		os.Exit(4)
	}
}

// writeHelperOutput writes helper output and exits with the given code.
func writeHelperOutput(stdout, stderr string, exitCode int) {
	if _, err := fmt.Fprint(os.Stdout, stdout); err != nil {
		os.Exit(5)
	}
	if _, err := fmt.Fprint(os.Stderr, stderr); err != nil {
		os.Exit(6)
	}
	os.Exit(exitCode)
}

// helperRunnerArgs builds arguments that invoke TestMCPHelperProcess in a given mode.
func helperRunnerArgs(mode string) []string {
	return []string{"-test.run=^TestMCPHelperProcess$", "--", mode}
}

// newHelperRunner creates a runner pointing at the current test binary.
func newHelperRunner(t *gtest.T) *osCommandRunner {
	executable, err := os.Executable()
	t.AssertNil(err)
	return &osCommandRunner{executable: executable}
}

func TestOSCommandRunner_SuccessAndTruncation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Setenv(helperProcessEnv, "1")
		runner := newHelperRunner(t)
		dir := t.TempDir()

		result, err := runner.Run(context.Background(), runnerInput{
			Args:           helperRunnerArgs("success"),
			Dir:            dir,
			MaxOutputBytes: 100,
		})
		t.AssertNil(err)
		t.Assert(result.ExitCode, 0)
		t.Assert(result.Stdout, "hello world")
		t.Assert(result.Stderr, "warnings")
		t.Assert(result.TimedOut, false)
		t.Assert(result.StdoutTruncated, false)
		t.Assert(result.StderrTruncated, false)

		result, err = runner.Run(context.Background(), runnerInput{
			Args:           helperRunnerArgs("success"),
			Dir:            dir,
			MaxOutputBytes: 5,
		})
		t.AssertNil(err)
		t.Assert(result.Stdout, "hello")
		t.Assert(result.Stderr, "warni")
		t.Assert(result.StdoutTruncated, true)
		t.Assert(result.StderrTruncated, true)
	})
}

func TestOSCommandRunner_NonZeroExit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Setenv(helperProcessEnv, "1")
		runner := newHelperRunner(t)
		result, err := runner.Run(context.Background(), runnerInput{
			Args: helperRunnerArgs("fail"),
			Dir:  t.TempDir(),
		})
		t.AssertNil(err)
		t.Assert(result.ExitCode, 3)
		t.Assert(result.Stdout, "failed output")
		t.Assert(result.Stderr, "failure detail")
	})
}

func TestOSCommandRunner_TimeoutAndCancel(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Setenv(helperProcessEnv, "1")
		runner := newHelperRunner(t)
		dir := t.TempDir()

		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		result, err := runner.Run(ctx, runnerInput{
			Args: helperRunnerArgs("sleep"),
			Dir:  dir,
		})
		t.AssertNil(err)
		t.Assert(result.TimedOut, true)
		t.Assert(result.ExitCode, -1)

		canceledCtx, cancelCall := context.WithCancel(context.Background())
		cancelCall()
		_, err = runner.Run(canceledCtx, runnerInput{
			Args: helperRunnerArgs("sleep"),
			Dir:  dir,
		})
		t.AssertNE(err, nil)
		t.Assert(errors.Is(err, context.Canceled), true)
	})
}

func TestOSCommandRunner_StartError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		runner := &osCommandRunner{executable: "/path/that/does/not/exist/gf"}
		_, err := runner.Run(context.Background(), runnerInput{
			Args: []string{"version"},
			Dir:  t.TempDir(),
		})
		t.AssertNE(err, nil)
	})
}

func TestLimitedBuffer_Unlimited(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		buffer := newLimitedBuffer(0)
		written, err := buffer.Write([]byte("abc"))
		t.AssertNil(err)
		t.Assert(written, 3)
		written, err = buffer.Write([]byte("def"))
		t.AssertNil(err)
		t.Assert(written, 3)
		t.Assert(buffer.String(), "abcdef")
		t.Assert(buffer.Truncated(), false)
	})
}
