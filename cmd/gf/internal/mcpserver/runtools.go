// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements stateful MCP tools that discover and control `gf run` sessions.

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2/os/gcmd"

	"github.com/gogf/gf/cmd/gf/v2/internal/runstate"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/cmdline"
)

const (
	// runStartTool starts or attaches to a hot-reload run session.
	runStartTool = "gf_run_start"
	// runStatusTool returns structured status for a hot-reload run session.
	runStatusTool = "gf_run_status"
	// runLogsTool returns incremental log entries for a hot-reload run session.
	runLogsTool = "gf_run_logs"
	// runStopTool stops a hot-reload run session and cleans up its process tree.
	runStopTool = "gf_run_stop"

	// runTaskIDArgument names the argument that identifies a run task.
	runTaskIDArgument = "taskId"
	// runCursorArgument names the incremental log cursor argument.
	runCursorArgument = "cursor"
	// runLimitArgument names the log page size argument.
	runLimitArgument = "limit"
	// runFileArgument names the Go source file argument passed to `gf run`.
	runFileArgument = "FILE"
	// runOutputPathArgument names the built binary output directory argument.
	runOutputPathArgument = "path"
	// runExtraArgument names extra `go build` options.
	runExtraArgument = "extra"
	// runProcessArgsArgument names custom application arguments.
	runProcessArgsArgument = "args"
	// runWatchPathsArgument names additional watch directories.
	runWatchPathsArgument = "watchPaths"
	// runIgnorePatternsArgument names custom watcher ignore patterns.
	runIgnorePatternsArgument = "ignorePatterns"

	// runControlCallTimeout bounds one control HTTP request.
	runControlCallTimeout = 10 * time.Second
	// runStatusPollTimeout bounds one status poll while stopping.
	runStatusPollTimeout = 1 * time.Second
	// runDiscoveryWaitTimeout bounds waiting for a started session to publish discovery.
	runDiscoveryWaitTimeout = 5 * time.Second
	// runStopTimeout bounds waiting for a stop request to complete.
	runStopTimeout = 15 * time.Second
	// runShutdownTimeout bounds cleanup of managed tasks when the MCP server exits.
	runShutdownTimeout = 30 * time.Second
	// runPollInterval is the polling interval used while waiting for state changes.
	runPollInterval = 25 * time.Millisecond
	// runLogDefaultLimit is the default number of log entries returned per call.
	runLogDefaultLimit = 200
	// runLogMaxLimit is the maximum number of log entries accepted per call.
	runLogMaxLimit = 1000
	// maxRunOutputLines bounds diagnostic lines captured from a starting gf run child.
	maxRunOutputLines = 60
	// maxRunOutputBytes bounds diagnostic bytes captured from a starting gf run child.
	maxRunOutputBytes = 8 * 1024
	// maxControlResponseBytes bounds control response bodies read by the MCP server.
	maxControlResponseBytes = 4 * 1024 * 1024
	// allowedBuildExtraFlags lists the go build options accepted from gf_run_start.
	allowedBuildExtraFlags = "-mod, -tags, -trimpath, -race, -gcflags, -asmflags, -ldflags"
	// allowedBuildExtraModValues lists accepted -mod option values.
	allowedBuildExtraModValues = "mod, readonly, vendor"
)

// runProcessHandle is the subset of a managed gf run process used by run tools.
type runProcessHandle interface {
	PID() int
	Done() <-chan struct{}
	Wait() (int, error)
	Terminate(ctx context.Context, grace time.Duration) error
	Kill() error
}

// runProcessStarter starts one long-running gf run process for the MCP server.
type runProcessStarter func(ctx context.Context, binary string, args []string, dir string, callbacks runstate.ProcessCallbacks) (runProcessHandle, error)

// runTool is an MCP tool definition for controlling a `gf run` session.
type runTool struct {
	tool
}

// runTask tracks one active or discovered `gf run` session.
type runTask struct {
	mu         sync.Mutex         // mu protects discovery and lastStatus.
	id         string             // id is the session identifier exposed as taskId.
	root       string             // root is the canonical workspace root.
	managed    bool               // managed reports whether this server started the process.
	discovery  runstate.Discovery // discovery holds the loopback control endpoint metadata.
	process    runProcessHandle   // process is the managed gf run child process, if any.
	lastStatus *runstate.Status   // lastStatus caches the latest fetched status.
}

// decodedRunArguments holds validated raw run tool arguments and the working directory.
type decodedRunArguments struct {
	workingDirectory string                     // workingDirectory is the optional cwd argument.
	raw              map[string]json.RawMessage // raw holds the original argument values.
}

// runOutputBuffer keeps bounded diagnostic output from a starting gf run child.
type runOutputBuffer struct {
	mu       sync.Mutex // mu protects lines and bytes.
	lines    []string   // lines holds retained output lines.
	bytes    int        // bytes is the approximate retained byte count.
	maxLines int        // maxLines is the maximum retained line count.
	maxBytes int        // maxBytes is the maximum retained byte count.
}

// controlErrorResponse is the JSON error payload returned by control endpoints.
type controlErrorResponse struct {
	Error string `json:"error"` // Error describes why the control request failed.
}

// runControlClient calls a loopback run control endpoint.
type runControlClient struct {
	address string       // address is the loopback host:port control endpoint.
	token   string       // token authenticates control requests.
	root    string       // root is the canonical workspace root bound to the endpoint.
	client  *http.Client // client performs HTTP requests with a bounded timeout.
}

