// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go -bench=".*"

package gstr_test

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
)

func Test_IsGNUVersion(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertEQ(gstr.IsGNUVersion(""), false)
		t.AssertEQ(gstr.IsGNUVersion("v"), false)
		t.AssertEQ(gstr.IsGNUVersion("v0"), true)
		t.AssertEQ(gstr.IsGNUVersion("v0."), false)
		t.AssertEQ(gstr.IsGNUVersion("v1."), false)
		t.AssertEQ(gstr.IsGNUVersion("v1.1"), true)
		t.AssertEQ(gstr.IsGNUVersion("v1.1.0"), true)
		t.AssertEQ(gstr.IsGNUVersion("v1.1."), false)
		t.AssertEQ(gstr.IsGNUVersion("v1.1.0.0"), false)
		t.AssertEQ(gstr.IsGNUVersion("v0.0.0"), true)
		t.AssertEQ(gstr.IsGNUVersion("v1.1.-1"), false)
		t.AssertEQ(gstr.IsGNUVersion("v1.1.+1"), false)
	})
}

func Test_CompareVersion(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertEQ(gstr.CompareVersion("1", ""), 1)
		t.AssertEQ(gstr.CompareVersion("", ""), 0)
		t.AssertEQ(gstr.CompareVersion("", "v0.1"), -1)
		t.AssertEQ(gstr.CompareVersion("1", "v0.99"), 1)
		t.AssertEQ(gstr.CompareVersion("v1.0", "v0.99"), 1)
		t.AssertEQ(gstr.CompareVersion("v1.0.1", "v1.1.0"), -1)
		t.AssertEQ(gstr.CompareVersion("1.0.1", "v1.1.0"), -1)
		t.AssertEQ(gstr.CompareVersion("1.0.0", "v0.1.0"), 1)
		t.AssertEQ(gstr.CompareVersion("1.0.0", "v1.0.0"), 0)
	})
}

func Test_CompareVersionGo(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertEQ(gstr.CompareVersionGo("1", ""), 1)
		t.AssertEQ(gstr.CompareVersionGo("", ""), 0)
		t.AssertEQ(gstr.CompareVersionGo("", "v0.1"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.0.1", "v1.1.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("1.0.1", "v1.1.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("1.0.0", "v0.1.0"), 1)
		t.AssertEQ(gstr.CompareVersionGo("1.0.0", "v1.0.0"), 0)
		t.AssertEQ(gstr.CompareVersionGo("1.0.0", "v1.0"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v0.0.0-20190626092158-b2ccc519800e", "0.0.0-20190626092158"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v0.0.0-20190626092159-b2ccc519800e", "0.0.0-20190626092158"), 1)

		// Specially in Golang:
		// "v1.12.2-0.20200413154443-b17e3a6804fa" < "v1.12.2"
		// "v1.12.3-0.20200413154443-b17e3a6804fa" > "v1.12.2"
		t.AssertEQ(gstr.CompareVersionGo("v1.12.2-0.20200413154443-b17e3a6804fa", "v1.12.2"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.12.2", "v1.12.2-0.20200413154443-b17e3a6804fa"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.12.3-0.20200413154443-b17e3a6804fa", "v1.12.2"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.12.2", "v1.12.3-0.20200413154443-b17e3a6804fa"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.12.2-0.20200413154443-b17e3a6804fa", "v0.0.0-20190626092158-b2ccc519800e"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.12.2-0.20200413154443-b17e3a6804fa", "v1.12.2-0.20200413154444-b2ccc519800e"), -1)
		// Hyphenated pre-release names are not pseudo-versions and stay intact.
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc-a", "v1.2.3-rc-b"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc-b", "v1.2.3-rc-a"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc-a", "v1.2.3-rc-a"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc-a", "v1.2.3-rc"), 1)

		// Specially in Golang:
		// "v4.20.1+incompatible" < "v4.20.1"
		t.AssertEQ(gstr.CompareVersionGo("v4.20.0+incompatible", "4.20.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("4.20.0", "v4.20.0+incompatible"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v4.20.0+incompatible", "4.20.1"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v4.20.0+incompatible", "v4.20.0+incompatible"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-beta", "v1.2.3"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-beta", "v1.2.3-alpha"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-beta.1", "v1.2.3"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-beta.10", "v1.2.3-beta.2"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3", "v1.2.3-rc.1"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc.1", "v1.2.3-rc.1"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-alpha", "v1.2.3-alpha.1"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-alpha.1", "v1.2.3-alpha"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-1", "v1.2.3-alpha"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-alpha", "v1.2.3-1"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-beta.2", "v1.2.3-beta.10"), -1)

		// A + suffix must not hide the trailing hash of a pseudo-version.
		t.AssertEQ(gstr.CompareVersionGo("v2.0.0-20190626092158-b2ccc519800e+incompatible", "v2.0.0-20190626092158-b2ccc519800e"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v2.0.0-20190626092158-b2ccc519800e", "v2.0.0-20190626092158-b2ccc519800e+incompatible"), 1)
		t.AssertEQ(gstr.CompareVersionGo("v2.0.0-20190626092158-b2ccc519800e+incompatible", "v2.0.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v2.0.0-20190626092158-b2ccc519800e+incompatible", "v2.0.0-20190626092158-b2ccc519800e+incompatible"), 0)

		// Non-pseudo-versions stay intact so every rejection path in
		// isPseudoVersion is exercised through CompareVersionGo.
		t.AssertEQ(gstr.CompareVersionGo("v0.0.0-20190626092158-b2ccc519800", "v0.0.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v0.0.0-20190626092158-zzzzzzzzzzzz", "v0.0.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v0.0.0-20190626092158-zzzzzzzzzzzz", "v0.0.0-20190626092158-zzzzzzzzzzzz"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc-abcdef012345", "v1.2.3"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-abcdefghijklmn-abcdef012345", "v1.2.3"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc20190626092158-abcdef012345", "v1.2.3"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-rc20190626092158-abcdef012345", "v1.2.3-rc20190626092158-abcdef012345"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v0.1.0-20190626092158-abcdef012345", "v0.1.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v0.0.1-20190626092158-abcdef012345", "v0.0.1"), -1)
		t.AssertEQ(gstr.CompareVersionGo("va.0.0-20190626092158-abcdef012345", "va.0.0"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-pre.1.20190626092158-abcdef012345", "v1.2.3"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-pre0.20190626092158-abcdef012345", "v1.2.3"), -1)

		// The second pseudo-version form vX.Y.Z-pre.0.<ts>-<hash>.
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-pre.0.20190626092158-abcdef012345", "v1.2.3"), -1)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-pre.0.20190626092158-abcdef012345", "v1.2.3-pre.0.20190626092158-abcdef012345"), 0)
		t.AssertEQ(gstr.CompareVersionGo("v1.2.3-pre.0.20190626092158-abcdef012345", "v1.2.3-pre.0.20190626092159-abcdef012345"), -1)

	})
}
