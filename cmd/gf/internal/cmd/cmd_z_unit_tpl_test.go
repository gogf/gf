// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/pathguard"
)

func Test_Tpl_Parse_PathGuardRejectsOutsideRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		outside := t.TempDir()
		templatePath := gfile.Join(root, "tpl.txt")
		valuesPath := gfile.Join(root, "values.json")
		t.AssertNil(gfile.PutContents(templatePath, "hello {{.name}}"))
		t.AssertNil(gfile.PutContents(valuesPath, `{"name":"gf"}`))
		outputPath := gfile.Join(root, "out.txt")
		t.Setenv(pathguard.EnvAllowedRoot, root)

		parse := &cTpl{}
		_, err := parse.Parse(ctx, cTplParseInput{
			Path:   gfile.Join(outside, "tpl.txt"),
			Values: valuesPath,
			Output: outputPath,
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		_, err = parse.Parse(ctx, cTplParseInput{
			Path:   templatePath,
			Values: gfile.Join(outside, "values.json"),
			Output: outputPath,
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		_, err = parse.Parse(ctx, cTplParseInput{
			Path:   templatePath,
			Values: valuesPath,
			Output: gfile.Join(outside, "out.txt"),
		})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)
	})
}