// buildRunTools builds MCP tool definitions for discovering and controlling gf run sessions.
func (s *Server) buildRunTools() []runTool {
	startArguments := []toolArgument{
		{
			Name:        runFileArgument,
			Description: "Go source file to build and run. It must stay within the allowed workspace root.",
			Type:        gcmd.ArgumentTypeString,
			Required:    true,
			IsArg:       true,
		},
		{
			Name:        runOutputPathArgument,
			Description: "Directory for the built binary. Relative paths resolve against the working directory.",
			Type:        gcmd.ArgumentTypeString,
		},
		{
			Name:        runExtraArgument,
			Description: "Extra options passed to go build. Allowed options: -mod (mod|readonly|vendor), -tags, -trimpath, -race, -gcflags, -asmflags, -ldflags.",
			Type:        gcmd.ArgumentTypeString,
		},
		{
			Name:        runProcessArgsArgument,
			Description: "Custom arguments passed to the running application using shell-style quoting.",
			Type:        gcmd.ArgumentTypeString,
		},
		{
			Name:        runWatchPathsArgument,
			Description: "Comma-separated additional watch directories inside the workspace root.",
			Type:        gcmd.ArgumentTypeString,
		},
		{
			Name:        runIgnorePatternsArgument,
			Description: "Comma-separated custom watcher ignore patterns.",
			Type:        gcmd.ArgumentTypeString,
		},
	}
	lookupArguments := []toolArgument{
		{
			Name:        runTaskIDArgument,
			Description: "Task identifier returned by gf_run_start or discovered by gf_run_status. When omitted the active session for the working directory is used.",
			Type:        gcmd.ArgumentTypeString,
		},
	}
	logsArguments := []toolArgument{
		{
			Name:        runTaskIDArgument,
			Description: "Task identifier returned by gf_run_start or discovered by gf_run_status. When omitted the active session for the working directory is used.",
			Type:        gcmd.ArgumentTypeString,
		},
		{
			Name:        runCursorArgument,
			Description: "Return log entries with cursors greater than this value.",
			Type:        gcmd.ArgumentTypeInt,
			Default:     int64(0),
			HasDefault:  true,
		},
		{
			Name:        runLimitArgument,
			Description: "Maximum number of log entries to return (1-1000).",
			Type:        gcmd.ArgumentTypeInt,
			Default:     int64(runLogDefaultLimit),
			HasDefault:  true,
		},
	}
	stopArguments := []toolArgument{
		{
			Name:        runTaskIDArgument,
			Description: "Task identifier returned by gf_run_start or discovered by gf_run_status. When omitted the active session for the working directory is used.",
			Type:        gcmd.ArgumentTypeString,
		},
	}
	return []runTool{
		{
			tool: tool{
				Name: runStartTool,
				Description: "Start a gf run hot-reload session with a local control endpoint and return its task identifier and initial status without waiting for the long-running process. " +
					"Use this tool for agent-managed sessions: it launches `gf run --control` for the workspace and reuses an existing session when one is already running. " +
					"Use `gf run --control` directly from a terminal when you want to operate the session yourself. " +
					"The loopback control endpoint requires a random bearer token from a discovery file under the system temp directory (mode 0600); " +
					"it does not isolate other processes running as the same OS user, and a crashed session may leave a stale discovery file.",
				Command:   []string{"run"},
				Arguments: startArguments,
				Risks:     []commandRisk{riskModifiesProject, riskDependsExternal},
			},
		},
		{
			tool: tool{
				Name:        runStatusTool,
				Description: "Return structured status for an active gf run session, including phase, process information, restart count, latest build result and compiler errors.",
				Command:     []string{"run"},
				Arguments:   lookupArguments,
				Risks:       []commandRisk{riskReadOnly},
			},
		},
		{
			tool: tool{
				Name:        runLogsTool,
				Description: "Return an incremental page of gf run logs using a cursor, including a next cursor and truncation marker.",
				Command:     []string{"run"},
				Arguments:   logsArguments,
				Risks:       []commandRisk{riskReadOnly},
			},
		},
		{
			tool: tool{
				Name:        runStopTool,
				Description: "Stop an active gf run session, clean up its process tree and discovery state, and confirm the stopped status.",
				Command:     []string{"run"},
				Arguments:   stopArguments,
				Risks:       []commandRisk{riskModifiesProject},
			},
		},
	}
}

// runToolHandler creates an SDK tool handler bound to one run control tool.
func (s *Server) runToolHandler(definition runTool) sdkmcp.ToolHandler {
	return func(ctx context.Context, request *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		if request == nil || request.Params == nil {
			return encodeToolResult(toolResponse{
				ExitCode: -1,
				Error:    "tool call parameters are missing",
			}, true), nil
		}
		started := time.Now()
		response, isError := s.callRunTool(ctx, definition, request.Params.Arguments)
		s.logInvocation(definition.Name, started, response, isError)
		return encodeToolResult(response, isError), nil
	}
}

// callRunTool dispatches one run control tool call.
func (s *Server) callRunTool(ctx context.Context, definition runTool, rawArguments json.RawMessage) (toolResponse, bool) {
	switch definition.Name {
	case runStartTool:
		return s.callRunStart(ctx, definition, rawArguments)
	case runStatusTool:
		return s.callRunStatus(ctx, definition, rawArguments)
	case runLogsTool:
		return s.callRunLogs(ctx, definition, rawArguments)
	case runStopTool:
		return s.callRunStop(ctx, definition, rawArguments)
	default:
		return toolResponse{
			ExitCode: -1,
			Error:    fmt.Sprintf("unknown run tool %q", definition.Name),
		}, true
	}
}

