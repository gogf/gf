// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package runstate

import (
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestManager_Lifecycle(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		manager := NewManager(root)
		status := manager.Status()
		t.Assert(status.Root, CanonicalRoot(root))
		t.AssertNE(status.SessionID, "")
		t.Assert(status.Phase, PhaseBuilding)
		t.Assert(status.PID, 0)
		t.Assert(status.Port, 0)

		manager.BeginBuild(time.Now())
		t.Assert(manager.Status().Phase, PhaseBuilding)

		manager.CompleteBuild(BuildResult{
			Success:  true,
			ExitCode: 0,
			Output:   "ok",
		})
		status = manager.Status()
		t.Assert(status.Build.Success, true)
		t.Assert(status.Build.Output, "ok")
		t.Assert(status.Build.DurationMs >= 0, true)

		manager.MarkProcessStarted(1001, 8080)
		status = manager.Status()
		t.Assert(status.Phase, PhaseRunning)
		t.Assert(status.PID, 1001)
		t.Assert(status.Port, 8080)
		t.Assert(status.RestartCount, 0)
		manager.SetPort(9090)
		manager.SetPort(0)
		t.Assert(manager.Status().Port, 9090)

		manager.MarkProcessStarted(1002, 9090)
		status = manager.Status()
		t.Assert(status.PID, 1002)
		t.Assert(status.RestartCount, 1)

		manager.MarkProcessExited(2, "")
		status = manager.Status()
		t.Assert(status.Phase, PhaseCrashed)
		t.Assert(status.PID, 0)
		t.Assert(status.Port, 0)
		t.Assert(strings.Contains(status.LastError, "code 2"), true)

		manager.MarkProcessExited(3, "custom failure")
		t.Assert(manager.Status().LastError, "custom failure")

		manager.MarkStopped()
		status = manager.Status()
		t.Assert(status.Phase, PhaseStopped)
		t.Assert(status.PID, 0)
		t.Assert(status.LastError, "custom failure")
	})
}

func TestManager_MarkProcessStartedPreservesEarlyPort(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		manager := NewManager(t.TempDir())
		manager.SetPort(9090)
		manager.MarkProcessStarted(1234, 0)
		status := manager.Status()
		t.Assert(status.Phase, PhaseRunning)
		t.Assert(status.PID, 1234)
		t.Assert(status.Port, 9090)
		manager.MarkProcessStarted(1235, 8080)
		t.Assert(manager.Status().Port, 8080)
	})
}

func TestManager_CompleteBuildFailureAndTruncation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		manager := NewManager(t.TempDir())
		manager.MarkProcessStarted(10, 80)
		manager.CompleteBuild(BuildResult{
			Success:  false,
			ExitCode: 1,
			Output:   strings.Repeat("x", maxBuildOutputBytes+1024),
			Errors:   []BuildError{{File: "main.go", Line: 1, Message: "bad"}},
		})
		status := manager.Status()
		t.Assert(status.Phase, PhaseCrashed)
		t.Assert(status.PID, 0)
		t.Assert(status.Port, 0)
		t.Assert(status.LastError, "build failed")
		t.Assert(len(status.Build.Errors), 1)
		t.Assert(strings.Contains(status.Build.Output, "truncated"), true)
		t.Assert(len(status.Build.Output) < maxBuildOutputBytes+100, true)

		status.Build.Errors[0].Message = "mutated"
		t.Assert(manager.Status().Build.Errors[0].Message, "bad")
	})
}

