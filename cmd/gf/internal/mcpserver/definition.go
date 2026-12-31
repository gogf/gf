// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file builds MCP tool definitions, input schemas and tool contract views.

package mcpserver

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gogf/gf/v2/os/gcmd"
)

const (
	// workingDirectoryArgument is the reserved tool argument controlling the command working directory.
	workingDirectoryArgument = "cwd"
	// dryRunArgument is the reserved tool argument requesting a write plan without changes.
	dryRunArgument = "dryRun"
	// overwriteArgument is the reserved tool argument permitting replacement of existing files.
	overwriteArgument = "overwrite"
	// toolNamePrefix is the prefix shared by all generated tool names.
	toolNamePrefix = "gf"
	// maxToolNameLength is the maximum tool name length accepted by the MCP specification.
	maxToolNameLength = 128
)

// commandRisk classifies the side effects of an exposed CLI command.
type commandRisk string

const (
	// riskReadOnly marks commands that do not modify files or external state.
	riskReadOnly commandRisk = "read_only"
	// riskModifiesProject marks commands that may create or overwrite project files.
	riskModifiesProject commandRisk = "modifies_project"
	// riskDependsExternal marks commands that depend on external tools, databases or network services.
	riskDependsExternal commandRisk = "depends_external"
)

// allowEntry describes a command that is allowed to be exposed as an MCP tool.
type allowEntry struct {
	Command      []string       // Command  holds the command path below the gf root command.
	Required     []string       // Required  holds tool arguments that must be provided by the caller.
	Risks        []commandRisk  // Risks lists the side-effect classes of the command.
	FixedArgs    map[string]any // FixedArgs holds hidden argument values appended to every invocation.
	MutationPlan bool           // MutationPlan reports whether dry-run and overwrite controls are supported.
}

