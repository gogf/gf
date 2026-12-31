// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package buildflags validates pass-through go build options for guarded MCP executions.
package buildflags

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/cmdline"
)

const (
	// AllowedExtraFlags lists the go build options accepted from callers.
	AllowedExtraFlags = "-mod, -tags, -trimpath, -race, -gcflags, -asmflags, -ldflags"
	// AllowedModValues lists accepted -mod option values.
	AllowedModValues = "mod, readonly, vendor"
)

// ValidateExtra accepts only whitelisted go build options and rejects positionals,
// output overrides, tool executors and malformed quotes.
func ValidateExtra(value string) error {
	tokens, err := cmdline.Split(value)
	if err != nil {
		return fmt.Errorf("invalid extra value: %w", err)
	}
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		if !strings.HasPrefix(token, "-") || token == "-" {
			return fmt.Errorf("unsupported go build option %q; allowed options: %s", token, AllowedExtraFlags)
		}
		name, flagValue, hasValue := splitFlagToken(token)
		switch name {
		case "-trimpath", "-race":
			if hasValue {
				if _, parseErr := strconv.ParseBool(flagValue); parseErr != nil {
					return fmt.Errorf("go build option %q expects a boolean value", name)
				}
			}
			continue
		case "-mod", "-tags", "-gcflags", "-asmflags", "-ldflags":
			if !hasValue {
				if index+1 >= len(tokens) {
					return fmt.Errorf("go build option %q requires a value", name)
				}
				index++
				flagValue = tokens[index]
			}
			if flagValue == "" {
				return fmt.Errorf("go build option %q requires a non-empty value", name)
			}
			if name == "-mod" && flagValue != "mod" && flagValue != "readonly" && flagValue != "vendor" {
				return fmt.Errorf("go build option -mod must be one of: %s", AllowedModValues)
			}
		default:
			return fmt.Errorf("unsupported go build option %q; allowed options: %s", name, AllowedExtraFlags)
		}
	}
	return nil
}

// splitFlagToken splits -flag=value tokens.
func splitFlagToken(token string) (name, value string, hasValue bool) {
	if separator := strings.IndexByte(token, '='); separator >= 0 {
		return token[:separator], token[separator+1:], true
	}
	return token, "", false
}
