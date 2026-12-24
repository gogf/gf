// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file checks template path confinement in gview against relative path traversal,
// CWD bypasses, escaping symbolic links, and DisableAbsolutePath strict confinement
// while verifying v2 backward compatibility for explicit external absolute paths.

package gview_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gview"
	"github.com/gogf/gf/v2/test/gtest"
)

// Test_SearchFile_PathConfinement verifies that View.Parse and {{include}} always block
// relative traversal and CWD bypasses, preserve v2 external absolute path compatibility by
// default, and strictly block external absolute paths when DisableAbsolutePath is enabled.
func Test_SearchFile_PathConfinement(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			baseDir      = t.TempDir()
			templatesDir = filepath.Join(baseDir, "templates")
			siblingDir   = filepath.Join(baseDir, "templates-evil")
			subDir       = filepath.Join(templatesDir, "sub")
			tryDir       = filepath.Join(templatesDir, "template")
			outsideFile  = filepath.Join(baseDir, "secret.html")
			siblingFile  = filepath.Join(siblingDir, "secret.html")
			insideFile   = filepath.Join(templatesDir, "index.html")
			subFile      = filepath.Join(subDir, "nested.html")
			tryFile      = filepath.Join(tryDir, "in_try.html")
			includeFile  = filepath.Join(templatesDir, "include_escape.html")
		)
		t.AssertNil(os.MkdirAll(subDir, 0o700))
		t.AssertNil(os.MkdirAll(tryDir, 0o700))
		t.AssertNil(os.MkdirAll(siblingDir, 0o700))
		t.AssertNil(os.WriteFile(outsideFile, []byte("OUTSIDE_SECRET"), 0o600))
		t.AssertNil(os.WriteFile(siblingFile, []byte("SIBLING_SECRET"), 0o600))
		t.AssertNil(os.WriteFile(insideFile, []byte("hello {{.name}}"), 0o600))
		t.AssertNil(os.WriteFile(subFile, []byte("nested {{.name}}"), 0o600))
		t.AssertNil(os.WriteFile(tryFile, []byte("try {{.name}}"), 0o600))
		t.AssertNil(os.WriteFile(includeFile, []byte(`{{include .target .}}`), 0o600))

		view := gview.New(templatesDir)

		// Relative traversal, CWD lookups, and directory targets are always rejected by default.
		for _, target := range []string{
			"../secret.html",
			"/../secret.html",
			"../templates-evil/secret.html",
			"sub/../../secret.html",
			"gview.go", // exists in package CWD, not in templatesDir
			".",
			"sub",
			templatesDir,
		} {
			res, err := view.Parse(context.Background(), target, g.Map{"name": "gf"})
			t.AssertNE(err, nil)
			t.Assert(res, "")
		}

		// {{include}} with relative traversal or CWD-only file must never leak outside files.
		for _, target := range []string{
			"../secret.html",
			"gview.go",
		} {
			res, err := view.Parse(context.Background(), "include_escape.html", g.Map{"target": target})
			t.AssertNil(err)
			t.Assert(strings.Contains(res, "OUTSIDE_SECRET"), false)
			t.Assert(strings.Contains(res, "package gview"), false)
			t.Assert(strings.Contains(res, "not found"), true)
		}

		// Deprecated v2 compatibility: external absolute paths still work when DisableAbsolutePath is false.
		res, err := view.Parse(context.Background(), outsideFile, g.Map{"name": "gf"})
		t.AssertNil(err)
		t.Assert(res, "OUTSIDE_SECRET")

		// Enabling DisableAbsolutePath immediately evicts cached external absolute paths
		// and rejects all external absolute paths for both Parse and {{include}}.
		view.SetDisableAbsolutePath(true)
		for _, target := range []string{
			outsideFile,
			siblingFile,
			filepath.Join(templatesDir, "..", "secret.html"),
		} {
			res, err = view.Parse(context.Background(), target, g.Map{"name": "gf"})
			t.AssertNE(err, nil)
			t.Assert(res, "")
		}
		for _, target := range []string{outsideFile, siblingFile} {
			res, err = view.Parse(context.Background(), "include_escape.html", g.Map{"target": target})
			t.AssertNil(err)
			t.Assert(strings.Contains(res, "OUTSIDE_SECRET"), false)
			t.Assert(strings.Contains(res, "SIBLING_SECRET"), false)
			t.Assert(strings.Contains(res, "not found"), true)
		}

		// Relative traversal must also not escape a tryFolder ("template/") into its parent.
		rootWithTry := filepath.Join(baseDir, "app")
		t.AssertNil(os.MkdirAll(filepath.Join(rootWithTry, "template"), 0o700))
		t.AssertNil(os.WriteFile(filepath.Join(rootWithTry, "config.yaml"), []byte("APP_SECRET"), 0o600))
		appView := gview.New(rootWithTry)
		res, err = appView.Parse(context.Background(), "../config.yaml")
		t.AssertNE(err, nil)
		t.Assert(res, "")

		// SetConfigWithMap also supports DisableAbsolutePath.
		cfgView := gview.New()
		t.AssertNil(cfgView.SetConfigWithMap(g.Map{
			"Path":                templatesDir,
			"DisableAbsolutePath": true,
		}))
		res, err = cfgView.Parse(context.Background(), outsideFile)
		t.AssertNE(err, nil)
		t.Assert(res, "")

		// Legitimate relative paths, leading-slash paths, tryFolder files, and absolute paths
		// strictly inside searchPaths continue to work even when DisableAbsolutePath is true.
		res, err = view.Parse(context.Background(), "index.html", g.Map{"name": "gf"})
		t.AssertNil(err)
		t.Assert(res, "hello gf")

		res, err = view.Parse(context.Background(), "/index.html", g.Map{"name": "gf"})
		t.AssertNil(err)
		t.Assert(res, "hello gf")

		res, err = view.Parse(context.Background(), "sub/nested.html", g.Map{"name": "gf"})
		t.AssertNil(err)
		t.Assert(res, "nested gf")

		res, err = view.Parse(context.Background(), "in_try.html", g.Map{"name": "gf"})
		t.AssertNil(err)
		t.Assert(res, "try gf")

		res, err = view.Parse(context.Background(), insideFile, g.Map{"name": "gf"})
		t.AssertNil(err)
		t.Assert(res, "hello gf")

		// Real-path resolution on symlinked root directories across all platforms.
		symlinkTemplatesDir := filepath.Join(baseDir, "templates-symlink")
		if symlinkErr := os.Symlink(templatesDir, symlinkTemplatesDir); symlinkErr == nil {
			symlinkView := gview.New(symlinkTemplatesDir)
			symlinkView.SetDisableAbsolutePath(true)
			res, err = symlinkView.Parse(context.Background(), insideFile, g.Map{"name": "gf"})
			t.AssertNil(err)
			t.Assert(res, "hello gf")
		}
		if realInsideFile, evalErr := filepath.EvalSymlinks(insideFile); evalErr == nil && realInsideFile != insideFile {
			res, err = view.Parse(context.Background(), realInsideFile, g.Map{"name": "gf"})
			t.AssertNil(err)
			t.Assert(res, "hello gf")
		}
	})
}