// callRunStart starts a managed gf run session or rejects a duplicate when one already exists.
func (s *Server) callRunStart(ctx context.Context, definition runTool, rawArguments json.RawMessage) (toolResponse, bool) {
	decoded, err := decodeRunToolArguments(definition.tool, rawArguments)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	workingDir, err := s.workspace.resolve(decoded.workingDirectory)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	root := runstate.CanonicalRoot(workingDir)
	file, err := decoded.requiredString(runFileArgument)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	if strings.TrimSpace(file) == "" {
		return toolResponse{ExitCode: -1, Error: fmt.Sprintf("argument %q must not be empty", runFileArgument)}, true
	}
	if strings.HasPrefix(file, "-") {
		return toolResponse{ExitCode: -1, Error: fmt.Sprintf(`argument %q must not start with "-"`, runFileArgument)}, true
	}
	if err = s.validateRunFilePath(workingDir, file, "source file"); err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	args := []string{"run", "-control=true"}
	if outputPath, ok, pathErr := decoded.optionalString(runOutputPathArgument); pathErr != nil {
		return toolResponse{ExitCode: -1, Error: pathErr.Error()}, true
	} else if ok && outputPath != "" {
		if checkErr := s.validateRunFilePath(workingDir, outputPath, "output path"); checkErr != nil {
			return toolResponse{ExitCode: -1, Error: checkErr.Error()}, true
		}
		args = append(args, "-"+runOutputPathArgument+"="+outputPath)
	}
	if extra, ok, extraErr := decoded.optionalString(runExtraArgument); extraErr != nil {
		return toolResponse{ExitCode: -1, Error: extraErr.Error()}, true
	} else if ok && extra != "" {
		if validateErr := validateBuildExtra(extra); validateErr != nil {
			return toolResponse{ExitCode: -1, Error: validateErr.Error()}, true
		}
		args = append(args, "-"+runExtraArgument+"="+extra)
	}
	if processArgs, ok, processErr := decoded.optionalString(runProcessArgsArgument); processErr != nil {
		return toolResponse{ExitCode: -1, Error: processErr.Error()}, true
	} else if ok && processArgs != "" {
		args = append(args, "-"+runProcessArgsArgument+"="+processArgs)
	}
	if watchPaths, ok, watchErr := decoded.optionalString(runWatchPathsArgument); watchErr != nil {
		return toolResponse{ExitCode: -1, Error: watchErr.Error()}, true
	} else if ok && watchPaths != "" {
		for _, watchPath := range splitRunCSV(watchPaths) {
			if checkErr := s.validateRunFilePath(workingDir, watchPath, "watch path"); checkErr != nil {
				return toolResponse{ExitCode: -1, Error: checkErr.Error()}, true
			}
		}
		args = append(args, "-"+runWatchPathsArgument+"="+watchPaths)
	}
	if ignorePatterns, ok, ignoreErr := decoded.optionalString(runIgnorePatternsArgument); ignoreErr != nil {
		return toolResponse{ExitCode: -1, Error: ignoreErr.Error()}, true
	} else if ok && ignorePatterns != "" {
		args = append(args, "-"+runIgnorePatternsArgument+"="+ignorePatterns)
	}
	args = append(args, file)

	if existingDiscovery, discoveryErr := s.liveRunDiscovery(root); discoveryErr != nil {
		return toolResponse{ExitCode: -1, Error: discoveryErr.Error()}, true
	} else if existingDiscovery != nil {
		return toolResponse{
			ExitCode: -1,
			TaskID:   existingDiscovery.SessionID,
			Error:    fmt.Sprintf("gf run session %s is already active for workspace %q; stop it before starting another", existingDiscovery.SessionID, root),
		}, true
	}
	if existingTask := s.findAliveRunTaskByRoot(root); existingTask != nil {
		return toolResponse{
			ExitCode: -1,
			TaskID:   existingTask.id,
			Error:    fmt.Sprintf("gf run session %s is already active for workspace %q; stop it before starting another", existingTask.id, root),
		}, true
	}

	output := newRunOutputBuffer(maxRunOutputLines, maxRunOutputBytes)
	callbacks := runstate.ProcessCallbacks{
		OnLine: func(stream, line string) {
			output.Add(stream, line)
		},
	}
	process, err := s.runStarter(context.Background(), s.executable, args, workingDir, callbacks)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: fmt.Sprintf("start gf run: %v", err)}, true
	}

	discovery, err := s.waitForRunDiscovery(ctx, root, process, output)
	if err != nil {
		s.cleanupFailedRunStart(root, process, nil)
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	task := &runTask{
		id:        discovery.SessionID,
		root:      discovery.Root,
		managed:   true,
		discovery: *discovery,
		process:   process,
	}
	s.registerRunTask(task)
	status, statusErr := s.fetchRunStatus(ctx, task)
	if statusErr != nil {
		s.cleanupFailedRunStart(root, process, task)
		s.removeRunTask(task.id)
		return toolResponse{
			ExitCode: -1,
			TaskID:   task.id,
			Error:    statusErr.Error(),
		}, true
	}
	return toolResponse{
		ExitCode: 0,
		TaskID:   task.id,
		Run:      &status,
	}, false
}

// callRunStatus returns the current structured status for a run task.
func (s *Server) callRunStatus(ctx context.Context, definition runTool, rawArguments json.RawMessage) (toolResponse, bool) {
	decoded, err := decodeRunToolArguments(definition.tool, rawArguments)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	task, err := s.resolveRunTask(decoded)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	status, err := s.fetchRunStatus(ctx, task)
	if err != nil {
		return toolResponse{ExitCode: -1, TaskID: task.id, Error: err.Error()}, true
	}
	return toolResponse{
		ExitCode: 0,
		TaskID:   task.id,
		Run:      &status,
	}, false
}

