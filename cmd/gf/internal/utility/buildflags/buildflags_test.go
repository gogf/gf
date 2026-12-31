// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package buildflags

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestValidateExtra(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		valid := []string{
			"",
			"-trimpath",
			"-trimpath=true",
			"-race=false",
			"-tags 'integration test'",
			"-mod=readonly",
			"-mod vendor",
			"-gcflags \"all=-N -l\"",
			"-asmflags=all=-trimpath=/tmp",
			"-ldflags '-s -w' -tags=unit",
		}
		for _, value := range valid {
			t.AssertNil(ValidateExtra(value))
		}
	})
}

func TestValidateExtraRejectsUnsupportedOptions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		invalid := map[string]string{
			"-o /tmp/output":      "unsupported go build option",
			"-toolexec /bin/sh":   "unsupported go build option",
			"main.go":             "unsupported go build option",
			"-":                   "unsupported go build option",
			"-tags":               "requires a value",
			"-tags ''":            "requires a non-empty value",
			"-mod=invalid":        "-mod must be one of",
			"-trimpath=not-bool":  "expects a boolean value",
			"-tags 'unterminated": "invalid extra value",
			"-gcflags":            "requires a value",
			"-buildvcs=auto":      "unsupported go build option",
			"-tags=one -o next":   "unsupported go build option",
		}
		for value, expected := range invalid {
			err := ValidateExtra(value)
			t.AssertNE(err, nil)
			t.Assert(strings.Contains(err.Error(), expected), true)
		}
	})
}

func TestSplitFlagToken(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		name, value, hasValue := splitFlagToken("-mod=readonly")
		t.Assert(name, "-mod")
		t.Assert(value, "readonly")
		t.Assert(hasValue, true)

		name, value, hasValue = splitFlagToken("-race")
		t.Assert(name, "-race")
		t.Assert(value, "")
		t.Assert(hasValue, false)
	})
}
