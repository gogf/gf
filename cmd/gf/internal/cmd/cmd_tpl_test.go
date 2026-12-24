// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the "gf tpl parse" command with both file and directory paths outside CWD.

package cmd

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Tpl_Parse_ExternalPaths verifies that cTpl.Parse configures view search paths
// so both single files and directories outside the working directory parse cleanly.
func Test_Tpl_Parse_ExternalPaths(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			baseDir    = t.TempDir()
			valuesFile = filepath.Join(baseDir, "values.json")
			singleTpl  = filepath.Join(baseDir, "single.tpl")
			singleOut  = filepath.Join(baseDir, "single.out")
			tplDir     = filepath.Join(baseDir, "templates")
			dirOut     = filepath.Join(baseDir, "out")
		)
		t.AssertNil(os.MkdirAll(tplDir, 0o700))
		t.AssertNil(os.WriteFile(valuesFile, []byte(`{"name":"GoFrame"}`), 0o600))
		t.AssertNil(os.WriteFile(singleTpl, []byte(`hello {{.name}}`), 0o600))
		t.AssertNil(os.WriteFile(filepath.Join(tplDir, "a.tpl"), []byte(`dir {{.name}}`), 0o600))

		_, err := Tpl.Parse(context.Background(), cTplParseInput{
			Path:       singleTpl,
			Pattern:    "*",
			Recursive:  true,
			Values:     valuesFile,
			Output:     singleOut,
			Delimiters: "{{,}}",
		})
		t.AssertNil(err)
		gotSingle, err := os.ReadFile(singleOut)
		t.AssertNil(err)
		t.Assert(string(gotSingle), "hello GoFrame")

		_, err = Tpl.Parse(context.Background(), cTplParseInput{
			Path:       tplDir,
			Pattern:    "*.tpl",
			Recursive:  true,
			Values:     valuesFile,
			Output:     dirOut,
			Delimiters: "{{,}}",
		})
		t.AssertNil(err)
		gotDir, err := os.ReadFile(filepath.Join(dirOut, "a.tpl"))
		t.AssertNil(err)
		t.Assert(string(gotDir), "dir GoFrame")
	})
}
