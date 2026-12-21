// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"context"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"

	"github.com/gogf/gf/cmd/gf/v2/internal/mcpserver"
)

// Mcp is the `gf mcp` command object.
var Mcp = cMcp{}

// cMcp defines the command metadata for starting the stdio MCP server.
type cMcp struct {
	g.Meta `name:"mcp" brief:"start an MCP server over stdio"`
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
