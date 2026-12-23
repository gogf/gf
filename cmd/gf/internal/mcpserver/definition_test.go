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
			{Command: []string{"gen", "dao"}, Required: []string{"path"}, Risks: []commandRisk{riskModifiesProject}},
			{Command: []string{"version"}, Risks: []commandRisk{riskReadOnly}},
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

		_, err := buildTools(root, []allowEntry{{Command: []string{"missing"}, Risks: []commandRisk{riskReadOnly}}})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "not found"), true)

		_, err = buildTools(root, []allowEntry{{
			Command:  []string{"gen", "dao"},
			Required: []string{"missing"},
			Risks:    []commandRisk{riskModifiesProject},
		}})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "required argument"), true)

		_, err = buildTools(root, []allowEntry{
			{Command: []string{"version"}},
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "must declare at least one risk"), true)

		_, err = buildTools(root, []allowEntry{
			{Command: []string{"version"}, Risks: []commandRisk{riskReadOnly, riskDependsExternal}},
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "cannot combine read-only"), true)

		_, err = buildTools(root, []allowEntry{
			{Command: []string{"version"}, Risks: []commandRisk{"unknown"}},
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "unknown risk"), true)

		_, err = buildTools(root, []allowEntry{
			{Command: []string{"version"}, Risks: []commandRisk{riskReadOnly, riskReadOnly}},
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "repeats risk"), true)

		_, err = buildTools(root, []allowEntry{
			{Command: []string{"version"}, Risks: []commandRisk{riskReadOnly}, FixedArgs: map[string]any{"missing": true}},
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "fixed argument"), true)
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

func TestToolDescriptionWithBoundaryNotice(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(toolDescriptionWithBoundaryNotice(""), workspaceBoundaryNotice)
		withNotice := toolDescriptionWithBoundaryNotice("generate code")
		t.Assert(withNotice, "generate code\n\n"+workspaceBoundaryNotice)
		t.Assert(toolDescriptionWithBoundaryNotice(withNotice), withNotice)
	})
}

func TestToolAnnotations(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		readOnly := tool{Risks: []commandRisk{riskReadOnly}}.annotations()
		t.Assert(readOnly.ReadOnlyHint, true)
		t.Assert(readOnly.OpenWorldHint != nil && !*readOnly.OpenWorldHint, true)
		t.Assert(readOnly.DestructiveHint != nil && !*readOnly.DestructiveHint, true)

		modifying := tool{Risks: []commandRisk{riskModifiesProject}}.annotations()
		t.Assert(modifying.ReadOnlyHint, false)
		t.Assert(modifying.OpenWorldHint != nil && !*modifying.OpenWorldHint, true)
		t.Assert(modifying.DestructiveHint != nil && *modifying.DestructiveHint, true)

		external := tool{Risks: []commandRisk{riskModifiesProject, riskDependsExternal}}.annotations()
		t.Assert(external.OpenWorldHint != nil && *external.OpenWorldHint, true)
		t.Assert(external.DestructiveHint != nil && *external.DestructiveHint, true)
	})
}
