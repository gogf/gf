// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package mcpserver exposes allowlisted gf CLI commands as MCP tools over a pluggable transport.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2/os/gcmd"

	"github.com/gogf/gf/cmd/gf/v2/internal/runstate"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/pathguard"
)

const (
	// defaultTimeout is the default maximum execution time for one tool call.
	defaultTimeout = 2 * time.Minute
	// defaultMaxOutputBytes is the default retained size for each captured output stream.
	defaultMaxOutputBytes = 64 * 1024
	// defaultServerVersion is used when no version is provided by the caller.
	defaultServerVersion = "dev"
	// EnvLogLevel controls structured diagnostic logging written to stderr.
	EnvLogLevel = "GF_MCP_LOG_LEVEL"
)

// Config configures the MCP server and its command execution boundary.
type Config struct {
	Command        *gcmd.Command     // Command is the root gf command tree used to build tools.
	Root           string            // Root is the directory boundary for tool working directories.
	Version        string            // Version is reported to MCP clients as the server version.
	Timeout        time.Duration     // Timeout limits each tool call; non-positive values use the default.
	MaxOutputBytes int               // MaxOutputBytes limits each captured output stream; non-positive values use the default.
	Logger         *slog.Logger      // Logger receives structured diagnostics; nil writes stderr at GF_MCP_LOG_LEVEL.
	runner         commandRunner     // runner overrides subprocess execution in tests.
	allowlist      []allowEntry      // allowlist overrides the default exposed commands in tests.
	runStarter     runProcessStarter // runStarter overrides gf run process startup in tests.
}

// Server serves MCP tool requests using allowlisted gf commands.
type Server struct {
	sdkServer      *sdkmcp.Server           // sdkServer handles protocol framing and version negotiation.
	workspace      *workspace               // workspace validates tool working directories.
	runner         commandRunner            // runner executes gf commands.
	timeout        time.Duration            // timeout limits each tool call.
	maxOutputBytes int                      // maxOutputBytes limits each captured output stream.
	tools          map[string]tool          // tools indexes definitions by MCP tool name.
	composites     map[string]compositeTool // composites indexes workflow tools by MCP tool name.
	runTools       map[string]runTool       // runTools indexes hot-reload control tools.
	runTasks       map[string]*runTask      // runTasks indexes active or discovered gf run sessions.
	executable     string                   // executable is the gf binary used for command and run processes.
	runStarter     runProcessStarter        // runStarter starts long-running gf run processes.
	logger         *slog.Logger             // logger records structured diagnostics on stderr.
	callMu         sync.Mutex               // callMu serializes command execution across concurrent requests.
	runMu          sync.Mutex               // runMu protects runTasks.
}

// NewServer builds an MCP server with allowlisted commands from the gf command tree.
func NewServer(config Config) (*Server, error) {
	if config.Command == nil {
		return nil, fmt.Errorf("root command is required")
	}
	workspace, err := newWorkspace(config.Root)
	if err != nil {
		return nil, err
	}
	allowlist := config.allowlist
	if allowlist == nil {
		allowlist = defaultAllowlist
	}
	definitions, err := buildTools(config.Command, allowlist)
	if err != nil {
		return nil, err
	}
	executable := ""
	if config.runner == nil || config.runStarter == nil {
		resolved, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("resolve gf executable: %w", err)
		}
		executable = resolved
	}
	runner := config.runner
	if runner == nil {
		runner = &osCommandRunner{executable: executable}
	}
	runStarter := config.runStarter
	if runStarter == nil {
		runStarter = func(ctx context.Context, binary string, args []string, dir string, callbacks runstate.ProcessCallbacks) (runProcessHandle, error) {
			return runstate.StartProcessInDir(ctx, dir, binary, args, callbacks)
		}
	}
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxOutputBytes := config.MaxOutputBytes
	if maxOutputBytes <= 0 {
		maxOutputBytes = defaultMaxOutputBytes
	}
	version := config.Version
	if version == "" {
		version = defaultServerVersion
	}
	server := &Server{
		workspace:      workspace,
		runner:         runner,
		runStarter:     runStarter,
		executable:     executable,
		timeout:        timeout,
		maxOutputBytes: maxOutputBytes,
		tools:          make(map[string]tool, len(definitions)),
		composites:     make(map[string]compositeTool),
		runTools:       make(map[string]runTool),
		runTasks:       make(map[string]*runTask),
		logger:         config.Logger,
	}
	if server.logger == nil {
		server.logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: diagnosticLogLevel(),
		}))
	}
	server.sdkServer = sdkmcp.NewServer(
		&sdkmcp.Implementation{
			Name:    "gf",
			Title:   "GoFrame CLI",
			Version: version,
		},
		&sdkmcp.ServerOptions{
			Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
				Level: slog.LevelWarn,
			})),
			Instructions: "Run allowlisted GoFrame CLI commands inside the configured project root.",
		},
	)
	for _, definition := range definitions {
		server.tools[definition.Name] = definition
		server.sdkServer.AddTool(definition.sdkTool(), server.handler(definition))
	}
	composites, err := buildCompositeTools(server.tools)
	if err != nil {
		return nil, err
	}
	for _, composite := range composites {
		server.composites[composite.Name] = composite
		server.sdkServer.AddTool(composite.sdkTool(), server.compositeHandler(composite))
	}
	for _, runToolDefinition := range server.buildRunTools() {
		server.runTools[runToolDefinition.Name] = runToolDefinition
		server.sdkServer.AddTool(runToolDefinition.sdkTool(), server.runToolHandler(runToolDefinition))
	}
	return server, nil
}

