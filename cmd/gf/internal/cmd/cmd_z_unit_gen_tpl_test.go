// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

// Test_Gen_Tpl_Help checks `gf gen -h`, `gf gen tpl -h` and `gf gen tpl init -h`.
func Test_Gen_Tpl_Help(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		defer gcmd.Init(os.Args...)

		command, err := gcmd.NewFromObject(Gen)
		t.AssertNil(err)

		var runErr error
		genHelp, err := captureStdout(func() {
			_, runErr = command.RunWithSpecificArgs(ctx, []string{"gf", "-h"})
		})
		t.AssertNil(err)
		t.AssertNil(runErr)
		t.Assert(strings.Contains(genHelp, "tpl"), true)
		t.Assert(strings.Contains(genHelp, "generate go files from database tables and templates"), true)

		tplHelp, err := captureStdout(func() {
			_, runErr = command.RunWithSpecificArgs(ctx, []string{"gf", "tpl", "-h"})
		})
		t.AssertNil(err)
		t.AssertNil(runErr)
		t.Assert(strings.Contains(tplHelp, "init"), true)
		t.Assert(strings.Contains(tplHelp, "write the builtin templates to the hack/template directory"), true)
		for _, option := range []string{
			"--path", "--link", "--group", "--tables", "--tablesEx", "--shardingPattern", "--importPrefix",
		} {
			t.Assert(strings.Contains(tplHelp, option), true)
		}

		initHelp, err := captureStdout(func() {
			_, runErr = command.RunWithSpecificArgs(ctx, []string{"gf", "tpl", "init", "-h"})
		})
		t.AssertNil(err)
		t.AssertNil(runErr)
		t.Assert(strings.Contains(initHelp, "gf gen tpl init"), true)
	})
}

// Test_Gen_Tpl_InitCommand runs `gf gen tpl init` in a temporary project.
func Test_Gen_Tpl_InitCommand(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		defer gcmd.Init(os.Args...)

		projPath := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(projPath))
		defer func() {
			t.AssertNil(gfile.Remove(projPath))
		}()
		origWd := gfile.Pwd()
		defer func() {
			t.AssertNil(gfile.Chdir(origWd))
		}()
		t.AssertNil(gfile.Chdir(projPath))

		command, err := gcmd.NewFromObject(Gen)
		t.AssertNil(err)

		var runErr error
		_, err = captureStdout(func() {
			_, runErr = command.RunWithSpecificArgs(ctx, []string{"gf", "tpl", "init"})
		})
		t.AssertNil(err)
		t.AssertNil(runErr)
		t.Assert(gfile.Exists(filepath.Join(projPath, "hack", "template", "model", "entity", "{{.table.Name}}.gen.tpl")), true)
	})
}
