// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/test/gtest"
)

// testDaoTool builds the synthetic gen dao tool with an optional required argument list.
func testDaoTool(t *gtest.T, required ...string) tool {
	root := newTestCommandTree(t)
	tools, err := buildTools(root, []allowEntry{{
		Command:  []string{"gen", "dao"},
		Required: required,
		Risks:    []commandRisk{riskModifiesProject},
	}})
	t.AssertNil(err)
	t.Assert(len(tools), 1)
	return tools[0]
}

func TestBuildCommandArguments_AllTypes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dao := testDaoTool(t)
		parsed, err := buildCommandArguments(dao, json.RawMessage(
			`{"path":"custom","count":3,"ratio":1.25,"active":true,"items":"a,b","target":"serve","cwd":"sub"}`,
		))
		t.AssertNil(err)
		t.Assert(parsed.WorkingDirectory, "sub")
		t.Assert(parsed.Args, []string{
			"gen", "dao",
			"-path=custom",
			"-count=3",
			"-ratio=1.25",
			"-active",
			"-items=a,b",
			"serve",
		})
	})
}

func TestBuildCommandArguments_DefaultsAndFalseOrphan(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dao := testDaoTool(t)
		parsed, err := buildCommandArguments(dao, json.RawMessage(`{"active":false,"path":null}`))
		t.AssertNil(err)
		t.Assert(parsed.WorkingDirectory, "")
		t.Assert(parsed.Args, []string{"gen", "dao"})

		parsed, err = buildCommandArguments(dao, nil)
		t.AssertNil(err)
		t.Assert(parsed.Args, []string{"gen", "dao"})

		enabledByDefault := tool{
			Command: []string{"gen", "dao"},
			Arguments: []toolArgument{
				{
					Name:       "enabled",
					Type:       gcmd.ArgumentTypeBool,
					Default:    true,
					HasDefault: true,
					Orphan:     true,
				},
			},
		}
		parsed, err = buildCommandArguments(enabledByDefault, json.RawMessage(`{"enabled":false}`))
		t.AssertNil(err)
		t.Assert(parsed.Args, []string{"gen", "dao", "-enabled=false"})
		parsed, err = buildCommandArguments(enabledByDefault, json.RawMessage(`{"enabled":true}`))
		t.AssertNil(err)
		t.Assert(parsed.Args, []string{"gen", "dao", "-enabled"})
	})
}

func TestBuildCommandArguments_ValidationErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dao := testDaoTool(t, "path")
		_, err := buildCommandArguments(dao, json.RawMessage(`{}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), `missing required argument "path"`), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":null}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), `missing required argument "path"`), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"unknown":"value"}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), `unknown argument "unknown"`), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`[]`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "JSON object"), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":1}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "a string"), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":"out","count":"3"}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "an integer"), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":"out","count":1.5}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "an integer"), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":"out","ratio":"1.5"}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "a number"), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":"out","active":"true"}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "a boolean"), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":"out","cwd":1}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), `argument "cwd" must be a string`), true)

		_, err = buildCommandArguments(dao, json.RawMessage(`{"path":"out","cwd":null}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), `argument "cwd" must be a string`), true)
	})
}

func TestBuildCommandArguments_FixedArgs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := newTestCommandTree(t)
		tools, err := buildTools(root, []allowEntry{{
			Command:   []string{"gen", "dao"},
			Risks:     []commandRisk{riskModifiesProject},
			FixedArgs: map[string]any{"active": true},
		}})
		t.AssertNil(err)
		parsed, err := buildCommandArguments(tools[0], json.RawMessage(`{"path":"out"}`))
		t.AssertNil(err)
		t.Assert(parsed.Args, []string{"gen", "dao", "-path=out", "-active"})

		invalid := tools[0]
		invalid.FixedArgs = map[string]any{"missing": true}
		_, err = buildCommandArguments(invalid, json.RawMessage(`{"path":"out"}`))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "is not declared"), true)

		invalid.FixedArgs = map[string]any{"path": 1}
		_, err = buildCommandArguments(invalid, json.RawMessage(`{}`))
		t.AssertNE(err, nil)
	})
}

// TestBuildCommandArguments_AllSourcesOrder verifies that command parts, flags,
// positional arguments and fixed flags are concatenated in a stable order.
func TestBuildCommandArguments_AllSourcesOrder(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		definition := tool{
			Command: []string{"gen", "dao"},
			Arguments: []toolArgument{
				{Name: "path", Type: gcmd.ArgumentTypeString},
				{Name: "target", Type: gcmd.ArgumentTypeString, IsArg: true},
				{Name: "active", Type: gcmd.ArgumentTypeBool, Orphan: true},
				{Name: "mode", Type: gcmd.ArgumentTypeString},
			},
			FixedArgs: map[string]any{"mode": "safe"},
		}
		parsed, err := buildCommandArguments(definition, json.RawMessage(
			`{"path":"out","target":"serve","active":true}`,
		))
		t.AssertNil(err)
		t.Assert(parsed.Args, []string{
			"gen", "dao",
			"-path=out",
			"-active",
			"serve",
			"-mode=safe",
		})
	})
}
