// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file provides terminal detection helpers shared by CLI commands.

package utils

import (
	"os"

	"golang.org/x/term"
)

// IsInteractiveTerminal reports whether the given file is a real interactive
// terminal. Nil files, pipes, regular files and /dev/null return false.
func IsInteractiveTerminal(file *os.File) bool {
	if file == nil {
		return false
	}
	return term.IsTerminal(int(file.Fd()))
}
