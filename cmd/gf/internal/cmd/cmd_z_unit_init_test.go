// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
)

// Test_Init_NoInputValidation verifies non-interactive mode fails instead of waiting for stdin.
func Test_Init_NoInputValidation(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, err := Init.Index(context.Background(), cInitInput{NoInput: true})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "project name is required"), true)

		_, err = Init.Index(context.Background(), cInitInput{NoInput: true, Interactive: true})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), `cannot be used with "no-input"`), true)

		originalDir, err := os.Getwd()
		t.AssertNil(err)
		defer func() {
			t.AssertNil(os.Chdir(originalDir))
		}()
		tempDir := t.TempDir()
		t.AssertNil(os.Chdir(tempDir))
		t.AssertNil(gfile.Mkdir("existing"))
		t.AssertNil(gfile.PutContents(gfile.Join("existing", "main.go"), "package main"))

		_, err = Init.Index(context.Background(), cInitInput{Name: "existing", NoInput: true})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "is not empty"), true)
	})
}
