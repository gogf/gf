// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file validates MCP tool arguments and builds safe command line arguments.

package mcpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/os/gcmd"
)

const (
	// maxToolArgumentCount bounds the number of JSON fields accepted in one tool call.
	maxToolArgumentCount = 64
	// maxToolArgumentValueLength bounds one decoded string argument in bytes.
	maxToolArgumentValueLength = 16 * 1024
	// maxToolTotalArgumentLength bounds the combined decoded argument text in bytes.
	maxToolTotalArgumentLength = 64 * 1024
)

// parsedArguments holds the validated command line produced from tool arguments.
type parsedArguments struct {
	WorkingDirectory string   // WorkingDirectory is the requested working directory, empty for the default.
	Args             []string // Args is the complete gf argv excluding the executable name.
	DryRun           bool     // DryRun reports whether planned writes should be returned without changes.
	Overwrite        bool     // Overwrite reports whether existing files may be replaced.
}

// decodedArgument is a validated tool argument value ready for command line formatting.
type decodedArgument struct {
	Text      string // Text is the command line representation of the value.
	BoolValue bool   // BoolValue is populated when the argument type is boolean.
}

// buildCommandArguments validates raw MCP arguments and converts them to gf command line arguments.
func buildCommandArguments(t tool, rawArguments json.RawMessage) (parsedArguments, error) {
	rawObject, err := decodeArgumentObject(rawArguments)
	if err != nil {
		return parsedArguments{}, err
	}
	if len(rawObject) > maxToolArgumentCount {
		return parsedArguments{}, fmt.Errorf("too many arguments: got %d, limit is %d", len(rawObject), maxToolArgumentCount)
	}
	argumentByName := make(map[string]toolArgument, len(t.Arguments))
	for _, argument := range t.Arguments {
		argumentByName[argument.Name] = argument
	}
	for name := range rawObject {
		if name == workingDirectoryArgument {
			continue
		}
		if t.MutationPlan && (name == dryRunArgument || name == overwriteArgument) {
			continue
		}
		if _, ok := argumentByName[name]; !ok {
			return parsedArguments{}, fmt.Errorf("unknown argument %q", name)
		}
	}

	parsed := parsedArguments{}
	if t.MutationPlan {
		if parsed.DryRun, err = decodeOptionalBool(rawObject, dryRunArgument); err != nil {
			return parsedArguments{}, err
		}
		if parsed.Overwrite, err = decodeOptionalBool(rawObject, overwriteArgument); err != nil {
			return parsedArguments{}, err
		}
	}
	if rawWorkingDirectory, ok := rawObject[workingDirectoryArgument]; ok {
		if isJSONNull(rawWorkingDirectory) {
			return parsedArguments{}, fmt.Errorf("argument %q must be a string", workingDirectoryArgument)
		}
		if err := json.Unmarshal(rawWorkingDirectory, &parsed.WorkingDirectory); err != nil {
			return parsedArguments{}, fmt.Errorf("argument %q must be a string", workingDirectoryArgument)
		}
	}
	totalLength := len(parsed.WorkingDirectory)
	if totalLength > maxToolTotalArgumentLength {
		return parsedArguments{}, fmt.Errorf("argument %q exceeds the maximum argument length", workingDirectoryArgument)
	}

	flags := make([]string, 0, len(t.Arguments))
	positional := make([]string, 0)
	for _, argument := range t.Arguments {
		rawValue, exists := rawObject[argument.Name]
		if !exists || isJSONNull(rawValue) {
			if argument.Required {
				return parsedArguments{}, fmt.Errorf("missing required argument %q", argument.Name)
			}
			continue
		}
		decoded, decodeErr := decodeArgumentValue(argument, rawValue)
		if decodeErr != nil {
			return parsedArguments{}, decodeErr
		}
		if argument.Type == gcmd.ArgumentTypeString || argument.Type == "" {
			if valueErr := validateStringArgumentValue(argument, decoded.Text); valueErr != nil {
				return parsedArguments{}, valueErr
			}
		}
		if argument.IsArg {
			if decoded.Text == "" {
				return parsedArguments{}, fmt.Errorf("argument %q must not be empty", argument.Name)
			}
			positional = append(positional, decoded.Text)
			totalLength += len(decoded.Text)
			continue
		}
		if argument.Orphan && argument.Type == gcmd.ArgumentTypeBool {
			if decoded.BoolValue {
				flags = append(flags, "-"+argument.Name)
			} else if defaultBool, ok := argument.Default.(bool); ok && defaultBool {
				// An enabled-by-default orphan flag needs an explicit false value to be disabled.
				flags = append(flags, "-"+argument.Name+"=false")
			}
			continue
		}
		if decoded.Text == "" {
			// The gcmd option parser cannot represent an empty -name= value; omit the flag so defaults apply.
			if argument.Required {
				return parsedArguments{}, fmt.Errorf("argument %q must not be empty", argument.Name)
			}
			continue
		}
		flags = append(flags, "-"+argument.Name+"="+decoded.Text)
		totalLength += len(decoded.Text)
	}
	if totalLength > maxToolTotalArgumentLength {
		return parsedArguments{}, fmt.Errorf("total argument length exceeds %d bytes", maxToolTotalArgumentLength)
	}

	fixedFlags, err := buildFixedArgumentFlags(t)
	if err != nil {
		return parsedArguments{}, err
	}
	parsed.Args = make([]string, 0)
	parsed.Args = append(parsed.Args, t.Command...)
	parsed.Args = append(parsed.Args, flags...)
	parsed.Args = append(parsed.Args, positional...)
	parsed.Args = append(parsed.Args, fixedFlags...)
	return parsed, nil
}