// ToolContract describes one exposed MCP tool for snapshot and schema contract checks.
type ToolContract struct {
	Name        string                  `json:"name"`        // Name is the exposed MCP tool name.
	Description string                  `json:"description"` // Description is the tool description.
	InputSchema map[string]any          `json:"inputSchema"` // InputSchema is the generated JSON schema.
	Annotations *sdkmcp.ToolAnnotations `json:"annotations"` // Annotations maps command risks to MCP hints.
}

// ToolContracts returns deterministic tool contracts sorted by tool name.
func (s *Server) ToolContracts() []ToolContract {
	all := make([]*sdkmcp.Tool, 0, len(s.tools)+len(s.composites)+len(s.runTools))
	for _, definition := range s.tools {
		all = append(all, definition.sdkTool())
	}
	for _, composite := range s.composites {
		all = append(all, composite.sdkTool())
	}
	for _, runToolDefinition := range s.runTools {
		all = append(all, runToolDefinition.sdkTool())
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].Name < all[j].Name
	})
	contracts := make([]ToolContract, 0, len(all))
	for _, sdkTool := range all {
		schema, ok := sdkTool.InputSchema.(map[string]any)
		if !ok {
			schema = nil
		}
		contracts = append(contracts, ToolContract{
			Name:        sdkTool.Name,
			Description: sdkTool.Description,
			InputSchema: schema,
			Annotations: sdkTool.Annotations,
		})
	}
	return contracts
}

// Run serves MCP requests until the context ends or the transport closes,
// then stops any gf run processes started by this server.
func (s *Server) Run(ctx context.Context, transport sdkmcp.Transport) error {
	runErr := s.sdkServer.Run(ctx, transport)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), runShutdownTimeout)
	defer cancel()
	s.Close(shutdownCtx)
	return runErr
}

// Close stops run processes started by this server without touching external sessions.
func (s *Server) Close(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.runMu.Lock()
	tasks := make([]*runTask, 0, len(s.runTasks))
	for _, task := range s.runTasks {
		if task.managed {
			tasks = append(tasks, task)
		}
	}
	s.runMu.Unlock()
	for _, task := range tasks {
		if _, err := s.stopRunTask(ctx, task); err != nil {
			s.logRunWarning("stop managed gf run task failed", "taskId", task.id, "error", err)
		}
	}
}

// handler creates an SDK tool handler bound to one command definition.
func (s *Server) handler(definition tool) sdkmcp.ToolHandler {
	return func(ctx context.Context, request *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
		if request == nil || request.Params == nil {
			return encodeToolResult(toolResponse{
				ExitCode: -1,
				Error:    "tool call parameters are missing",
			}, true), nil
		}
		s.callMu.Lock()
		defer s.callMu.Unlock()
		return s.callTool(ctx, definition, request.Params.Arguments), nil
	}
}

