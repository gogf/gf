// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build windows

// Windows-specific static disk path verification tests.

package ghttp

import (
	"testing"

	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_MatchStaticDiskPath_Windows(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			rootDir = t.TempDir()
			privDir = gfile.Join(rootDir, "private")
			secret  = gfile.Join(privDir, "secret.txt")
		)
		t.AssertNil(gfile.Mkdir(privDir))
		t.AssertNil(gfile.PutContents(secret, "secret"))

		t.Assert(matchStaticDiskPath(rootDir, "/private/secret.txt"), true)
		t.Assert(matchStaticDiskPath(rootDir, "/PRIVATE/secret.txt"), false)
		t.Assert(matchStaticDiskPath(rootDir, "/private./secret.txt"), false)
		t.Assert(matchStaticDiskPath(rootDir, "/private /secret.txt"), false)
		t.Assert(matchStaticDiskPath(rootDir, "/private/secret.txt."), false)
		t.Assert(matchStaticDiskPath(rootDir, "/private/secret.txt "), false)
		t.Assert(matchStaticDiskPath(rootDir, "/priv*/secret.txt"), false)
		t.Assert(matchStaticDiskPath(rootDir, "/privat?/secret.txt"), false)
	})
}