// callRunLogs returns an incremental page of logs for a run task.
func (s *Server) callRunLogs(ctx context.Context, definition runTool, rawArguments json.RawMessage) (toolResponse, bool) {
	decoded, err := decodeRunToolArguments(definition.tool, rawArguments)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	task, err := s.resolveRunTask(decoded)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	cursor, hasCursor, err := decoded.optionalInt(runCursorArgument)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	if !hasCursor {
		cursor = 0
	}
	if cursor < 0 {
		return toolResponse{ExitCode: -1, Error: fmt.Sprintf("argument %q must be non-negative", runCursorArgument)}, true
	}
	limit, hasLimit, err := decoded.optionalInt(runLimitArgument)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	pageLimit := 0
	if hasLimit {
		if limit <= 0 || limit > runLogMaxLimit {
			return toolResponse{
				ExitCode: -1,
				Error:    fmt.Sprintf("argument %q must be between 1 and %d", runLimitArgument, runLogMaxLimit),
			}, true
		}
		pageLimit = int(limit)
	}
	page, err := task.controlClient().logs(ctx, cursor, pageLimit)
	if err != nil {
		return toolResponse{ExitCode: -1, TaskID: task.id, Error: err.Error()}, true
	}
	return toolResponse{
		ExitCode: 0,
		TaskID:   task.id,
		Logs:     &page,
	}, false
}

// callRunStop stops a run task and confirms cleanup.
func (s *Server) callRunStop(ctx context.Context, definition runTool, rawArguments json.RawMessage) (toolResponse, bool) {
	decoded, err := decodeRunToolArguments(definition.tool, rawArguments)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	task, err := s.resolveRunTask(decoded)
	if err != nil {
		return toolResponse{ExitCode: -1, Error: err.Error()}, true
	}
	status, err := s.stopRunTask(ctx, task)
	if err != nil {
		response := toolResponse{ExitCode: -1, TaskID: task.id, Error: err.Error()}
		if status != nil {
			response.Run = status
		}
		return response, true
	}
	return toolResponse{
		ExitCode: 0,
		TaskID:   task.id,
		Stopped:  true,
		Run:      status,
	}, false
}

// waitForRunDiscovery waits until the started gf run child publishes matching discovery metadata.
func (s *Server) waitForRunDiscovery(ctx context.Context, root string, process runProcessHandle, output *runOutputBuffer) (*runstate.Discovery, error) {
	waitTimeout := runDiscoveryWaitTimeout
	if s.timeout > 0 && s.timeout < waitTimeout {
		waitTimeout = s.timeout
	}
	timer := time.NewTimer(waitTimeout)
	defer timer.Stop()
	ticker := time.NewTicker(runPollInterval)
	defer ticker.Stop()
	pid := process.PID()
	for {
		select {
		case <-process.Done():
			exitCode, waitErr := process.Wait()
			return nil, newRunStartFailure(exitCode, waitErr, output.String())
		default:
		}
		discovery, err := runstate.ReadDiscovery(root)
		if err != nil {
			return nil, err
		}
		if discovery != nil {
			if discovery.PID == pid && runstate.ProcessAlive(discovery.PID) {
				return discovery, nil
			}
			if discovery.PID != pid && runstate.ProcessAlive(discovery.PID) {
				return nil, fmt.Errorf("workspace %q is already managed by gf run session %s", root, discovery.SessionID)
			}
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("start gf run canceled: %w", ctx.Err())
		case <-process.Done():
			exitCode, waitErr := process.Wait()
			return nil, newRunStartFailure(exitCode, waitErr, output.String())
		case <-timer.C:
			return nil, fmt.Errorf(
				"timed out waiting for gf run control endpoint after %s; output: %s",
				waitTimeout,
				outputSummary(output.String()),
			)
		case <-ticker.C:
		}
	}
}

// newRunStartFailure builds a diagnostic error from a gf run child that exited before readiness.
func newRunStartFailure(exitCode int, waitErr error, output string) error {
	detail := fmt.Sprintf("gf run exited with code %d before exposing its control endpoint", exitCode)
	if exitCode < 0 && waitErr != nil {
		detail = fmt.Sprintf("gf run exited before exposing its control endpoint: %v", waitErr)
	}
	if summary := outputSummary(output); summary != "" {
		detail += "; output: " + summary
	}
	return errors.New(detail)
}

// outputSummary trims diagnostic output for inclusion in an error message.
func outputSummary(output string) string {
	trimmed := strings.TrimSpace(output)
	if len(trimmed) <= maxRunOutputBytes {
		return trimmed
	}
	return trimmed[len(trimmed)-maxRunOutputBytes:]
}

// cleanupFailedRunStart terminates a child that failed to become a ready run session.
func (s *Server) cleanupFailedRunStart(root string, process runProcessHandle, task *runTask) {
	if process != nil {
		select {
		case <-process.Done():
		default:
			cleanupCtx, cancel := context.WithTimeout(context.Background(), runStopTimeout)
			if err := process.Terminate(cleanupCtx, 2*time.Second); err != nil {
				s.logRunWarning("terminate failed gf run start", "error", err)
				if killErr := process.Kill(); killErr != nil {
					s.logRunWarning("kill failed gf run start", "error", killErr)
				}
			}
			cancel()
		}
		discovery, err := runstate.ReadDiscovery(root)
		if err != nil {
			s.logRunWarning("read gf run discovery during start cleanup", "error", err)
		} else if discovery != nil && discovery.PID == process.PID() {
			if removeErr := runstate.RemoveDiscovery(root, discovery.SessionID); removeErr != nil {
				s.logRunWarning("remove failed gf run discovery", "error", removeErr)
			}
		}
	}
	if task != nil && task.managed {
		lastStatus := task.lastStatusCopy()
		if lastStatus != nil && lastStatus.PID > 0 && runstate.ProcessAlive(lastStatus.PID) {
			if killErr := runstate.ForceKillProcess(lastStatus.PID); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
				s.logRunWarning("kill failed application during start cleanup", "pid", lastStatus.PID, "error", killErr)
			}
		}
	}
}

