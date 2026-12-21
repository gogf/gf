// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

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
	// toolNamePrefix is the prefix shared by all generated tool names.
	toolNamePrefix = "gf"
	// maxToolNameLength is the maximum tool name length accepted by the MCP specification.
	maxToolNameLength = 128
)

// allowEntry describes a command that is allowed to be exposed as an MCP tool.
type allowEntry struct {
	Command  []string // Command  holds the command path below the gf root command.
	Required []string // Required  holds tool arguments that must be provided by the caller.
}

// defaultAllowlist is the denylist-by-default set of commands exposed to MCP clients.
// Interactive, long-running and self-management commands stay out of this list.
var defaultAllowlist = []allowEntry{
	{Command: []string{"version"}},
	{Command: []string{"env"}},
	{Command: []string{"gen", "dao"}},
	{Command: []string{"gen", "enums"}},
}

// toolArgument describes one command argument exposed in a tool schema.
type toolArgument struct {
	Name        string            // Name is the command option or positional argument name.
	Description string            // Description is shown to MCP clients as the argument description.
	Type        gcmd.ArgumentType // Type is the basic value type for JSON Schema generation.
	Default     any               // Default is the typed default value, nil when no default is declared.
	HasDefault  bool              // HasDefault reports whether Default is declared.
	Required    bool              // Required reports whether the caller must provide this argument.
	IsArg       bool              // IsArg marks a positional command line argument instead of an option.
	Orphan      bool              // Orphan marks an option that takes no value when enabled.
}

// tool is the SDK-independent definition of one MCP tool.
type tool struct {
	Name        string         // Name is the exposed MCP tool name.
	Description string         // Description is shown to MCP clients.
	Command     []string       // Command is the gf subcommand path executed by the tool.
	Arguments   []toolArgument // Arguments lists supported arguments in command declaration order.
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
	definition := tool{
		Name:        toolName(entry.Command),
		Description: commandDescription(command),
		Command:     append([]string{}, entry.Command...),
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
			Name:        argument.Name,
			Description: argument.Brief,
			Type:        argumentType,
			Default:     defaultValue,
			HasDefault:  hasDefault,
			Required:    isRequired,
			IsArg:       argument.IsArg,
			Orphan:      argument.Orphan,
		})
		argumentNames[argument.Name] = struct{}{}
	}
	for _, name := range entry.Required {
		if _, ok := argumentNames[name]; !ok {
			return tool{}, fmt.Errorf(`command "%s" required argument "%s" not found`, strings.Join(entry.Command, " "), name)
		}
	}
	return definition, nil
}

// helpOptionName mirrors the built-in gcmd help option that is not part of tool input.
const helpOptionName = "help"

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

// sdkTool converts a tool definition to the SDK tool type.
func (t tool) sdkTool() *sdkmcp.Tool {
	return &sdkmcp.Tool{
		Name:        t.Name,
		Description: t.Description,
		InputSchema: t.inputSchema(),
	}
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
