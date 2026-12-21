// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/gconv"
)

func TestBuildTools_AllowlistAndSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := newTestCommandTree(t)
		tools, err := buildTools(root, []allowEntry{
			{Command: []string{"gen", "dao"}, Required: []string{"path"}},
			{Command: []string{"version"}},
		})
		t.AssertNil(err)
		t.Assert(len(tools), 2)
		t.Assert(tools[0].Name, "gf_gen_dao")
		t.Assert(tools[1].Name, "gf_version")

		dao := tools[0]
		t.Assert(dao.Description, "generate dao\n\ngenerate data access files")
		t.Assert(dao.Command, []string{"gen", "dao"})

		schema := dao.inputSchema()
		t.Assert(schema["type"], "object")
		t.Assert(schema["additionalProperties"], false)
		t.Assert(schema["required"], []string{"path"})
		properties, ok := schema["properties"].(map[string]any)
		t.Assert(ok, true)

		pathProperty := properties["path"].(map[string]any)
		t.Assert(pathProperty["type"], "string")
		t.Assert(pathProperty["default"], "internal")
		countProperty := properties["count"].(map[string]any)
		t.Assert(countProperty["type"], "integer")
		t.Assert(gconv.Int(countProperty["default"]), 2)
		ratioProperty := properties["ratio"].(map[string]any)
		t.Assert(ratioProperty["type"], "number")
		t.Assert(gconv.Float64(ratioProperty["default"]), 1.5)
		activeProperty := properties["active"].(map[string]any)
		t.Assert(activeProperty["type"], "boolean")
		itemsProperty := properties["items"].(map[string]any)
		t.Assert(itemsProperty["type"], "string")
		cwdProperty := properties[workingDirectoryArgument].(map[string]any)
		t.Assert(cwdProperty["type"], "string")

		requiredCount := 0
		for _, argument := range dao.Arguments {
			if argument.Required {
				requiredCount++
				t.Assert(argument.Name, "path")
			}
		}
		t.Assert(requiredCount, 1)
	})
}

func TestBuildTools_Errors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := newTestCommandTree(t)

		_, err := buildTools(root, []allowEntry{{Command: []string{"missing"}}})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "not found"), true)

		_, err = buildTools(root, []allowEntry{{
			Command:  []string{"gen", "dao"},
			Required: []string{"missing"},
		}})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "required argument"), true)
	})
}

func TestToolName(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(toolName([]string{"gen", "dao"}), "gf_gen_dao")
		t.Assert(toolName([]string{"gen", "my-cmd.name"}), "gf_gen_my-cmd_name")
		longName := toolName([]string{strings.Repeat("a", maxToolNameLength+10)})
		t.Assert(len(longName), maxToolNameLength)
	})
}

func TestParseArgumentDefault_Invalid(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, _, err := parseArgumentDefault(gcmd.Argument{
			Type:    gcmd.ArgumentTypeBool,
			Default: "not-bool",
		})
		t.AssertNE(err, nil)

		_, _, err = parseArgumentDefault(gcmd.Argument{
			Type:    gcmd.ArgumentTypeInt,
			Default: "not-int",
		})
		t.AssertNE(err, nil)

		_, _, err = parseArgumentDefault(gcmd.Argument{
			Type:    gcmd.ArgumentTypeFloat,
			Default: "not-float",
		})
		t.AssertNE(err, nil)
	})
}

func TestJSONSchemaType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(jsonSchemaType(gcmd.ArgumentTypeBool), "boolean")
		t.Assert(jsonSchemaType(gcmd.ArgumentTypeInt), "integer")
		t.Assert(jsonSchemaType(gcmd.ArgumentTypeFloat), "number")
		t.Assert(jsonSchemaType(gcmd.ArgumentTypeString), "string")
		t.Assert(jsonSchemaType(""), "string")
	})
}