// buildFixedArgumentFlags converts hidden fixed arguments into command line flags.
func buildFixedArgumentFlags(t tool) ([]string, error) {
	if len(t.FixedArgs) == 0 {
		return nil, nil
	}
	argumentByName := make(map[string]toolArgument, len(t.Arguments))
	for _, argument := range t.Arguments {
		argumentByName[argument.Name] = argument
	}
	names := make([]string, 0, len(t.FixedArgs))
	for name := range t.FixedArgs {
		names = append(names, name)
	}
	sort.Strings(names)
	flags := make([]string, 0, len(names))
	for _, name := range names {
		argument, ok := argumentByName[name]
		if !ok {
			return nil, fmt.Errorf("fixed argument %q is not declared", name)
		}
		rawValue, err := json.Marshal(t.FixedArgs[name])
		if err != nil {
			return nil, fmt.Errorf("encode fixed argument %q: %w", name, err)
		}
		decoded, err := decodeArgumentValue(argument, rawValue)
		if err != nil {
			return nil, err
		}
		if argument.Orphan && argument.Type == gcmd.ArgumentTypeBool {
			if decoded.BoolValue {
				flags = append(flags, "-"+argument.Name)
			}
			continue
		}
		flags = append(flags, "-"+argument.Name+"="+decoded.Text)
	}
	return flags, nil
}

// decodeOptionalBool decodes an optional boolean tool argument.
func decodeOptionalBool(rawObject map[string]json.RawMessage, name string) (bool, error) {
	rawValue, exists := rawObject[name]
	if !exists || isJSONNull(rawValue) {
		return false, nil
	}
	var value bool
	if err := json.Unmarshal(rawValue, &value); err != nil {
		return false, fmt.Errorf("argument %q must be a boolean", name)
	}
	return value, nil
}

// decodeArgumentObject decodes raw tool arguments into a JSON object map.
func decodeArgumentObject(rawArguments json.RawMessage) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(rawArguments)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return map[string]json.RawMessage{}, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return nil, fmt.Errorf("arguments must be a JSON object: %w", err)
	}
	return object, nil
}

// isJSONNull reports whether raw JSON represents null.
func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// validateStringArgumentValue rejects unsafe string values before they reach gcmd.
func validateStringArgumentValue(argument toolArgument, value string) error {
	if len(value) > maxToolArgumentValueLength {
		return fmt.Errorf("argument %q exceeds the maximum length of %d bytes", argument.Name, maxToolArgumentValueLength)
	}
	if strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("argument %q must not contain NUL bytes", argument.Name)
	}
	if hasPathTraversalSegment(value) {
		return fmt.Errorf(`argument %q must not contain ".." path segments`, argument.Name)
	}
	if strings.HasPrefix(value, "-") && !argument.AllowLeadingDash {
		return fmt.Errorf(`argument %q must not start with "-"`, argument.Name)
	}
	return nil
}

// hasPathTraversalSegment reports whether value contains a ".." path segment.
func hasPathTraversalSegment(value string) bool {
	for _, segment := range strings.FieldsFunc(value, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if segment == ".." {
			return true
		}
	}
	return value == ".."
}

// decodeArgumentValue validates a raw JSON value against the declared argument type.
func decodeArgumentValue(argument toolArgument, rawValue json.RawMessage) (decodedArgument, error) {
	decoder := json.NewDecoder(bytes.NewReader(rawValue))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return decodedArgument{}, fmt.Errorf("invalid value for argument %q: %w", argument.Name, err)
	}
	switch argument.Type {
	case gcmd.ArgumentTypeBool:
		boolean, ok := value.(bool)
		if !ok {
			return decodedArgument{}, argumentTypeError(argument, "a boolean")
		}
		return decodedArgument{
			Text:      strconv.FormatBool(boolean),
			BoolValue: boolean,
		}, nil
	case gcmd.ArgumentTypeInt:
		number, ok := value.(json.Number)
		if !ok {
			return decodedArgument{}, argumentTypeError(argument, "an integer")
		}
		integer, err := strconv.ParseInt(number.String(), 10, 64)
		if err != nil {
			return decodedArgument{}, argumentTypeError(argument, "an integer")
		}
		return decodedArgument{Text: strconv.FormatInt(integer, 10)}, nil
	case gcmd.ArgumentTypeFloat:
		number, ok := value.(json.Number)
		if !ok {
			return decodedArgument{}, argumentTypeError(argument, "a number")
		}
		float, err := strconv.ParseFloat(number.String(), 64)
		if err != nil {
			return decodedArgument{}, argumentTypeError(argument, "a number")
		}
		return decodedArgument{Text: strconv.FormatFloat(float, 'g', -1, 64)}, nil
	default:
		text, ok := value.(string)
		if !ok {
			return decodedArgument{}, argumentTypeError(argument, "a string")
		}
		return decodedArgument{Text: text}, nil
	}
}

// argumentTypeError builds a consistent type validation error.
func argumentTypeError(argument toolArgument, expected string) error {
	return fmt.Errorf("argument %q must be %s", argument.Name, expected)
}
