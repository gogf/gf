// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gfcmd_test

import (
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