// defaultAllowlist is the denylist-by-default set of commands exposed to MCP clients.
// Interactive, long-running and self-management commands stay out of this list.
// Every entry declares its side effects so exposure policies and clients can distinguish
// read-only queries from commands that write project files or depend on external services.
var defaultAllowlist = []allowEntry{
	{Command: []string{"version"}, Risks: []commandRisk{riskReadOnly}},
	{Command: []string{"env"}, Risks: []commandRisk{riskReadOnly}},
	{Command: []string{"build"}, Risks: []commandRisk{riskModifiesProject}},
	{Command: []string{"fix"}, Risks: []commandRisk{riskModifiesProject}},
	{Command: []string{"agents"}, Risks: []commandRisk{riskModifiesProject}},
	{Command: []string{"pack"}, Required: []string{"SRC", "DST"}, Risks: []commandRisk{riskModifiesProject}, FixedArgs: map[string]any{"no-input": true}},
	{Command: []string{"init"}, Required: []string{"NAME"}, Risks: []commandRisk{riskModifiesProject, riskDependsExternal}, FixedArgs: map[string]any{"no-input": true}},
	{Command: []string{"tpl", "parse"}, Required: []string{"path", "values"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
	{Command: []string{"gen", "dao"}, Risks: []commandRisk{riskModifiesProject, riskDependsExternal}, MutationPlan: true},
	{Command: []string{"gen", "enums"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
	{Command: []string{"gen", "ctrl"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
	{Command: []string{"gen", "service"}, Risks: []commandRisk{riskModifiesProject}, MutationPlan: true},
	{Command: []string{"gen", "pb"}, Risks: []commandRisk{riskModifiesProject, riskDependsExternal}},
	{Command: []string{"gen", "pbentity"}, Risks: []commandRisk{riskModifiesProject, riskDependsExternal}, MutationPlan: true},
}

// toolArgument describes one command argument exposed in a tool schema.
type toolArgument struct {
	Name             string            // Name is the command option or positional argument name.
	Description      string            // Description is shown to MCP clients as the argument description.
	Type             gcmd.ArgumentType // Type is the basic value type for JSON Schema generation.
	Default          any               // Default is the typed default value, nil when no default is declared.
	HasDefault       bool              // HasDefault reports whether Default is declared.
	Required         bool              // Required reports whether the caller must provide this argument.
	IsArg            bool              // IsArg marks a positional command line argument instead of an option.
	Orphan           bool              // Orphan marks an option that takes no value when enabled.
	AllowLeadingDash bool              // AllowLeadingDash permits flag-like values for arguments that forward command flags.
}

// tool is the SDK-independent definition of one MCP tool.
type tool struct {
	Name         string         // Name is the exposed MCP tool name.
	Description  string         // Description is shown to MCP clients.
	Command      []string       // Command is the gf subcommand path executed by the tool.
	Arguments    []toolArgument // Arguments lists supported arguments in command declaration order.
	Risks        []commandRisk  // Risks lists the side-effect classes of the command.
	FixedArgs    map[string]any // FixedArgs holds hidden argument values appended to every invocation.
	MutationPlan bool           // MutationPlan reports whether dry-run and overwrite controls are supported.
}

// buildTools builds tool definitions for allowlisted commands found in the command tree.
func buildTools(root *gcmd.Command, allowlist []allowEntry) ([]tool, error) {
	commands := indexCommands(root, nil, make(map[string]*gcmd.Command))
	tools := make([]tool, 0, len(allowlist))
	seenNames := make(map[string]struct{}, len(allowlist))
	for _, entry := range allowlist {
		commandPath := strings.Join(entry.Command, " ")
		command, ok := commands[commandPath]
		if !ok {
			return nil, fmt.Errorf(`allowlisted command "%s" not found in command tree`, commandPath)
		}
		definition, err := buildTool(command, entry)
		if err != nil {
			return nil, err
		}
		if _, exists := seenNames[definition.Name]; exists {
			return nil, fmt.Errorf(`duplicate tool name "%s"`, definition.Name)
		}
		seenNames[definition.Name] = struct{}{}
		tools = append(tools, definition)
	}
	sort.Slice(tools, func(i, j int) bool {
		return tools[i].Name < tools[j].Name
	})
	return tools, nil
}

// indexCommands recursively maps command paths to their commands.
func indexCommands(command *gcmd.Command, path []string, index map[string]*gcmd.Command) map[string]*gcmd.Command {
	for _, child := range command.Commands() {
		childPath := append(append([]string{}, path...), child.Name)
		index[strings.Join(childPath, " ")] = child
		indexCommands(child, childPath, index)
	}
	return index
}

// buildTool converts one command into a tool definition.
func buildTool(command *gcmd.Command, entry allowEntry) (tool, error) {
	if err := validateRisks(entry); err != nil {
		return tool{}, err
	}
	if len(entry.FixedArgs) > 0 && len(entry.Required) > 0 {
		for name := range entry.FixedArgs {
			for _, required := range entry.Required {
				if name == required {
					return tool{}, fmt.Errorf(`command "%s" fixed argument "%s" cannot also be required`, strings.Join(entry.Command, " "), name)
				}
			}
		}
	}
	definition := tool{
		Name:         toolName(entry.Command),
		Description:  commandDescription(command),
		Command:      append([]string{}, entry.Command...),
		Risks:        append([]commandRisk{}, entry.Risks...),
		FixedArgs:    make(map[string]any, len(entry.FixedArgs)),
		MutationPlan: entry.MutationPlan,
	}
	for name, value := range entry.FixedArgs {
		definition.FixedArgs[name] = value
	}
	required := make(map[string]struct{}, len(entry.Required))
	for _, name := range entry.Required {
		required[name] = struct{}{}
	}
	argumentNames := make(map[string]struct{}, len(command.Arguments))
	for _, argument := range command.Arguments {
		if argument.Name == helpOptionName {
			continue
		}
		if argument.Name == workingDirectoryArgument {
			return tool{}, fmt.Errorf(`command "%s" argument "%s" conflicts with the reserved tool argument`, strings.Join(entry.Command, " "), workingDirectoryArgument)
		}
		argumentType := argument.Type
		if argumentType == "" {
			argumentType = gcmd.ArgumentTypeString
		}
		defaultValue, hasDefault, err := parseArgumentDefault(argument)
		if err != nil {
			return tool{}, fmt.Errorf(`command "%s" argument "%s": %w`, strings.Join(entry.Command, " "), argument.Name, err)
		}
		_, isRequired := required[argument.Name]
		definition.Arguments = append(definition.Arguments, toolArgument{
			Name:             argument.Name,
			Description:      argument.Brief,
			Type:             argumentType,
			Default:          defaultValue,
			HasDefault:       hasDefault,
			Required:         isRequired,
			IsArg:            argument.IsArg,
			Orphan:           argument.Orphan,
			AllowLeadingDash: argumentAllowsLeadingDash(argument.Name),
		})
		argumentNames[argument.Name] = struct{}{}
	}
	for _, name := range entry.Required {
		if _, ok := argumentNames[name]; !ok {
			return tool{}, fmt.Errorf(`command "%s" required argument "%s" not found`, strings.Join(entry.Command, " "), name)
		}
	}
	for name := range entry.FixedArgs {
		if _, ok := argumentNames[name]; !ok {
			return tool{}, fmt.Errorf(`command "%s" fixed argument "%s" not found`, strings.Join(entry.Command, " "), name)
		}
	}
	return definition, nil
}

// helpOptionName mirrors the built-in gcmd help option that is not part of tool input.
const helpOptionName = "help"

// flagLikeArgumentNames lists command arguments whose values intentionally forward flags.
var flagLikeArgumentNames = map[string]struct{}{
	"extra": {},
	"args":  {},
}

// argumentAllowsLeadingDash reports whether an argument may receive a flag-like value.
func argumentAllowsLeadingDash(name string) bool {
	_, ok := flagLikeArgumentNames[name]
	return ok
}

// commandDescription combines the command brief and detailed description.
func commandDescription(command *gcmd.Command) string {
	description := strings.TrimSpace(command.Brief)
	detail := strings.TrimSpace(command.Description)
	if detail == "" || detail == description {
		return description
	}
	if description == "" {
		return detail
	}
	return description + "\n\n" + detail
}

// toolName creates a stable MCP tool name from the command path.
func toolName(commandPath []string) string {
	parts := append([]string{toolNamePrefix}, commandPath...)
	raw := strings.Join(parts, "_")
	var builder strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			builder.WriteRune(r)
		} else {
			builder.WriteByte('_')
		}
	}
	name := builder.String()
	if len(name) > maxToolNameLength {
		name = name[:maxToolNameLength]
	}
	return name
}

// parseArgumentDefault converts the text default of a command argument to its typed value.
func parseArgumentDefault(argument gcmd.Argument) (any, bool, error) {
	if argument.Default == "" {
		return nil, false, nil
	}
	switch argument.Type {
	case gcmd.ArgumentTypeBool:
		value, err := strconv.ParseBool(argument.Default)
		if err != nil {
			return nil, false, fmt.Errorf("invalid boolean default %q: %w", argument.Default, err)
		}
		return value, true, nil
	case gcmd.ArgumentTypeInt:
		value, err := strconv.ParseInt(argument.Default, 10, 64)
		if err != nil {
			return nil, false, fmt.Errorf("invalid integer default %q: %w", argument.Default, err)
		}
		return value, true, nil
	case gcmd.ArgumentTypeFloat:
		value, err := strconv.ParseFloat(argument.Default, 64)
		if err != nil {
			return nil, false, fmt.Errorf("invalid float default %q: %w", argument.Default, err)
		}
		return value, true, nil
	default:
		return argument.Default, true, nil
	}
}

// inputSchema builds the JSON Schema describing accepted tool arguments.
func (t tool) inputSchema() map[string]any {
	properties := make(map[string]any, len(t.Arguments)+1)
	required := make([]string, 0, len(t.Arguments))
	for _, argument := range t.Arguments {
		property := map[string]any{
			"type": jsonSchemaType(argument.Type),
		}
		if argument.Description != "" {
			property["description"] = argument.Description
		}
		if argument.HasDefault {
			property["default"] = argument.Default
		}
		properties[argument.Name] = property
		if argument.Required {
			required = append(required, argument.Name)
		}
	}
	properties[workingDirectoryArgument] = map[string]any{
		"type":        "string",
		"description": "Working directory for the command. Relative paths resolve against the server root and must stay inside it.",
	}
	if t.MutationPlan {
		properties[dryRunArgument] = map[string]any{
			"type":        "boolean",
			"description": "Report planned file changes without writing them.",
		}
		properties[overwriteArgument] = map[string]any{
			"type":        "boolean",
			"description": "Allow replacing existing files. Without it, existing targets are refused.",
		}
	}
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// validateRisks validates that every allowlisted command declares a valid, coherent risk set.
func validateRisks(entry allowEntry) error {
	if len(entry.Risks) == 0 {
		return fmt.Errorf(`command "%s" must declare at least one risk`, strings.Join(entry.Command, " "))
	}
	seen := make(map[commandRisk]struct{}, len(entry.Risks))
	for _, risk := range entry.Risks {
		switch risk {
		case riskReadOnly, riskModifiesProject, riskDependsExternal:
		default:
			return fmt.Errorf(`command "%s" has unknown risk %q`, strings.Join(entry.Command, " "), risk)
		}
		if _, exists := seen[risk]; exists {
			return fmt.Errorf(`command "%s" repeats risk %q`, strings.Join(entry.Command, " "), risk)
		}
		seen[risk] = struct{}{}
	}
	if _, readOnly := seen[riskReadOnly]; readOnly && len(seen) > 1 {
		return fmt.Errorf(`command "%s" cannot combine read-only with other risks`, strings.Join(entry.Command, " "))
	}
	return nil
}

// recordsSteps reports whether a command should return machine-readable steps and artifacts.
func (t tool) recordsSteps() bool {
	if len(t.Command) == 0 {
		return false
	}
	return t.Command[0] == "gen" || t.Command[0] == "init"
}

// workspaceBoundaryNotice tells MCP clients that path checks are application-level guardrails.
const workspaceBoundaryNotice = "Path validation confines tool file access to the workspace root, but it is not an operating-system level sandbox."

// sdkTool converts a tool definition to the SDK tool type.
func (t tool) sdkTool() *sdkmcp.Tool {
	return &sdkmcp.Tool{
		Name:        t.Name,
		Description: toolDescriptionWithBoundaryNotice(t.Description),
		InputSchema: t.inputSchema(),
		Annotations: t.annotations(),
	}
}

// toolDescriptionWithBoundaryNotice appends the workspace boundary notice to a tool description.
func toolDescriptionWithBoundaryNotice(description string) string {
	description = strings.TrimSpace(description)
	if description == "" {
		return workspaceBoundaryNotice
	}
	if strings.Contains(description, workspaceBoundaryNotice) {
		return description
	}
	return description + "\n\n" + workspaceBoundaryNotice
}

// annotations maps command risk classes to MCP tool annotations.
// DestructiveHint is always set explicitly so read-only tools are not treated as
// potentially destructive when clients apply the MCP specification defaults.
func (t tool) annotations() *sdkmcp.ToolAnnotations {
	annotations := &sdkmcp.ToolAnnotations{}
	openWorld := false
	destructive := false
	for _, risk := range t.Risks {
		switch risk {
		case riskReadOnly:
			annotations.ReadOnlyHint = true
		case riskModifiesProject:
			destructive = true
		case riskDependsExternal:
			openWorld = true
		}
	}
	annotations.OpenWorldHint = &openWorld
	annotations.DestructiveHint = &destructive
	return annotations
}

// jsonSchemaType maps a gcmd argument type to a JSON Schema type.
func jsonSchemaType(argumentType gcmd.ArgumentType) string {
	switch argumentType {
	case gcmd.ArgumentTypeBool:
		return "boolean"
	case gcmd.ArgumentTypeInt:
		return "integer"
	case gcmd.ArgumentTypeFloat:
		return "number"
	default:
		return "string"
	}
}
