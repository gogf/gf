// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package cmdline implements shell-style argument splitting without invoking a shell.
package cmdline

import (
	"fmt"
	"strings"
	"unicode"
)

// Split splits a command argument string into tokens using whitespace separators,
// single quotes, double quotes and backslash escapes for whitespace, quotes and backslashes.
// Backslashes before other characters are preserved so Windows paths remain intact.
func Split(input string) ([]string, error) {
	var (
		args    = make([]string, 0)
		current strings.Builder
		started bool
	)
	runes := []rune(input)
	flush := func() {
		if started {
			args = append(args, current.String())
			current.Reset()
			started = false
		}
	}
	for index := 0; index < len(runes); index++ {
		r := runes[index]
		switch {
		case unicode.IsSpace(r):
			flush()
		case r == '\'':
			started = true
			closed := false
			for index++; index < len(runes); index++ {
				if runes[index] == '\'' {
					closed = true
					break
				}
				current.WriteRune(runes[index])
			}
			if !closed {
				return nil, fmt.Errorf("unterminated single quote")
			}
		case r == '"':
			started = true
			closed := false
			for index++; index < len(runes); index++ {
				switch runes[index] {
				case '"':
					closed = true
				case '\\':
					if index+1 < len(runes) && (runes[index+1] == '"' || runes[index+1] == '\\') {
						index++
						current.WriteRune(runes[index])
					} else {
						current.WriteRune('\\')
					}
				default:
					current.WriteRune(runes[index])
				}
				if closed {
					break
				}
			}
			if !closed {
				return nil, fmt.Errorf("unterminated double quote")
			}
		case r == '\\':
			if index+1 < len(runes) && isEscapable(runes[index+1]) {
				index++
				started = true
				current.WriteRune(runes[index])
			} else {
				started = true
				current.WriteRune(r)
			}
		default:
			started = true
			current.WriteRune(r)
		}
	}
	flush()
	return args, nil
}

// isEscapable reports whether a backslash may escape the next character outside quotes.
func isEscapable(r rune) bool {
	return r == '\\' || r == '\'' || r == '"' || unicode.IsSpace(r)
}
