// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/util/gtag"
)

var (
	Gen = newGenCommand()
)

type cGen struct {
	g.Meta `name:"gen"`
	cGenDao
	cGenEnums
	cGenCtrl
	cGenPb
	cGenPbEntity
	cGenService
}

// newGenCommand builds the `gf gen` command and attaches nested subcommands.
func newGenCommand() *gcmd.Command {
	command, err := gcmd.NewFromObject(cGen{})
	if err != nil {
		panic(err)
	}
	command.Brief = cGenBrief
	command.Description = cGenDc
	if err = command.AddCommand(newGenTplCommand()); err != nil {
		panic(err)
	}
	return command
}

const (
	cGenBrief = `automatically generate go files for dao/do/entity/pb/pbentity`
	cGenDc    = `
The "gen" command is designed for multiple generating purposes. 
It's currently supporting generating go files for ORM models, protobuf and protobuf entity files.
Please use "gf gen dao -h" for specified type help.
`
)

func init() {
	gtag.Sets(g.MapStrStr{
		`cGenBrief`: cGenBrief,
		`cGenDc`:    cGenDc,
	})
}