func TestManager_LogsCursorAndTruncation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		manager := NewManager(t.TempDir())
		for index := 0; index < 3; index++ {
			manager.AppendLog(LogSourceRun, LogStreamInfo, "line")
		}
		page := manager.Logs(0, 2)
		t.Assert(len(page.Entries), 2)
		t.Assert(page.Entries[0].Cursor, int64(1))
		t.Assert(page.Entries[1].Cursor, int64(2))
		t.Assert(page.NextCursor, int64(2))
		t.Assert(page.FirstCursor, int64(1))
		t.Assert(page.LastCursor, int64(3))
		t.Assert(page.Truncated, false)

		page = manager.Logs(page.NextCursor, 10)
		t.Assert(len(page.Entries), 1)
		t.Assert(page.Entries[0].Cursor, int64(3))
		t.Assert(page.NextCursor, int64(3))

		page = manager.Logs(3, 0)
		t.Assert(len(page.Entries), 0)
		t.Assert(page.NextCursor, int64(3))
		t.Assert(page.Truncated, false)

		page = manager.Logs(10, 1)
		t.Assert(len(page.Entries), 0)
		t.Assert(page.NextCursor, int64(10))

		page = manager.Logs(-5, maxLogPageLimit+50)
		t.Assert(len(page.Entries), 3)
		t.Assert(page.NextCursor, int64(3))
	})
}

func TestManager_LogRingLimits(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		manager := NewManager(t.TempDir())
		large := strings.Repeat("a", defaultMaxLogBytes/2)
		manager.AppendLog(LogSourceApp, LogStreamStdout, large)
		manager.AppendLog(LogSourceApp, LogStreamStdout, large)
		manager.AppendLog(LogSourceApp, LogStreamStdout, "latest")
		page := manager.Logs(0, 10)
		t.Assert(len(page.Entries), 2)
		t.Assert(page.Truncated, true)
		t.Assert(page.FirstCursor, int64(2))
		t.Assert(page.Entries[len(page.Entries)-1].Message, "latest")

		small := NewManager(t.TempDir())
		for index := 0; index < defaultMaxLogEntries+5; index++ {
			small.AppendLog(LogSourceRun, LogStreamInfo, "x")
		}
		page = small.Logs(0, 10)
		t.Assert(page.Truncated, true)
		t.Assert(page.FirstCursor, int64(6))
		t.Assert(page.LastCursor, int64(defaultMaxLogEntries+5))
		t.Assert(len(page.Entries), 10)
	})
}

func TestParseBuildErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		output := strings.Join([]string{
			"# example.com/app",
			"./main.go:12:3: undefined: foo",
			"pkg/a.go:7: syntax error: unexpected EOF",
			"not a diagnostic: something failed",
			`C:\proj\main.go:5:2: expected ';'`,
			"main.go:abc: ignored: bad line",
		}, "\n")
		errors := ParseBuildErrors(output)
		t.Assert(len(errors), 3)
		t.Assert(errors[0], BuildError{File: "./main.go", Line: 12, Column: 3, Message: "undefined: foo"})
		t.Assert(errors[1], BuildError{File: "pkg/a.go", Line: 7, Column: 0, Message: "syntax error: unexpected EOF"})
		t.Assert(errors[2], BuildError{File: `C:\proj\main.go`, Line: 5, Column: 2, Message: "expected ';'"})
		t.Assert(len(ParseBuildErrors("")), 0)
	})
}

func TestPortDetection(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(DetectPortFromArgs([]string{"server", "-p", "8080"}), 8080)
		t.Assert(DetectPortFromArgs([]string{"--port=9090"}), 9090)
		t.Assert(DetectPortFromArgs([]string{"-port", "7000"}), 7000)
		t.Assert(DetectPortFromArgs([]string{"-p=6000"}), 6000)
		t.Assert(DetectPortFromArgs([]string{"-p", "invalid"}), 0)
		t.Assert(DetectPortFromArgs([]string{"-p", "70000"}), 0)
		t.Assert(DetectPortFromArgs([]string{"-p"}), 0)
		t.Assert(DetectPortFromArgs(nil), 0)

		t.Assert(DetectPortFromLine("Listening on http://127.0.0.1:9090"), 9090)
		t.Assert(DetectPortFromLine("Server started at :8080"), 8080)
		t.Assert(DetectPortFromLine("Serving on 0.0.0.0:3000"), 3000)
		t.Assert(DetectPortFromLine("listen on port 70000"), 0)
		t.Assert(DetectPortFromLine("random line :123"), 0)
	})
}
