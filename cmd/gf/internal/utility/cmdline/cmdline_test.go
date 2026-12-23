// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmdline

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestSplit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		tokens, err := Split(`server -p 8080`)
		t.AssertNil(err)
		t.Assert(tokens, []string{"server", "-p", "8080"})

		tokens, err = Split(`-ldflags "-s -w"`)
		t.AssertNil(err)
		t.Assert(tokens, []string{"-ldflags", "-s -w"})

		tokens, err = Split(`-e 'hello world' "a\"b" ''`)
		t.AssertNil(err)
		t.Assert(tokens, []string{"-e", "hello world", `a"b`, ""})

		tokens, err = Split(`a\ b C:\dir\file`)
		t.AssertNil(err)
		t.Assert(tokens, []string{"a b", `C:\dir\file`})

		tokens, err = Split("  \t\n ")
		t.AssertNil(err)
		t.Assert(len(tokens), 0)
	})
}

func TestSplit_Errors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		_, err := Split(`server "unterminated`)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "unterminated double quote"), true)

		_, err = Split(`server 'unterminated`)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "unterminated single quote"), true)

		tokens, err := Split(`trailing\`)
		t.AssertNil(err)
		t.Assert(tokens, []string{`trailing\`})
	})
}
