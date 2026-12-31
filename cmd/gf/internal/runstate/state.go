// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package runstate maintains structured hot-reload runtime state for `gf run`
// and exposes it through local discovery and control helpers.
package runstate

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Phase describes the current lifecycle state of a `gf run` session.
type Phase string

const (
	// PhaseBuilding means a build is currently running.
	PhaseBuilding Phase = "building"
	// PhaseRunning means the built application process is running.
	PhaseRunning Phase = "running"
	// PhaseCrashed means the latest build failed or the application exited unexpectedly.
	PhaseCrashed Phase = "crashed"
	// PhaseStopped means the run session has stopped.
	PhaseStopped Phase = "stopped"
)

const (
	// defaultMaxLogEntries limits retained log entries in memory.
	defaultMaxLogEntries = 2000
	// defaultMaxLogBytes limits retained log payload bytes in memory.
	defaultMaxLogBytes = 2 * 1024 * 1024
	// defaultLogPageLimit is the default number of returned log entries.
	defaultLogPageLimit = 200
	// maxLogPageLimit is the maximum number of returned log entries per request.
	maxLogPageLimit = 1000
	// maxBuildOutputBytes caps stored build output text.
	maxBuildOutputBytes = 256 * 1024
)

// buildErrorPattern matches compiler diagnostics such as file.go:12:3: message.
var buildErrorPattern = regexp.MustCompile(`^(.+?\.go):(\d+)(?::(\d+))?:\s*(.+)$`)

// BuildError describes one structured compiler diagnostic.
type BuildError struct {
	File    string `json:"file"`             // File is the source file path reported by the compiler.
	Line    int    `json:"line"`             // Line is the 1-based source line number.
	Column  int    `json:"column,omitempty"` // Column is the optional 1-based source column number.
	Message string `json:"message"`          // Message is the compiler diagnostic text.
}

// BuildResult describes the latest build attempt of a run session.
type BuildResult struct {
	Success    bool         `json:"success"`          // Success reports whether the build completed without errors.
	ExitCode   int          `json:"exitCode"`         // ExitCode is the build command exit code.
	StartedAt  time.Time    `json:"startedAt"`        // StartedAt is when the build started.
	FinishedAt time.Time    `json:"finishedAt"`       // FinishedAt is when the build finished.
	DurationMs int64        `json:"durationMs"`       // DurationMs is the build duration in milliseconds.
	Output     string       `json:"output,omitempty"` // Output is the captured build output.
	Errors     []BuildError `json:"errors,omitempty"` // Errors lists parsed compiler diagnostics.
}

// Status is the structured snapshot of a run session.
type Status struct {
	SessionID    string      `json:"sessionId"`           // SessionID uniquely identifies this run session.
	Root         string      `json:"root"`                // Root is the canonical workspace root.
	Phase        Phase       `json:"phase"`               // Phase is the current lifecycle state.
	PID          int         `json:"pid"`                 // PID is the running application process ID, or zero.
	Port         int         `json:"port"`                // Port is the detected application listen port, or zero.
	RestartCount int         `json:"restartCount"`        // RestartCount counts application restarts after the first start.
	LastError    string      `json:"lastError,omitempty"` // LastError describes the latest failure, if any.
	Build        BuildResult `json:"build"`               // Build is the latest build attempt.
	StartedAt    time.Time   `json:"startedAt"`           // StartedAt is when the run session started.
	UpdatedAt    time.Time   `json:"updatedAt"`           // UpdatedAt is when the status last changed.
}

// LogSource identifies the subsystem that produced a run log entry.
type LogSource string

const (
	// LogSourceRun marks logs produced by the gf run session itself.
	LogSourceRun LogSource = "run"
	// LogSourceBuild marks logs produced by go build.
	LogSourceBuild LogSource = "build"
	// LogSourceApp marks logs produced by the managed application process.
	LogSourceApp LogSource = "app"
)

// LogStream identifies the stream or severity of a run log entry.
type LogStream string

const (
	// LogStreamInfo marks informational session logs.
	LogStreamInfo LogStream = "info"
	// LogStreamError marks error session logs.
	LogStreamError LogStream = "error"
	// LogStreamStdout marks application standard output.
	LogStreamStdout LogStream = "stdout"
	// LogStreamStderr marks application standard error.
	LogStreamStderr LogStream = "stderr"
	// LogStreamOutput marks captured build output.
	LogStreamOutput LogStream = "output"
)