// toolResponse is the JSON payload returned to MCP clients for a tool call.
type toolResponse struct {
	ExitCode           int                   `json:"exitCode"`                     // ExitCode is the command exit code, or -1 when the command did not complete normally.
	Stdout             string                `json:"stdout"`                       // Stdout is the captured standard output.
	Stderr             string                `json:"stderr"`                       // Stderr is the captured standard error.
	TimedOut           bool                  `json:"timedOut"`                     // TimedOut reports whether the command exceeded its timeout.
	StdoutTruncated    bool                  `json:"stdoutTruncated,omitempty"`    // StdoutTruncated reports whether standard output was truncated.
	StderrTruncated    bool                  `json:"stderrTruncated,omitempty"`    // StderrTruncated reports whether standard error was truncated.
	Error              string                `json:"error,omitempty"`              // Error describes a validation, execution or timeout failure.
	Artifacts          []string              `json:"artifacts,omitempty"`          // Artifacts lists workspace files created or modified by generation tools.
	ArtifactsTruncated bool                  `json:"artifactsTruncated,omitempty"` // ArtifactsTruncated reports whether artifact tracking stopped early.
	Steps              []toolStep            `json:"steps,omitempty"`              // Steps describes each executed command in a machine-readable form.
	NextSteps          []string              `json:"nextSteps,omitempty"`          // NextSteps suggests follow-up actions for composite workflows.
	PlannedChanges     []pathguard.PlanEntry `json:"plannedChanges,omitempty"`     // PlannedChanges lists dry-run write operations.
	TaskID             string                `json:"taskId,omitempty"`             // TaskID identifies a gf run task for stateful run tools.
	Run                *runstate.Status      `json:"run,omitempty"`                // Run is the structured status of a gf run session.
	Logs               *runstate.LogPage     `json:"logs,omitempty"`               // Logs is an incremental page of gf run logs.
	Stopped            bool                  `json:"stopped,omitempty"`            // Stopped reports whether a stop request completed.
}

// toolStep describes one executed step of a generation command or composite workflow.
type toolStep struct {
	Name           string                `json:"name"`                     // Name is the command or step identifier.
	ExitCode       int                   `json:"exitCode"`                 // ExitCode is the command exit code, or -1 when it did not complete normally.
	Stdout         string                `json:"stdout,omitempty"`         // Stdout is the captured standard output.
	Stderr         string                `json:"stderr,omitempty"`         // Stderr is the captured standard error.
	TimedOut       bool                  `json:"timedOut"`                 // TimedOut reports whether the step exceeded its timeout.
	Error          string                `json:"error,omitempty"`          // Error describes why the step failed.
	Artifacts      []string              `json:"artifacts,omitempty"`      // Artifacts lists files created or modified by this step.
	PlannedChanges []pathguard.PlanEntry `json:"plannedChanges,omitempty"` // PlannedChanges lists dry-run write operations for this step.
}

// callTool validates arguments, runs the command in a subprocess and encodes the result.
func (s *Server) callTool(ctx context.Context, definition tool, rawArguments json.RawMessage) *sdkmcp.CallToolResult {
	response, isError := s.executeTool(ctx, definition, rawArguments, definition.recordsSteps())
	return encodeToolResult(response, isError)
}

// executeTool validates arguments, runs the command and optionally tracks produced artifacts.
func (s *Server) executeTool(ctx context.Context, definition tool, rawArguments json.RawMessage, capture bool) (response toolResponse, isError bool) {
	started := time.Now()
	defer func() {
		s.logInvocation(definition.Name, started, response, isError)
	}()
	parsed, err := buildCommandArguments(definition, rawArguments)
	if err != nil {
		return toolResponse{
			ExitCode: -1,
			Error:    err.Error(),
		}, true
	}
	workingDirectory, err := s.workspace.resolve(parsed.WorkingDirectory)
	if err != nil {
		return toolResponse{
			ExitCode: -1,
			Error:    err.Error(),
		}, true
	}
	var (
		artifacts          []string
		artifactsTruncated bool
	)
	if capture {
		response, isError, artifacts, artifactsTruncated = captureArtifacts(s.workspace.root, func() (toolResponse, bool) {
			return s.executeParsed(ctx, parsed, workingDirectory)
		})
		response.Artifacts = normalizeArtifactPaths(artifacts)
		response.ArtifactsTruncated = artifactsTruncated
	} else {
		response, isError = s.executeParsed(ctx, parsed, workingDirectory)
	}
	if definition.recordsSteps() {
		response.Steps = []toolStep{newToolStep(definition.Name, response)}
	}
	return response, isError
}

