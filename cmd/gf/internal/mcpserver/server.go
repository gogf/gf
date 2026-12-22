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
	"sync"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2/os/gcmd"
)

const (
	// defaultTimeout is the default maximum execution time for one tool call.
	defaultTimeout = 2 * time.Minute
	// defaultMaxOutputBytes is the default retained size for each captured output stream.
	defaultMaxOutputBytes = 64 * 1024
	// defaultServerVersion is used when no version is provided by the caller.
	defaultServerVersion = "dev"
)

// Config configures the MCP server and its command execution boundary.
type Config struct {
	Command        *gcmd.Command // Command is the root gf command tree used to build tools.
	Root           string        // Root is the directory boundary for tool working directories.
	Version        string        // Version is reported to MCP clients as the server version.
	Timeout        time.Duration // Timeout limits each tool call; non-positive values use the default.
	MaxOutputBytes int           // MaxOutputBytes limits each captured output stream; non-positive values use the default.
	runner         commandRunner // runner overrides subprocess execution in tests.
	allowlist      []allowEntry  // allowlist overrides the default exposed commands in tests.
}

// Server serves MCP tool requests using allowlisted gf commands.
type Server struct {
	sdkServer      *sdkmcp.Server  // sdkServer handles protocol framing and version negotiation.
	workspace      *workspace      // workspace validates tool working directories.
	runner         commandRunner   // runner executes gf commands.
	timeout        time.Duration   // timeout limits each tool call.
	maxOutputBytes int             // maxOutputBytes limits each captured output stream.
	tools          map[string]tool // tools indexes definitions by MCP tool name.
	callMu         sync.Mutex      // callMu serializes command execution across concurrent requests.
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
	runner := config.runner
	if runner == nil {
		executable, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("resolve gf executable: %w", err)
		}
		runner = &osCommandRunner{executable: executable}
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
		timeout:        timeout,
		maxOutputBytes: maxOutputBytes,
		tools:          make(map[string]tool, len(definitions)),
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
	names := make([]string, 0, len(s.tools))
	for name := range s.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	contracts := make([]ToolContract, 0, len(names))
	for _, name := range names {
		sdkTool := s.tools[name].sdkTool()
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

// Run serves MCP requests until the context ends or the transport closes.
func (s *Server) Run(ctx context.Context, transport sdkmcp.Transport) error {
	return s.sdkServer.Run(ctx, transport)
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
	ExitCode        int    `json:"exitCode"`                  // ExitCode is the command exit code, or -1 when the command did not complete normally.
	Stdout          string `json:"stdout"`                    // Stdout is the captured standard output.
	Stderr          string `json:"stderr"`                    // Stderr is the captured standard error.
	TimedOut        bool   `json:"timedOut"`                  // TimedOut reports whether the command exceeded its timeout.
	StdoutTruncated bool   `json:"stdoutTruncated,omitempty"` // StdoutTruncated reports whether standard output was truncated.
	StderrTruncated bool   `json:"stderrTruncated,omitempty"` // StderrTruncated reports whether standard error was truncated.
	Error           string `json:"error,omitempty"`           // Error describes a validation, execution or timeout failure.
}

// callTool validates arguments, runs the command in a subprocess and encodes the result.
func (s *Server) callTool(ctx context.Context, definition tool, rawArguments json.RawMessage) *sdkmcp.CallToolResult {
	parsed, err := buildCommandArguments(definition, rawArguments)
	if err != nil {
		return encodeToolResult(toolResponse{
			ExitCode: -1,
			Error:    err.Error(),
		}, true)
	}
	workingDirectory, err := s.workspace.resolve(parsed.WorkingDirectory)
	if err != nil {
		return encodeToolResult(toolResponse{
			ExitCode: -1,
			Error:    err.Error(),
		}, true)
	}
	callContext, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	result, err := s.runner.Run(callContext, runnerInput{
		Args:           parsed.Args,
		Dir:            workingDirectory,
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
	if err != nil {
		response.Error = err.Error()
		return encodeToolResult(response, true)
	}
	if result.TimedOut {
		response.Error = fmt.Sprintf("command timed out after %s", s.timeout)
		return encodeToolResult(response, true)
	}
	isError := result.ExitCode != 0
	return encodeToolResult(response, isError)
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
