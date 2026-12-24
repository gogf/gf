// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests internal root-confined template file reading helpers in gview.

package gview

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// Test_ReadFileUnderRoot verifies that readFileUnderRoot rejects outside paths and
// nonexistent root directories while reading valid in-root files.
func Test_ReadFileUnderRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx         = context.Background()
			baseDir     = t.TempDir()
			rootDir     = filepath.Join(baseDir, "root")
			insideFile  = filepath.Join(rootDir, "a.html")
			outsideFile = filepath.Join(baseDir, "outside.html")
		)
		t.AssertNil(os.MkdirAll(rootDir, 0o700))
		t.AssertNil(os.WriteFile(insideFile, []byte("ok"), 0o600))
		t.AssertNil(os.WriteFile(outsideFile, []byte("secret"), 0o600))

		content, err := readFileUnderRoot(ctx, rootDir, insideFile)
		t.AssertNil(err)
		t.Assert(content, "ok")

		// Outside path is rejected before opening.
		content, err = readFileUnderRoot(ctx, rootDir, outsideFile)
		t.AssertNE(err, nil)
		t.Assert(content, "")

		// Nonexistent root directory fails to open.
		content, err = readFileUnderRoot(ctx, filepath.Join(baseDir, "missing-root"), filepath.Join(baseDir, "missing-root", "a.html"))
		t.AssertNE(err, nil)
		t.Assert(content, "")
	})
}

// Test_RelativePathUnderRoot_And_EmptySearchPath verifies symlinked root resolution in
// relativePathUnderRoot and ensures empty/whitespace searchPaths entries are skipped
// rather than cleaned into the current working directory.
func Test_RelativePathUnderRoot_And_EmptySearchPath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			ctx         = context.Background()
			baseDir     = t.TempDir()
			realRoot    = filepath.Join(baseDir, "real-root")
			symlinkRoot = filepath.Join(baseDir, "link-root")
			insideFile  = filepath.Join(realRoot, "sub", "page.html")
			outsideFile = filepath.Join(baseDir, "outside.html")
		)
		t.AssertNil(os.MkdirAll(filepath.Dir(insideFile), 0o700))
		t.AssertNil(os.WriteFile(insideFile, []byte("ok"), 0o600))
		t.AssertNil(os.WriteFile(outsideFile, []byte("secret"), 0o600))

		relPath, ok := relativePathUnderRoot(realRoot, insideFile)
		t.Assert(ok, true)
		t.Assert(relPath, filepath.Join("sub", "page.html"))

		relPath, ok = relativePathUnderRoot(realRoot, outsideFile)
		t.Assert(ok, false)
		t.Assert(relPath, "")

		if symlinkErr := os.Symlink(realRoot, symlinkRoot); symlinkErr == nil {
			relPath, ok = relativePathUnderRoot(symlinkRoot, insideFile)
			t.Assert(ok, true)
			t.Assert(relPath, filepath.Join("sub", "page.html"))

			if realInsideFile, evalErr := filepath.EvalSymlinks(insideFile); evalErr == nil {
				relPath, ok = relativePathUnderRoot(symlinkRoot, realInsideFile)
				t.Assert(ok, true)
				t.Assert(relPath, filepath.Join("sub", "page.html"))
			}

			relPath, ok = relativePathUnderRoot(symlinkRoot, outsideFile)
			t.Assert(ok, false)
			t.Assert(relPath, "")
		}

		// Nonexistent root fails EvalSymlinks cleanly.
		relPath, ok = relativePathUnderRoot(filepath.Join(baseDir, "missing-root"), outsideFile)
		t.Assert(ok, false)
		t.Assert(relPath, "")

		// Empty or whitespace entries in searchPaths must never resolve to CWD (".").
		view := New()
		view.searchPaths.Clear()
		view.searchPaths.Append("")
		view.searchPaths.Append("   ")
		found, err := view.searchFile(ctx, "gview.go")
		t.AssertNE(err, nil)
		t.AssertNil(found)
	})
}