// diagnosticLogLevel parses GF_MCP_LOG_LEVEL into a slog level, defaulting to warn.
func diagnosticLogLevel() slog.Level {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvLogLevel))) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "error":
		return slog.LevelError
	default:
		return slog.LevelWarn
	}
}

// logInvocation records one completed tool call with structured diagnostic fields.
func (s *Server) logInvocation(toolName string, started time.Time, response toolResponse, isError bool) {
	if s.logger == nil {
		return
	}
	s.logger.Info("mcp tool call",
		"tool", toolName,
		"durationMs", time.Since(started).Milliseconds(),
		"exitCode", response.ExitCode,
		"isError", isError,
		"timedOut", response.TimedOut,
		"error", response.Error,
	)
}

// executeParsed runs one already validated command invocation.
func (s *Server) executeParsed(ctx context.Context, parsed parsedArguments, workingDirectory string) (toolResponse, bool) {
	environment := []string{
		pathguard.EnvAllowedRoot + "=" + s.workspace.root,
	}
	planFile := ""
	dryRunValue := "0"
	if parsed.DryRun {
		file, err := os.CreateTemp("", "gf-mcp-plan-*.jsonl")
		if err != nil {
			return toolResponse{ExitCode: -1, Error: fmt.Sprintf("create dry-run plan file: %v", err)}, true
		}
		planFile = file.Name()
		if err = file.Close(); err != nil {
			if removeErr := os.Remove(planFile); removeErr != nil {
				slog.Warn("remove dry-run plan file failed", "path", planFile, "error", removeErr)
			}
			return toolResponse{ExitCode: -1, Error: fmt.Sprintf("close dry-run plan file: %v", err)}, true
		}
		defer func() {
			if removeErr := os.Remove(planFile); removeErr != nil && !os.IsNotExist(removeErr) {
				slog.Warn("remove dry-run plan file failed", "path", planFile, "error", removeErr)
			}
		}()
		dryRunValue = "1"
		environment = append(environment, pathguard.EnvPlanFile+"="+planFile)
	}
	environment = append(environment, pathguard.EnvDryRun+"="+dryRunValue)
	overwriteValue := "0"
	if parsed.Overwrite {
		overwriteValue = "1"
	}
	environment = append(environment, pathguard.EnvAllowOverwrite+"="+overwriteValue)
	callContext, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	result, err := s.runner.Run(callContext, runnerInput{
		Args:           parsed.Args,
		Dir:            workingDirectory,
		Env:            environment,
		MaxOutputBytes: s.maxOutputBytes,
	})
	response := toolResponse{
		ExitCode:        result.ExitCode,
		Stdout:          result.Stdout,
		Stderr:          result.Stderr,
		TimedOut:        result.TimedOut,
		StdoutTruncated: result.StdoutTruncated,
		StderrTruncated: result.StderrTruncated,
	}
	if planFile != "" {
		plannedChanges, planErr := pathguard.ReadPlanFile(planFile)
		if planErr != nil {
			response.Error = planErr.Error()
			return response, true
		}
		response.PlannedChanges = plannedChanges
	}
	if err != nil {
		response.Error = err.Error()
		return response, true
	}
	if result.TimedOut {
		response.Error = fmt.Sprintf("command timed out after %s", s.timeout)
		return response, true
	}
	return response, result.ExitCode != 0
}

// newToolStep converts a single command response into a machine-readable step.
func newToolStep(name string, response toolResponse) toolStep {
	return toolStep{
		Name:           name,
		ExitCode:       response.ExitCode,
		Stdout:         response.Stdout,
		Stderr:         response.Stderr,
		TimedOut:       response.TimedOut,
		Error:          response.Error,
		Artifacts:      append([]string{}, response.Artifacts...),
		PlannedChanges: append([]pathguard.PlanEntry{}, response.PlannedChanges...),
	}
}

// encodeToolResult serializes the response as JSON text content for an MCP tool result.
func encodeToolResult(response toolResponse, isError bool) *sdkmcp.CallToolResult {
	encoded, err := json.Marshal(response)
	if err != nil {
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{
				&sdkmcp.TextContent{Text: fmt.Sprintf(`{"exitCode":-1,"stdout":"","stderr":"","timedOut":false,"error":%q}`, err.Error())},
			},
			IsError: true,
		}
	}
	return &sdkmcp.CallToolResult{
		Content: []sdkmcp.Content{
			&sdkmcp.TextContent{Text: string(encoded)},
		},
		IsError: isError,
	}
}
