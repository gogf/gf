// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gcmd_test

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/test/gtest"
)

// MetadataTestCommand is a command object used to test argument metadata extraction.
type MetadataTestCommand struct {
	g.Meta `name:"metadata"`
}

// MetadataTestInput defines fields with different basic types.
type MetadataTestInput struct {
	g.Meta `name:"run"`
	Text   string   `name:"text" brief:"text argument"`
	Flag   bool     `name:"flag" brief:"boolean argument"`
	Count  int      `name:"count" brief:"integer argument"`
	Ratio  float64  `name:"ratio" brief:"float argument"`
	Items  []string `name:"items" brief:"unsupported kind"`
}

// MetadataTestOutput is the output of the metadata test command.
type MetadataTestOutput struct{}

// Run is the handler of the metadata test command.
func (MetadataTestCommand) Run(_ context.Context, _ MetadataTestInput) (*MetadataTestOutput, error) {
	return &MetadataTestOutput{}, nil
}

func Test_Command_Commands(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cmd, err := gcmd.NewFromObject(&MetadataTestCommand{})
		t.AssertNil(err)

		commands := cmd.Commands()
		t.Assert(len(commands), 1)
		t.Assert(commands[0].Name, "run")

		commands[0] = nil
		t.AssertNE(cmd.Commands()[0], nil)
		t.Assert(cmd.Commands()[0].Name, "run")
		t.Assert(cmd.Commands()[0].Root(), cmd)
	})
}

func Test_Command_ArgumentType(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cmd, err := gcmd.NewFromObject(&MetadataTestCommand{})
		t.AssertNil(err)
		commands := cmd.Commands()
		t.Assert(len(commands), 1)

		arguments := make(map[string]gcmd.Argument)
		for _, argument := range commands[0].Arguments {
			arguments[argument.Name] = argument
		}
		t.Assert(arguments["text"].Type, gcmd.ArgumentTypeString)
		t.Assert(arguments["flag"].Type, gcmd.ArgumentTypeBool)
		t.Assert(arguments["count"].Type, gcmd.ArgumentTypeInt)
		t.Assert(arguments["ratio"].Type, gcmd.ArgumentTypeFloat)
		t.Assert(arguments["items"].Type, gcmd.ArgumentTypeString)
	})
}
