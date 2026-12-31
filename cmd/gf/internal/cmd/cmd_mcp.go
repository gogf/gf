// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements the gf mcp command that starts the stdio MCP server.

package cmd

import (
	"context"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/util/gtag"

	"github.com/gogf/gf/cmd/gf/v2/internal/mcpserver"
)

// Mcp is the `gf mcp` command object.
var Mcp = cMcp{}

// cMcp defines the command metadata for starting the stdio MCP server.
type cMcp struct {
	g.Meta `name:"mcp" usage:"{cMcpUsage}" brief:"{cMcpBrief}" eg:"{cMcpEg}" dc:"{cMcpDc}"`
}

const (
	cMcpUsage = `gf mcp [OPTION]`
	cMcpBrief = `start an MCP server over stdio`
	cMcpEg    = `
gf mcp
gf mcp --root /path/to/your/project
gf mcp --root /path/to/your/project --timeout 5m
`
	cMcpDc = `
The "mcp" command starts a local Model Context Protocol (MCP) server over stdio for AI coding assistants.
MCP clients normally launch it from their configuration, for example:
{
"mcpServers": {
"goframe": {
"type": "stdio",
"command": "gf",
"args": ["mcp", "--root", "/path/to/your/project", "--timeout", "2m"]
}
}
}
Tool file access is restricted to the configured root by GoFrame path validation,
which is not an operating-system level sandbox. Hot-reload tools use gf_run_start
to launch a managed "gf run --control" session and reject duplicate sessions; use "gf run --control"
directly when you want to operate the session in your terminal.
Keep stdout reserved for MCP protocol messages; diagnostics are written to stderr.
`
)

func init() {
	gtag.Sets(g.MapStrStr{
		`cMcpUsage`: cMcpUsage,
		`cMcpBrief`: cMcpBrief,
		`cMcpEg`:    cMcpEg,
		`cMcpDc`:    cMcpDc,
	})
}

// cMcpInput defines command line options for the MCP server.
type cMcpInput struct {
	g.Meta  `name:"mcp"`
	Root    string `name:"root"    short:"r" brief:"directory boundary for tool working directories"`
	Timeout string `name:"timeout" short:"t" brief:"maximum duration for one tool call" d:"2m"`
}

// cMcpOutput is the output of the MCP command.
type cMcpOutput struct{}

// Index starts an MCP server over stdio until the context ends or stdin closes.
func (c cMcp) Index(ctx context.Context, in cMcpInput) (out *cMcpOutput, err error) {
	timeout, err := time.ParseDuration(in.Timeout)
	if err != nil {
		return nil, gerror.Newf(`invalid timeout %q: %v`, in.Timeout, err)
	}
	if timeout <= 0 {
		return nil, gerror.Newf(`timeout must be positive, got %q`, in.Timeout)
	}
	currentCommand := gcmd.CommandFromCtx(ctx)
	if currentCommand == nil {
		return nil, gerror.New(`retrieve root command from context failed`)
	}
	server, err := mcpserver.NewServer(mcpserver.Config{
		Command: currentCommand.Root(),
		Root:    in.Root,
		Version: gf.VERSION,
		Timeout: timeout,
	})
	if err != nil {
		return nil, err
	}
	if err = server.Run(ctx, &sdkmcp.StdioTransport{}); err != nil {
		return nil, err
	}
	return &cMcpOutput{}, nil
}
