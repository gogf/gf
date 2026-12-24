// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file registers the `gf gen tpl` command and its subcommands.

package cmd

import (
	"github.com/gogf/gf/v2/os/gcmd"

	"github.com/gogf/gf/cmd/gf/v2/internal/cmd/gentpl"
)

// newGenTplCommand builds the `gf gen tpl` command with its `init` subcommand.
func newGenTplCommand() *gcmd.Command {
	command, err := gcmd.NewFromObject(gentpl.CGenTpl{})
	if err != nil {
		panic(err)
	}
	return command
}
