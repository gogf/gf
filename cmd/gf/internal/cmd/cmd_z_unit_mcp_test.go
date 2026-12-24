// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_Mcp_Index_InvalidArguments(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, err := Mcp.Index(context.Background(), cMcpInput{Timeout: "invalid"})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "invalid timeout"), true)

		_, err = Mcp.Index(context.Background(), cMcpInput{Timeout: "0s"})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "must be positive"), true)

		_, err = Mcp.Index(context.Background(), cMcpInput{Timeout: "1s"})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "root command"), true)
	})
}

func Test_Mcp_HelpContainsExamples(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		command, err := gcmd.NewFromObject(Mcp)
		t.AssertNil(err)

		help := bytes.NewBuffer(nil)
		command.PrintTo(help)
		output := help.String()

		t.Assert(strings.Contains(output, "EXAMPLE"), true)
		t.Assert(strings.Contains(output, "gf mcp --root /path/to/your/project"), true)
		t.Assert(strings.Contains(output, "mcpServers"), true)
		t.Assert(strings.Contains(output, `"command": "gf"`), true)
	})
}