// logRunWarning records a structured warning when the server has a logger.
func (s *Server) logRunWarning(message string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(message, args...)
	}
}

// validateRunFilePath verifies that a path used by gf run stays inside the allowed workspace root.
// Missing paths are resolved through their nearest existing ancestor so a symlinked parent cannot
// redirect builds, outputs or watch paths outside the root.
func (s *Server) validateRunFilePath(baseDir, candidate, label string) error {
	if strings.ContainsRune(candidate, '\x00') {
		return fmt.Errorf("%s path %q contains a NUL byte", label, candidate)
	}
	resolved := candidate
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(baseDir, resolved)
	}
	absolute, err := filepath.Abs(resolved)
	if err != nil {
		return fmt.Errorf("resolve %s path %q: %w", label, candidate, err)
	}
	if !pathWithin(s.workspace.root, absolute) {
		return fmt.Errorf("%s path %q is outside the allowed root %q", label, candidate, s.workspace.root)
	}
	evaluated, err := resolveExistingAncestor(absolute)
	if err != nil {
		return fmt.Errorf("resolve %s path %q: %w", label, candidate, err)
	}
	if !pathWithin(s.workspace.root, evaluated) {
		return fmt.Errorf("%s path %q is outside the allowed root %q", label, candidate, s.workspace.root)
	}
	return nil
}

// resolveExistingAncestor resolves symlinks for the nearest existing ancestor of an absolute path.
// A symlink whose target does not exist is rejected instead of being treated as missing.
func resolveExistingAncestor(absolute string) (string, error) {
	current := absolute
	suffix := make([]string, 0)
	for {
		if _, lstatErr := os.Lstat(current); lstatErr == nil {
			resolved, evalErr := filepath.EvalSymlinks(current)
			if evalErr != nil {
				return "", evalErr
			}
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return filepath.Clean(resolved), nil
		} else if !os.IsNotExist(lstatErr) {
			return "", lstatErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return filepath.Clean(absolute), nil
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

// splitRunCSV splits comma-separated CLI values and trims blank entries.
func splitRunCSV(value string) []string {
	parts := strings.Split(value, ",")
	results := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			results = append(results, trimmed)
		}
	}
	return results
}

// decodeRunToolArguments validates raw run tool arguments and extracts the working directory.
func decodeRunToolArguments(definition tool, rawArguments json.RawMessage) (decodedRunArguments, error) {
	rawObject, err := decodeArgumentObject(rawArguments)
	if err != nil {
		return decodedRunArguments{}, err
	}
	allowed := make(map[string]struct{}, len(definition.Arguments)+1)
	allowed[workingDirectoryArgument] = struct{}{}
	for _, argument := range definition.Arguments {
		allowed[argument.Name] = struct{}{}
	}
	if len(rawObject) > maxToolArgumentCount {
		return decodedRunArguments{}, fmt.Errorf("too many arguments: got %d, limit is %d", len(rawObject), maxToolArgumentCount)
	}
	totalRawLength := 0
	for name, rawValue := range rawObject {
		if _, ok := allowed[name]; !ok {
			return decodedRunArguments{}, fmt.Errorf("unknown argument %q", name)
		}
		totalRawLength += len(rawValue)
	}
	if totalRawLength > maxToolTotalArgumentLength {
		return decodedRunArguments{}, fmt.Errorf("total argument length exceeds %d bytes", maxToolTotalArgumentLength)
	}
	decoded := decodedRunArguments{raw: rawObject}
	if rawWorkingDirectory, ok := rawObject[workingDirectoryArgument]; ok {
		if isJSONNull(rawWorkingDirectory) {
			return decodedRunArguments{}, fmt.Errorf("argument %q must be a string", workingDirectoryArgument)
		}
		if err = json.Unmarshal(rawWorkingDirectory, &decoded.workingDirectory); err != nil {
			return decodedRunArguments{}, fmt.Errorf("argument %q must be a string", workingDirectoryArgument)
		}
	}
	return decoded, nil
}

// requiredString returns a mandatory string argument.
func (d decodedRunArguments) requiredString(name string) (string, error) {
	value, ok, err := d.optionalString(name)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("missing required argument %q", name)
	}
	return value, nil
}

// optionalString returns an optional string argument and whether it was provided.
func (d decodedRunArguments) optionalString(name string) (string, bool, error) {
	rawValue, exists := d.raw[name]
	if !exists || isJSONNull(rawValue) {
		return "", false, nil
	}
	var value string
	if err := json.Unmarshal(rawValue, &value); err != nil {
		return "", false, fmt.Errorf("argument %q must be a string", name)
	}
	if len(value) > maxToolArgumentValueLength {
		return "", false, fmt.Errorf("argument %q exceeds the maximum length of %d bytes", name, maxToolArgumentValueLength)
	}
	if strings.ContainsRune(value, '\x00') {
		return "", false, fmt.Errorf("argument %q must not contain NUL bytes", name)
	}
	return value, true, nil
}

