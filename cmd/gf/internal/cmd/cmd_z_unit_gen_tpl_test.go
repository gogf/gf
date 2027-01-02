// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests command wiring for `gf gen tpl init`.

package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
)

// Test_Gen_Tpl_Init_Command checks `gf gen tpl init` is reachable from `gf gen`.
func Test_Gen_Tpl_Init_Command(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		defer gcmd.Init(os.Args...)

		var (
			tempDir = gfile.Temp(guid.S())
			tplPath = filepath.Join(tempDir, "templates")
		)
		t.AssertNil(gfile.Mkdir(tempDir))
		defer func() {
			t.AssertNil(gfile.Remove(tempDir))
		}()

		command, err := gcmd.NewFromObject(Gen)
		t.AssertNil(err)
		_, err = command.RunWithSpecificArgs(ctx, []string{"gf", "tpl", "init", "-tp", tplPath})
		t.AssertNil(err)
		t.Assert(gfile.Exists(filepath.Join(tplPath, "controller", "{{.table.OutputName}}.gen.tpl")), true)
		t.Assert(gfile.Exists(filepath.Join(tplPath, "dao", "{{.table.OutputName}}.gen.tpl")), true)
	})
}