// Test_SearchFile_SymlinkEscapeBlocked verifies that symbolic links pointing outside
// view.searchPaths cannot be loaded directly or via sibling template scanning.
func Test_SearchFile_SymlinkEscapeBlocked(t *testing.T) {
	var (
		baseDir      = t.TempDir()
		templatesDir = filepath.Join(baseDir, "templates")
		outsideFile  = filepath.Join(baseDir, "outside.html")
		insideFile   = filepath.Join(templatesDir, "inside.html")
		escapeRel    = filepath.Join(templatesDir, "escape_rel.html")
		escapeAbs    = filepath.Join(templatesDir, "escape_abs.html")
		safeLink     = filepath.Join(templatesDir, "safe_link.html")
	)
	gtest.AssertNil(os.MkdirAll(templatesDir, 0o700))
	gtest.AssertNil(os.WriteFile(outsideFile, []byte("SYMLINK_SECRET"), 0o600))
	gtest.AssertNil(os.WriteFile(insideFile, []byte("inside {{.name}}"), 0o600))

	if err := os.Symlink(filepath.Join("..", "outside.html"), escapeRel); err != nil {
		t.Skipf("symlinks not supported in test environment: %v", err)
	}
	gtest.AssertNil(os.Symlink(outsideFile, escapeAbs))
	gtest.AssertNil(os.Symlink("inside.html", safeLink))

	gtest.C(t, func(t *gtest.T) {
		view := gview.New(templatesDir)

		// Even with DisableAbsolutePath at its default false, passing an escaping symlink's
		// absolute path must still be blocked by os.OpenRoot in readFileUnderRoot.
		for _, name := range []string{"escape_rel.html", "escape_abs.html", escapeRel} {
			res, err := view.Parse(context.Background(), name, g.Map{"name": "gf"})
			t.AssertNE(err, nil)
			t.Assert(res, "")
		}

		view.SetDisableAbsolutePath(true)

		// Direct Parse of escaping symlinks must fail when DisableAbsolutePath is true.
		for _, name := range []string{"escape_rel.html", "escape_abs.html", escapeRel, escapeAbs} {
			res, err := view.Parse(context.Background(), name, g.Map{"name": "gf"})
			t.AssertNE(err, nil)
			t.Assert(res, "")
		}

		// Orphan parsing of an intra-root relative symlink succeeds without reading outside files.
		res, err := view.ParseWithOptions(context.Background(), gview.Options{
			File:   "safe_link.html",
			Orphan: true,
			Params: g.Map{"name": "gf"},
		})
		t.AssertNil(err)
		t.Assert(res, "inside gf")

		// Sibling template scanning in getTemplate must refuse to read escaping symlinks.
		res, err = view.Parse(context.Background(), "inside.html", g.Map{"name": "gf"})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(res, "SYMLINK_SECRET"), false)

		// AutoEncode mode also refuses escaping symlinks during sibling template scanning.
		view.SetAutoEncode(true)
		res, err = view.Parse(context.Background(), "inside.html", g.Map{"name": "gf"})
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(res, "SYMLINK_SECRET"), false)
	})
}