// LogEntry is one structured log line captured from the run session.
type LogEntry struct {
	Cursor  int64     `json:"cursor"`  // Cursor is a monotonically increasing log sequence number.
	Time    time.Time `json:"time"`    // Time is when the line was captured.
	Source  LogSource `json:"source"`  // Source identifies the producing subsystem.
	Stream  LogStream `json:"stream"`  // Stream identifies the output stream or severity.
	Message string    `json:"message"` // Message is the log line text without trailing newline.
}

// LogPage is a cursor-based slice of retained log entries.
type LogPage struct {
	Entries     []LogEntry `json:"entries"`             // Entries are log lines newer than the requested cursor.
	NextCursor  int64      `json:"nextCursor"`          // NextCursor should be passed to the next incremental read.
	FirstCursor int64      `json:"firstCursor"`         // FirstCursor is the oldest cursor still retained, or zero.
	LastCursor  int64      `json:"lastCursor"`          // LastCursor is the newest cursor produced, or zero.
	Truncated   bool       `json:"truncated,omitempty"` // Truncated reports that older requested entries were dropped.
}

// logBuffer stores log entries within entry and byte limits.
type logBuffer struct {
	entries    []LogEntry // entries holds retained entries in cursor order.
	bytes      int        // bytes is the approximate retained message byte count.
	nextCursor int64      // nextCursor is assigned to the next appended entry.
}

// Manager is a concurrency-safe holder of run status and log entries.
type Manager struct {
	mu          sync.Mutex // mu protects status and logs.
	status      Status     // status is the current structured snapshot.
	logs        logBuffer  // logs stores the in-memory ring buffer.
	startedOnce bool       // startedOnce reports whether an application process has started before.
}

// NewManager creates a run state manager for the given workspace root.
func NewManager(root string) *Manager {
	canonicalRoot := CanonicalRoot(root)
	now := time.Now()
	sessionID := newSessionID(canonicalRoot, now)
	return &Manager{
		status: Status{
			SessionID: sessionID,
			Root:      canonicalRoot,
			Phase:     PhaseBuilding,
			StartedAt: now,
			UpdatedAt: now,
		},
	}
}

// newSessionID generates a random session identifier with a deterministic fallback.
func newSessionID(root string, now time.Time) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err == nil {
		return hex.EncodeToString(buffer)
	}
	return fmt.Sprintf("%d-%d-%s", os.Getpid(), now.UnixNano(), fmt.Sprintf("%x", hashString(root))[:8])
}

// Status returns a consistent copy of the current run status.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneStatus(m.status)
}

// BeginBuild marks the session as building and records the start time.
func (m *Manager) BeginBuild(startedAt time.Time) {
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Phase = PhaseBuilding
	m.status.LastError = ""
	m.status.PID = 0
	m.status.Port = 0
	m.status.Build.StartedAt = startedAt
	m.status.UpdatedAt = time.Now()
}

// CompleteBuild stores the latest build result and updates the phase.
func (m *Manager) CompleteBuild(result BuildResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if result.FinishedAt.IsZero() {
		result.FinishedAt = time.Now()
	}
	if result.StartedAt.IsZero() {
		result.StartedAt = result.FinishedAt
	}
	if result.DurationMs == 0 {
		result.DurationMs = result.FinishedAt.Sub(result.StartedAt).Milliseconds()
	}
	if len(result.Output) > maxBuildOutputBytes {
		result.Output = result.Output[:maxBuildOutputBytes] + "\n... (truncated)"
	}
	result.Errors = append([]BuildError{}, result.Errors...)
	m.status.Build = result
	if !result.Success {
		m.status.Phase = PhaseCrashed
		m.status.PID = 0
		m.status.Port = 0
		m.status.LastError = "build failed"
	}
	m.status.UpdatedAt = time.Now()
}

// RestoreProcessAfterBuildFailure keeps an existing application process visible
// in status after a failed rebuild while preserving the build failure details.
func (m *Manager) RestoreProcessAfterBuildFailure(pid, port int) {
	if pid <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.PID = pid
	m.status.Port = port
	m.status.Phase = PhaseRunning
	m.status.LastError = "build failed"
	m.status.UpdatedAt = time.Now()
}

// MarkProcessStarted records a newly started application process.
// A non-positive port leaves any port already detected by SetPort untouched.
func (m *Manager) MarkProcessStarted(pid, port int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.startedOnce {
		m.status.RestartCount++
	}
	m.startedOnce = true
	m.status.PID = pid
	if port > 0 {
		// Preserve a port detected from early application output when no port was parsed from arguments.
		m.status.Port = port
	}
	m.status.Phase = PhaseRunning
	m.status.LastError = ""
	m.status.UpdatedAt = time.Now()
}

