// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gfcmd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/test/gtest"

	"github.com/gogf/gf/cmd/gf/v2/gfcmd"
	"github.com/gogf/gf/cmd/gf/v2/internal/mcpserver"
)

func TestGetCommand_MCPAllowlistMatchesCommandTree(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		command, err := gfcmd.GetCommand(gctx.New())
		t.AssertNil(err)

		_, err = mcpserver.NewServer(mcpserver.Config{
			Command: command.Command,
			Root:    t.TempDir(),
			Version: "test",
		})
		t.AssertNil(err)

		foundMCP := false
		for _, child := range command.Commands() {
			if child.Name == "mcp" {
				foundMCP = true
				break
			}
		}
		t.Assert(foundMCP, true)
	})
}

func TestGetCommand_MCPToolContractsGolden(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		command, err := gfcmd.GetCommand(gctx.New())
		t.AssertNil(err)
		server, err := mcpserver.NewServer(mcpserver.Config{
			Command: command.Command,
			Root:    t.TempDir(),
			Version: "test",
		})
		t.AssertNil(err)

		encoded, err := json.MarshalIndent(server.ToolContracts(), "", "  ")
		t.AssertNil(err)
		encoded = append(encoded, '\n')

		goldenPath := filepath.Join("testdata", "mcp_tools.golden.json")
		if os.Getenv("UPDATE_MCP_TOOL_GOLDEN") == "1" {
			t.AssertNil(os.MkdirAll(filepath.Dir(goldenPath), 0o755))
			t.AssertNil(os.WriteFile(goldenPath, encoded, 0o644))
			return
		}
		expected, err := os.ReadFile(goldenPath)
		t.AssertNil(err)
		t.Assert(string(encoded), string(expected))
	})
}
