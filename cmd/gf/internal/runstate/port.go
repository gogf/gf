// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file contains listen-port detection helpers for run arguments and output lines.

package runstate

import (
	"regexp"
	"strconv"
	"strings"
)

// listenPortPattern matches common application listen announcements with a port.
var listenPortPattern = regexp.MustCompile(`(?i)(?:listen(?:ing)?|serv(?:ing|er)|started)[^\n]*?[:=](\d{2,5})`)

// DetectPortFromArgs extracts a listen port from common application arguments.
func DetectPortFromArgs(args []string) int {
	for index := 0; index < len(args); index++ {
		argument := strings.TrimSpace(args[index])
		switch argument {
		case "-p", "--port", "-port":
			if index+1 < len(args) {
				if port, ok := parsePort(args[index+1]); ok {
					return port
				}
			}
		default:
			for _, prefix := range []string{"-p=", "--port=", "-port="} {
				if strings.HasPrefix(argument, prefix) {
					if port, ok := parsePort(strings.TrimPrefix(argument, prefix)); ok {
						return port
					}
				}
			}
		}
	}
	return 0
}

// DetectPortFromLine extracts a listen port from an application output line.
func DetectPortFromLine(line string) int {
	matches := listenPortPattern.FindStringSubmatch(line)
	if matches == nil {
		return 0
	}
	port, ok := parsePort(matches[1])
	if !ok {
		return 0
	}
	return port
}

// parsePort parses and validates a TCP port string.
func parsePort(value string) (int, bool) {
	port, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || port <= 0 || port > 65535 {
		return 0, false
	}
	return port, true
}