// SetPort updates the detected application listen port.
func (m *Manager) SetPort(port int) {
	if port <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Port = port
	m.status.UpdatedAt = time.Now()
}

// MarkProcessExited records an unexpected application exit.
func (m *Manager) MarkProcessExited(exitCode int, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Phase = PhaseCrashed
	m.status.PID = 0
	m.status.Port = 0
	if message == "" {
		message = fmt.Sprintf("application exited with code %d", exitCode)
	}
	m.status.LastError = message
	m.status.UpdatedAt = time.Now()
}

// MarkStopped records an intentional session stop.
func (m *Manager) MarkStopped() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.status.Phase = PhaseStopped
	m.status.PID = 0
	m.status.Port = 0
	m.status.UpdatedAt = time.Now()
}

// AppendLog appends one structured log entry to the ring buffer.
func (m *Manager) AppendLog(source LogSource, stream LogStream, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.status.UpdatedAt = now
	entry := LogEntry{
		Cursor:  m.logs.nextCursor + 1,
		Time:    now,
		Source:  source,
		Stream:  stream,
		Message: message,
	}
	m.logs.nextCursor = entry.Cursor
	m.logs.entries = append(m.logs.entries, entry)
	m.logs.bytes += len(message)
	for len(m.logs.entries) > defaultMaxLogEntries || (m.logs.bytes > defaultMaxLogBytes && len(m.logs.entries) > 1) {
		dropped := m.logs.entries[0]
		m.logs.entries = m.logs.entries[1:]
		m.logs.bytes -= len(dropped.Message)
	}
	// Drop references to old backing arrays so long sessions do not retain discarded memory.
	if cap(m.logs.entries) > defaultMaxLogEntries*2 {
		compacted := make([]LogEntry, len(m.logs.entries))
		copy(compacted, m.logs.entries)
		m.logs.entries = compacted
	}
}

// Logs returns retained log entries newer than the given cursor.
func (m *Manager) Logs(since int64, limit int) LogPage {
	if limit <= 0 {
		limit = defaultLogPageLimit
	}
	if limit > maxLogPageLimit {
		limit = maxLogPageLimit
	}
	if since < 0 {
		since = 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	page := LogPage{
		Entries:    make([]LogEntry, 0),
		NextCursor: since,
		LastCursor: m.logs.nextCursor,
	}
	if len(m.logs.entries) > 0 {
		page.FirstCursor = m.logs.entries[0].Cursor
		if since+1 < page.FirstCursor {
			page.Truncated = true
		}
	}
	for _, entry := range m.logs.entries {
		if entry.Cursor <= since {
			continue
		}
		if len(page.Entries) >= limit {
			break
		}
		page.Entries = append(page.Entries, entry)
		page.NextCursor = entry.Cursor
	}
	if len(page.Entries) == 0 && page.LastCursor > page.NextCursor && !page.Truncated {
		// When entries exist but none are returned, keep the caller at the same cursor.
		page.NextCursor = since
	}
	return page
}

// cloneStatus copies a status value including slices for safe concurrent use.
func cloneStatus(status Status) Status {
	status.Build.Errors = append([]BuildError{}, status.Build.Errors...)
	return status
}

// ParseBuildErrors extracts structured compiler diagnostics from build output.
func ParseBuildErrors(output string) []BuildError {
	var errors []BuildError
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		matches := buildErrorPattern.FindStringSubmatch(trimmed)
		if matches == nil {
			continue
		}
		lineNumber := 0
		if _, err := fmt.Sscanf(matches[2], "%d", &lineNumber); err != nil {
			continue
		}
		column := 0
		if matches[3] != "" {
			if _, err := fmt.Sscanf(matches[3], "%d", &column); err != nil {
				column = 0
			}
		}
		errors = append(errors, BuildError{
			File:    matches[1],
			Line:    lineNumber,
			Column:  column,
			Message: strings.TrimSpace(matches[4]),
		})
	}
	return errors
}

// hashString computes a small FNV-1a hash used only as a fallback identifier component.
func hashString(value string) uint64 {
	var hash uint64 = 14695981039346656037
	for index := 0; index < len(value); index++ {
		hash ^= uint64(value[index])
		hash *= 1099511628211
	}
	return hash
}
