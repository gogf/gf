// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestWorkspace_Resolve(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		outside := t.TempDir()
		subDir := filepath.Join(root, "sub")
		t.AssertNil(os.Mkdir(subDir, 0o755))
		filePath := filepath.Join(root, "file.txt")
		t.AssertNil(os.WriteFile(filePath, []byte("data"), 0o644))
		linkPath := filepath.Join(root, "escape")
		t.AssertNil(os.Symlink(outside, linkPath))

		workspace, err := newWorkspace(root)
		t.AssertNil(err)
		resolved, err := workspace.resolve("")
		t.AssertNil(err)
		t.Assert(resolved, root)

		resolved, err = workspace.resolve("sub")
		t.AssertNil(err)
		t.Assert(resolved, subDir)

		resolved, err = workspace.resolve(subDir)
		t.AssertNil(err)
		t.Assert(resolved, subDir)

		relativeOutside, err := filepath.Rel(root, outside)
		t.AssertNil(err)
		_, err = workspace.resolve(relativeOutside)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		_, err = workspace.resolve(outside)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		_, err = workspace.resolve("escape")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		_, err = workspace.resolve("missing")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "does not exist"), true)

		_, err = workspace.resolve("file.txt")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "not a directory"), true)
	})
}

func TestWorkspace_DefaultDirInsideRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalDir, err := os.Getwd()
		t.AssertNil(err)
		t.Cleanup(func() {
			t.AssertNil(os.Chdir(originalDir))
		})
		root := t.TempDir()
		t.AssertNil(os.Chdir(root))

		workspace, err := newWorkspace(root)
		t.AssertNil(err)
		resolved, err := os.Getwd()
		t.AssertNil(err)
		expected, err := filepath.EvalSymlinks(resolved)
		t.AssertNil(err)
		t.Assert(workspace.defaultDir, expected)
	})
}

func TestNewWorkspace_Errors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		filePath := filepath.Join(root, "file.txt")
		t.AssertNil(os.WriteFile(filePath, []byte("data"), 0o644))

		_, err := newWorkspace(filepath.Join(root, "missing"))
		t.AssertNE(err, nil)
		_, err = newWorkspace(filePath)
		t.AssertNE(err, nil)
	})
}