// validateBuildExtra accepts only whitelisted go build options passed through gf_run_start.
func validateBuildExtra(value string) error {
	tokens, err := cmdline.Split(value)
	if err != nil {
		return fmt.Errorf("invalid %s value: %w", runExtraArgument, err)
	}
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		if !strings.HasPrefix(token, "-") || token == "-" {
			return fmt.Errorf("unsupported go build option %q; allowed options: %s", token, allowedBuildExtraFlags)
		}
		name, flagValue, hasValue := splitBuildFlagToken(token)
		switch name {
		case "-trimpath", "-race":
			if hasValue {
				if _, parseErr := strconv.ParseBool(flagValue); parseErr != nil {
					return fmt.Errorf("go build option %q expects a boolean value", name)
				}
			}
			continue
		case "-mod", "-tags", "-gcflags", "-asmflags", "-ldflags":
			if !hasValue {
				if index+1 >= len(tokens) {
					return fmt.Errorf("go build option %q requires a value", name)
				}
				index++
				flagValue = tokens[index]
			}
			if flagValue == "" {
				return fmt.Errorf("go build option %q requires a non-empty value", name)
			}
			if name == "-mod" && flagValue != "mod" && flagValue != "readonly" && flagValue != "vendor" {
				return fmt.Errorf("go build option -mod must be one of: %s", allowedBuildExtraModValues)
			}
		default:
			return fmt.Errorf("unsupported go build option %q; allowed options: %s", name, allowedBuildExtraFlags)
		}
	}
	return nil
}

// splitBuildFlagToken splits -flag=value tokens.
func splitBuildFlagToken(token string) (name, value string, hasValue bool) {
	if separator := strings.IndexByte(token, '='); separator >= 0 {
		return token[:separator], token[separator+1:], true
	}
	return token, "", false
}

// optionalInt returns an optional integer argument and whether it was provided.
func (d decodedRunArguments) optionalInt(name string) (int64, bool, error) {
	rawValue, exists := d.raw[name]
	if !exists || isJSONNull(rawValue) {
		return 0, false, nil
	}
	decoded, err := decodeArgumentValue(toolArgument{Name: name, Type: gcmd.ArgumentTypeInt}, rawValue)
	if err != nil {
		return 0, false, err
	}
	value, err := strconv.ParseInt(decoded.Text, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("argument %q must be an integer", name)
	}
	return value, true, nil
}

// liveRunDiscovery reads discovery metadata and cleans it up when its process is gone.
func (s *Server) liveRunDiscovery(root string) (*runstate.Discovery, error) {
	discovery, err := runstate.ReadDiscovery(root)
	if err != nil {
		return nil, err
	}
	if discovery == nil {
		return nil, nil
	}
	if !runstate.ProcessAlive(discovery.PID) {
		if removeErr := runstate.RemoveDiscovery(root, discovery.SessionID); removeErr != nil {
			s.logRunWarning("remove stale gf run discovery", "root", root, "sessionId", discovery.SessionID, "error", removeErr)
		}
		return nil, nil
	}
	return discovery, nil
}

// findAliveRunTaskByRoot returns a tracked active task for the workspace root.
func (s *Server) findAliveRunTaskByRoot(root string) *runTask {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	for _, task := range s.runTasks {
		if task.root == root && task.alive() {
			return task
		}
	}
	return nil
}

// registerRunTask stores a newly started managed task.
func (s *Server) registerRunTask(task *runTask) {
	s.runMu.Lock()
	if _, exists := s.runTasks[task.id]; !exists {
		s.runTasks[task.id] = task
	}
	s.runMu.Unlock()
}

// taskFromDiscovery returns a tracked task for discovered metadata, creating one when needed.
func (s *Server) taskFromDiscovery(discovery *runstate.Discovery) *runTask {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if existing, ok := s.runTasks[discovery.SessionID]; ok {
		existing.mu.Lock()
		existing.discovery = *discovery
		existing.mu.Unlock()
		return existing
	}
	task := &runTask{
		id:        discovery.SessionID,
		root:      discovery.Root,
		managed:   false,
		discovery: *discovery,
	}
	s.runTasks[task.id] = task
	return task
}

// removeRunTask removes a task from the server registry.
func (s *Server) removeRunTask(taskID string) {
	s.runMu.Lock()
	delete(s.runTasks, taskID)
	s.runMu.Unlock()
}

// resolveRunTask finds a task by taskId or by discovering the active session for the working directory.
func (s *Server) resolveRunTask(decoded decodedRunArguments) (*runTask, error) {
	workingDir, err := s.workspace.resolve(decoded.workingDirectory)
	if err != nil {
		return nil, err
	}
	root := runstate.CanonicalRoot(workingDir)
	taskID, hasTaskID, err := decoded.optionalString(runTaskIDArgument)
	if err != nil {
		return nil, err
	}
	if hasTaskID && taskID != "" {
		s.runMu.Lock()
		task := s.runTasks[taskID]
		s.runMu.Unlock()
		if task != nil {
			if runstate.CanonicalRoot(task.root) != root {
				return nil, fmt.Errorf("run task %q belongs to workspace %q, not %q", taskID, task.root, root)
			}
			return task, nil
		}
		discovery, discoveryErr := s.liveRunDiscovery(root)
		if discoveryErr != nil {
			return nil, discoveryErr
		}
		if discovery != nil && discovery.SessionID == taskID {
			return s.taskFromDiscovery(discovery), nil
		}
		return nil, fmt.Errorf("unknown run task %q for workspace %q", taskID, root)
	}
	if task := s.findAliveRunTaskByRoot(root); task != nil {
		return task, nil
	}
	discovery, err := s.liveRunDiscovery(root)
	if err != nil {
		return nil, err
	}
	if discovery == nil {
		return nil, fmt.Errorf("no active gf run session for workspace %q; start one with %s", root, runStartTool)
	}
	return s.taskFromDiscovery(discovery), nil
}

