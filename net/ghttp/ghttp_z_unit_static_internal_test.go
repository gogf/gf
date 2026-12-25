// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package ghttp

import (
	"context"
	"io/fs"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
)

type testStaticFileInfo struct {
	name  string
	isDir bool
}

func (f testStaticFileInfo) Name() string       { return f.name }
func (f testStaticFileInfo) Size() int64        { return 0 }
func (f testStaticFileInfo) Mode() fs.FileMode  { return 0 }
func (f testStaticFileInfo) ModTime() time.Time { return time.Time{} }
func (f testStaticFileInfo) IsDir() bool        { return f.isDir }
func (f testStaticFileInfo) Sys() any           { return nil }

func Test_CompareStaticFiles(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dirA := testStaticFileInfo{name: "a", isDir: true}
		dirB := testStaticFileInfo{name: "b", isDir: true}
		fileA := testStaticFileInfo{name: "a"}
		fileB := testStaticFileInfo{name: "b"}

		t.Assert(compareStaticFiles(dirA, fileA) < 0, true)
		t.Assert(compareStaticFiles(fileA, dirA) > 0, true)
		t.Assert(compareStaticFiles(dirA, dirB) < 0, true)
		t.Assert(compareStaticFiles(fileB, fileA) > 0, true)
		t.Assert(compareStaticFiles(fileA, fileA), 0)
	})
}

func Test_OpenStaticFile_MissingRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		rootPath := gfile.Join(t.TempDir(), "missing")
		file, err := openStaticFile(context.Background(), &staticFile{
			RootPath: rootPath,
			Path:     gfile.Join(rootPath, "file.txt"),
		})
		t.AssertNil(file)
		t.AssertNE(err, nil)
	})
}

func Test_IsValidStaticRequestPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, tc := range []struct {
			urlPath string
			rawPath string
			want    bool
		}{
			{"/", "", true},
			{"/index.html", "", true},
			{"/private/secret.txt", "", true},
			{"/private/.well-known/a..b.txt", "", true},
			{"/private/secret.txt", "/%70rivate/secret.txt", true},
			{"/private/中文G146(1)-icon.txt", "/private/%E4%B8%AD%E6%96%87G146%281%29-icon.txt", true},
			{"", "", false},
			{"private/secret.txt", "", false},
			{"/private\\secret.txt", "", false},
			{"/\\private\\secret.txt", "/%5Cprivate%5Csecret.txt", false},
			{"/./private/secret.txt", "", false},
			{"/a/../private/secret.txt", "", false},
			{"/private/./secret.txt", "", false},
			{"/private/.", "", false},
			{"/private/..", "", false},
			{"//private/secret.txt", "", false},
			{"/private//secret.txt", "", false},
			{"/private/secret.txt", "/private%2Fsecret.txt", false},
			{"/private/secret.txt", "/private%2fsecret.txt", false},
			{"/private/secret.txt", "/%2Fprivate/secret.txt", false},
		} {
			t.Assert(isValidStaticRequestPath(tc.urlPath, tc.rawPath), tc.want)
		}
	})
}

func Test_MatchStaticDiskPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			rootDir = t.TempDir()
			privDir = gfile.Join(rootDir, "private")
			secret  = gfile.Join(privDir, "secret.txt")
		)
		t.AssertNil(gfile.Mkdir(privDir))
		t.AssertNil(gfile.PutContents(secret, "secret"))

		t.Assert(matchStaticDiskPath(rootDir, ""), true)
		t.Assert(matchStaticDiskPath(rootDir, "/"), true)
		t.Assert(matchStaticDiskPath(rootDir, "/private"), true)
		t.Assert(matchStaticDiskPath(rootDir, "/private/secret.txt"), true)

		if err := os.Symlink("secret.txt", gfile.Join(privDir, "alias.txt")); err == nil {
			t.Assert(matchStaticDiskPath(rootDir, "/private/alias.txt"), true)
			if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
				t.Assert(matchStaticDiskPath(rootDir, "/private/ALIAS.TXT"), false)
			}
		}
		if err := os.Symlink(privDir, gfile.Join(rootDir, "linkdir")); err == nil {
			t.Assert(matchStaticDiskPath(rootDir, "/linkdir/secret.txt"), true)
			if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
				t.Assert(matchStaticDiskPath(rootDir, "/LINKDIR/secret.txt"), false)
			}
		}

		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
			t.Assert(matchStaticDiskPath(rootDir, "/PRIVATE"), false)
			t.Assert(matchStaticDiskPath(rootDir, "/PRIVATE/secret.txt"), false)
			t.Assert(matchStaticDiskPath(rootDir, "/private/SECRET.TXT"), false)
			t.Assert(matchStaticDiskPath(rootDir, "/missing/secret.txt"), false)
		}
	})
}