// fetchRunStatus fetches and caches structured status for a task.
func (s *Server) fetchRunStatus(ctx context.Context, task *runTask) (runstate.Status, error) {
	status, err := task.controlClient().status(ctx)
	if err != nil {
		return runstate.Status{}, err
	}
	task.setLastStatus(status)
	return status, nil
}

// stopRunTask requests a graceful stop, waits for confirmation and cleans up managed resources.
func (s *Server) stopRunTask(ctx context.Context, task *runTask) (*runstate.Status, error) {
	client := task.controlClient()
	var lastStatus *runstate.Status
	if status, err := client.status(ctx); err == nil {
		task.setLastStatus(status)
		copied := status
		lastStatus = &copied
	} else {
		lastStatus = task.lastStatusCopy()
	}

	stopErr := client.stop(ctx)
	stopped := false
	deadline := time.Now().Add(runStopTimeout)
	if stopErr == nil {
		ticker := time.NewTicker(runPollInterval)
		for !stopped {
			if s.observeRunStopped(ctx, task, client, &lastStatus) {
				stopped = true
				break
			}
			if time.Now().After(deadline) {
				break
			}
			select {
			case <-ctx.Done():
				ticker.Stop()
				return lastStatus, fmt.Errorf("stop gf run canceled: %w", ctx.Err())
			case <-ticker.C:
			}
		}
		ticker.Stop()
	}

	if !stopped {
		if !task.managed {
			if stopErr != nil {
				return lastStatus, stopErr
			}
			return lastStatus, fmt.Errorf("timed out waiting for gf run session %s to stop", task.id)
		}
		if cleanupErr := s.forceStopManagedRunTask(ctx, task, lastStatus); cleanupErr != nil {
			if stopErr != nil {
				return lastStatus, fmt.Errorf("stop gf run control request: %v; cleanup: %w", stopErr, cleanupErr)
			}
			return lastStatus, cleanupErr
		}
		stopped = true
	}

	if task.managed {
		if cleanupErr := s.cleanupStoppedManagedRunTask(task); cleanupErr != nil {
			return lastStatus, cleanupErr
		}
	} else {
		if removeErr := runstate.RemoveDiscovery(task.root, task.id); removeErr != nil {
			return lastStatus, removeErr
		}
	}
	s.removeRunTask(task.id)
	return finalizeStoppedStatus(lastStatus), nil
}

// observeRunStopped polls control status, discovery and managed process state once.
func (s *Server) observeRunStopped(ctx context.Context, task *runTask, client *runControlClient, lastStatus **runstate.Status) bool {
	if task.managed && task.process != nil {
		select {
		case <-task.process.Done():
			return true
		default:
		}
	}
	statusCtx, cancel := context.WithTimeout(ctx, runStatusPollTimeout)
	status, statusErr := client.status(statusCtx)
	cancel()
	if statusErr == nil {
		task.setLastStatus(status)
		copied := status
		*lastStatus = &copied
		if !task.managed && status.Phase == runstate.PhaseStopped {
			return true
		}
	}
	discovery, err := runstate.ReadDiscovery(task.root)
	if err != nil {
		s.logRunWarning("read gf run discovery while stopping", "taskId", task.id, "error", err)
		return false
	}
	if discovery == nil || discovery.SessionID != task.id {
		return !task.managed
	}
	return false
}

// forceStopManagedRunTask terminates a managed run process tree and its application process.
func (s *Server) forceStopManagedRunTask(ctx context.Context, task *runTask, lastStatus *runstate.Status) error {
	var cleanupErr error
	if task.process != nil {
		select {
		case <-task.process.Done():
		default:
			if err := task.process.Terminate(ctx, 2*time.Second); err != nil {
				cleanupErr = errors.Join(cleanupErr, err)
				if killErr := task.process.Kill(); killErr != nil {
					cleanupErr = errors.Join(cleanupErr, killErr)
				}
			}
		}
	}
	if lastStatus != nil && lastStatus.PID > 0 && runstate.ProcessAlive(lastStatus.PID) {
		if err := runstate.ForceKillProcess(lastStatus.PID); err != nil && !errors.Is(err, os.ErrProcessDone) {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("kill application process %d: %w", lastStatus.PID, err))
		}
	}
	cleanupErr = errors.Join(cleanupErr, s.cleanupStoppedManagedRunTask(task))
	return cleanupErr
}

// cleanupStoppedManagedRunTask removes discovery state left behind by a stopped managed task.
func (s *Server) cleanupStoppedManagedRunTask(task *runTask) error {
	if err := runstate.RemoveDiscovery(task.root, task.id); err != nil {
		return err
	}
	return nil
}

// finalizeStoppedStatus returns a copy of the last status marked as stopped.
func finalizeStoppedStatus(status *runstate.Status) *runstate.Status {
	if status == nil {
		return nil
	}
	stopped := *status
	stopped.Build.Errors = append([]runstate.BuildError{}, status.Build.Errors...)
	stopped.Phase = runstate.PhaseStopped
	stopped.PID = 0
	stopped.Port = 0
	stopped.UpdatedAt = time.Now()
	return &stopped
}

// alive reports whether the task still has a live process or control session.
func (t *runTask) alive() bool {
	if t.managed {
		if t.process == nil {
			return false
		}
		select {
		case <-t.process.Done():
			return false
		default:
			return true
		}
	}
	t.mu.Lock()
	pid := t.discovery.PID
	t.mu.Unlock()
	return runstate.ProcessAlive(pid)
}

// controlClient builds a loopback control client from the task discovery metadata.
func (t *runTask) controlClient() *runControlClient {
	t.mu.Lock()
	discovery := t.discovery
	t.mu.Unlock()
	return &runControlClient{
		address: discovery.Address,
		token:   discovery.Token,
		root:    discovery.Root,
		client:  newRunHTTPClient(),
	}
}

// newRunHTTPClient creates a loopback-only HTTP client that bypasses environment proxies.
func newRunHTTPClient() *http.Client {
	var transport *http.Transport
	if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = defaultTransport.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.Proxy = nil
	return &http.Client{
		Timeout:   runControlCallTimeout,
		Transport: transport,
	}
}

// validateControlAddress rejects non-loopback control endpoints read from discovery files.
func validateControlAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid gf run control address %q: %w", address, err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("gf run control address %q is not a loopback address", address)
	}
	return nil
}

// setLastStatus stores a defensive copy of the latest status.
func (t *runTask) setLastStatus(status runstate.Status) {
	copied := status
	copied.Build.Errors = append([]runstate.BuildError{}, status.Build.Errors...)
	t.mu.Lock()
	t.lastStatus = &copied
	t.mu.Unlock()
}

// lastStatusCopy returns a copy of the latest cached status, if any.
func (t *runTask) lastStatusCopy() *runstate.Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastStatus == nil {
		return nil
	}
	copied := *t.lastStatus
	copied.Build.Errors = append([]runstate.BuildError{}, t.lastStatus.Build.Errors...)
	return &copied
}

// newRunOutputBuffer creates a bounded diagnostic output buffer.
func newRunOutputBuffer(maxLines, maxBytes int) *runOutputBuffer {
	return &runOutputBuffer{
		maxLines: maxLines,
		maxBytes: maxBytes,
	}
}

// Add appends one output line while keeping the buffer within its bounds.
func (b *runOutputBuffer) Add(stream, line string) {
	formatted := line
	if stream == "stderr" {
		formatted = "stderr: " + line
	}
	if len(formatted) > b.maxBytes {
		formatted = formatted[:b.maxBytes]
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, formatted)
	b.bytes += len(formatted)
	for len(b.lines) > b.maxLines || (b.bytes > b.maxBytes && len(b.lines) > 1) {
		dropped := b.lines[0]
		b.lines = b.lines[1:]
		b.bytes -= len(dropped)
	}
}

// String returns the retained lines joined by newlines.
func (b *runOutputBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.lines, "\n")
}

// do sends one authenticated control request and returns a successful response body.
func (c *runControlClient) do(ctx context.Context, method, path string, values url.Values) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateControlAddress(c.address); err != nil {
		return nil, err
	}
	if values == nil {
		values = url.Values{}
	} else {
		values = cloneURLValues(values)
	}
	values.Set("root", c.root)
	requestURL := "http://" + c.address + path
	if encoded := values.Encode(); encoded != "" {
		requestURL += "?" + encoded
	}
	callCtx, cancel := context.WithTimeout(ctx, runControlCallTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(callCtx, method, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create gf run control request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call gf run control endpoint: %w", err)
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxControlResponseBytes+1))
	closeErr := response.Body.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read gf run control response: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close gf run control response: %w", closeErr)
	}
	if len(body) > maxControlResponseBytes {
		return nil, fmt.Errorf("gf run control response exceeds %d bytes", maxControlResponseBytes)
	}
	if response.StatusCode != http.StatusOK {
		message := controlErrorMessage(body)
		if message == "" {
			message = response.Status
		}
		return nil, fmt.Errorf("gf run control request failed: %s", message)
	}
	return body, nil
}

// cloneURLValues copies query values so callers can reuse them safely.
func cloneURLValues(values url.Values) url.Values {
	cloned := make(url.Values, len(values))
	for key, items := range values {
		cloned[key] = append([]string{}, items...)
	}
	return cloned
}

// controlErrorMessage extracts an error message from a control response body.
func controlErrorMessage(body []byte) string {
	var payload controlErrorResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return strings.TrimSpace(string(body))
	}
	return payload.Error
}

// status fetches the current structured run status.
func (c *runControlClient) status(ctx context.Context) (runstate.Status, error) {
	body, err := c.do(ctx, http.MethodGet, "/v1/status", nil)
	if err != nil {
		return runstate.Status{}, err
	}
	var status runstate.Status
	if err = json.Unmarshal(body, &status); err != nil {
		return runstate.Status{}, fmt.Errorf("decode gf run status: %w", err)
	}
	return status, nil
}

// logs fetches an incremental log page after cursor.
func (c *runControlClient) logs(ctx context.Context, cursor int64, limit int) (runstate.LogPage, error) {
	values := url.Values{}
	values.Set(runCursorArgument, strconv.FormatInt(cursor, 10))
	if limit > 0 {
		values.Set(runLimitArgument, strconv.Itoa(limit))
	}
	body, err := c.do(ctx, http.MethodGet, "/v1/logs", values)
	if err != nil {
		return runstate.LogPage{}, err
	}
	var page runstate.LogPage
	if err = json.Unmarshal(body, &page); err != nil {
		return runstate.LogPage{}, fmt.Errorf("decode gf run logs: %w", err)
	}
	return page, nil
}

// stop requests an asynchronous stop from the control endpoint.
func (c *runControlClient) stop(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodPost, "/v1/stop", nil)
	return err
}
