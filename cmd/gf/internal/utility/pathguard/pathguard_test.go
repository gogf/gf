// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package pathguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestValidatePath(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		resolvedRoot, err := filepath.EvalSymlinks(root)
		t.AssertNil(err)
		t.Setenv(EnvAllowedRoot, root)

		t.Assert(AllowedRoot(), resolvedRoot)
		t.AssertNil(ValidatePath(filepath.Join(root, "new", "file.go")))
		t.AssertNil(ValidatePath(filepath.Join(root, "existing.go")))

		err = ValidatePath(filepath.Join(root, "..", "outside.go"))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		err = ValidatePath(filepath.Join(root, "a", "..", "..", "outside.go"))
		t.AssertNE(err, nil)

		err = ValidatePath("/etc/passwd")
		t.AssertNE(err, nil)

		outside := t.TempDir()
		link := filepath.Join(root, "escape")
		t.AssertNil(os.Symlink(outside, link))
		err = ValidatePath(filepath.Join(link, "file.go"))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		t.Setenv(EnvAllowedRoot, "")
		t.Assert(AllowedRoot(), "")
		t.AssertNil(ValidatePath("/etc/passwd"))
	})
}

func TestValidateAndWriteThroughSymlinkedRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		realRoot := t.TempDir()
		linkParent := t.TempDir()
		rootLink := filepath.Join(linkParent, "root")
		t.AssertNil(os.Symlink(realRoot, rootLink))
		t.Setenv(EnvAllowedRoot, rootLink)
		t.Setenv(EnvDryRun, "")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, "")

		path := filepath.Join(rootLink, "nested", "file.go")
		t.AssertNil(ValidatePath(path))
		t.AssertNil(WriteFile(path, "content"))
		content, err := os.ReadFile(filepath.Join(realRoot, "nested", "file.go"))
		t.AssertNil(err)
		t.Assert(string(content), "content")
	})
}

func TestValidatePathRejectsDanglingSymlink(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "missing.txt")
		link := filepath.Join(root, "dangling")
		t.AssertNil(os.Symlink(outside, link))
		t.Setenv(EnvAllowedRoot, root)
		t.Setenv(EnvDryRun, "")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, "")

		t.AssertNE(ValidatePath(link), nil)
		t.AssertNE(ValidatePath(filepath.Join(link, "child.txt")), nil)
		t.AssertNE(WriteFile(filepath.Join(link, "child.txt"), "x"), nil)
		_, statErr := os.Stat(outside)
		t.Assert(os.IsNotExist(statErr), true)
	})
}

func TestValidatePathList(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		t.Setenv(EnvAllowedRoot, root)
		t.Setenv(EnvDryRun, "")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, "")

		t.AssertNil(ValidatePathList(""))
		t.AssertNil(ValidatePathList(" , "))
		t.AssertNil(ValidatePathList(filepath.Join(root, "a") + ", " + filepath.Join(root, "b") + " "))
		err := ValidatePathList(filepath.Join(root, "a") + "," + filepath.Join(root, "..", "outside"))
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "outside the allowed root"), true)

		src := filepath.Join(root, "src file")
		t.AssertNil(os.MkdirAll(src, 0o755))
		t.AssertNil(ValidatePathList(src + "," + filepath.Join(root, "second")))
	})
}

func TestWriteFile_Safeguards(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		t.Setenv(EnvAllowedRoot, root)
		t.Setenv(EnvDryRun, "")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, "")

		path := filepath.Join(root, "main.go")
		t.AssertNil(WriteFile(path, "first"))
		content, err := os.ReadFile(path)
		t.AssertNil(err)
		t.Assert(string(content), "first")

		// Identical content is a no-op and does not require overwrite consent.
		t.AssertNil(WriteFile(path, "first"))

		err = WriteFile(path, "second")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "pass overwrite=true"), true)
		content, err = os.ReadFile(path)
		t.AssertNil(err)
		t.Assert(string(content), "first")

		t.Setenv(EnvAllowOverwrite, "1")
		t.Assert(OverwriteAllowed(), true)
		t.AssertNil(WriteFile(path, "second"))
		content, err = os.ReadFile(path)
		t.AssertNil(err)
		t.Assert(string(content), "second")

		err = ValidatePath(filepath.Join(root, "..", "escape.go"))
		t.AssertNE(err, nil)
		err = WriteFile(filepath.Join(root, "..", "escape.go"), "x")
		t.AssertNE(err, nil)

		directory := filepath.Join(root, "dir")
		t.AssertNil(os.MkdirAll(directory, 0o755))
		err = WriteFile(directory, "x")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "is a directory"), true)
	})

	gtest.C(t, func(t *gtest.T) {
		// Direct CLI runs without a configured root keep the legacy overwrite behavior.
		root := t.TempDir()
		t.Setenv(EnvAllowedRoot, "")
		t.Setenv(EnvDryRun, "")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, "")
		path := filepath.Join(root, "main.go")
		t.AssertNil(WriteFile(path, "first"))
		t.AssertNil(WriteFile(path, "second"))
		content, err := os.ReadFile(path)
		t.AssertNil(err)
		t.Assert(string(content), "second")
	})
}

func TestWriteFile_DryRunAndPlan(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		planFile := filepath.Join(t.TempDir(), "plan.jsonl")
		t.Setenv(EnvAllowedRoot, root)
		t.Setenv(EnvDryRun, "1")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, planFile)
		t.Assert(DryRunActive(), true)

		created := filepath.Join(root, "new.go")
		t.AssertNil(WriteFile(created, "content"))
		_, err := os.Stat(created)
		t.Assert(os.IsNotExist(err), true)

		existing := filepath.Join(root, "existing.go")
		t.AssertNil(os.WriteFile(existing, []byte("old"), 0o644))
		t.AssertNil(WriteFile(existing, "new"))
		content, err := os.ReadFile(existing)
		t.AssertNil(err)
		t.Assert(string(content), "old")
		t.AssertNil(WriteFile(existing, "old"))

		t.AssertNil(WriteFileAppend(created, "append"))
		t.AssertNil(WriteFileAppend(existing, "append"))
		t.AssertNil(RemoveFile(existing))
		t.AssertNil(RemoveFile(filepath.Join(root, "missing.go")))
		content, err = os.ReadFile(existing)
		t.AssertNil(err)
		t.Assert(string(content), "old")

		entries, err := ReadPlanFile(planFile)
		t.AssertNil(err)
		t.Assert(len(entries), 5)
		t.Assert(entries[0], PlanEntry{Path: "new.go", Action: ActionCreate})
		t.Assert(entries[1], PlanEntry{Path: "existing.go", Action: ActionOverwrite})
		t.Assert(entries[2], PlanEntry{Path: "new.go", Action: ActionCreate})
		t.Assert(entries[3], PlanEntry{Path: "existing.go", Action: ActionAppend})
		t.Assert(entries[4], PlanEntry{Path: "existing.go", Action: ActionDelete})
	})
}

func TestWriteFileAppend_AndRemove(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		planFile := filepath.Join(t.TempDir(), "plan.jsonl")
		t.Setenv(EnvAllowedRoot, root)
		t.Setenv(EnvDryRun, "")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, planFile)

		path := filepath.Join(root, "append.txt")
		t.AssertNil(WriteFileAppend(path, "a"))
		t.AssertNil(WriteFileAppend(path, "b"))
		content, err := os.ReadFile(path)
		t.AssertNil(err)
		t.Assert(string(content), "ab")

		existing := filepath.Join(root, "existing.txt")
		t.AssertNil(os.WriteFile(existing, []byte("x"), 0o644))
		t.AssertNil(WriteFileAppend(existing, "y"))
		content, err = os.ReadFile(existing)
		t.AssertNil(err)
		t.Assert(string(content), "xy")

		t.AssertNil(RemoveFile(existing))
		_, err = os.Stat(existing)
		t.Assert(os.IsNotExist(err), true)

		err = RemoveFile(filepath.Join(root, "..", "outside.txt"))
		t.AssertNE(err, nil)

		entries, err := ReadPlanFile(planFile)
		t.AssertNil(err)
		t.Assert(len(entries), 4)
		t.Assert(entries[0].Action, ActionCreate)
		t.Assert(entries[1].Action, ActionAppend)
		t.Assert(entries[2].Action, ActionAppend)
		t.Assert(entries[3].Action, ActionDelete)
	})
}

func TestReadPlanFile_Errors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		entries, err := ReadPlanFile(filepath.Join(t.TempDir(), "missing.jsonl"))
		t.AssertNil(err)
		t.Assert(len(entries), 0)

		invalid := filepath.Join(t.TempDir(), "invalid.jsonl")
		t.AssertNil(os.WriteFile(invalid, []byte("not-json\n"), 0o644))
		_, err = ReadPlanFile(invalid)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "decode write plan entry"), true)
	})
}

func TestRecordPlan_Errors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		t.Setenv(EnvAllowedRoot, root)
		t.Setenv(EnvPlanFile, filepath.Join(root, "missing-dir", "plan.jsonl"))
		err := RecordPlan(filepath.Join(root, "file.go"), ActionCreate)
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "open write plan file"), true)
	})
}

func TestRootedMutationsRejectSymlinkEscape(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		root := t.TempDir()
		outside := t.TempDir()
		t.Setenv(EnvAllowedRoot, root)
		t.Setenv(EnvDryRun, "")
		t.Setenv(EnvAllowOverwrite, "")
		t.Setenv(EnvPlanFile, "")

		t.AssertNil(os.WriteFile(filepath.Join(outside, "victim.txt"), []byte("safe"), 0o644))
		link := filepath.Join(root, "escape")
		t.AssertNil(os.Symlink(outside, link))

		rootHandle, err := os.OpenRoot(root)
		t.AssertNil(err)
		defer func() {
			t.AssertNil(rootHandle.Close())
		}()
		// Even if validation is bypassed, rooted writes cannot follow the symlink outside root.
		err = writeBytesInRoot(rootHandle, filepath.Join(link, "new.txt"), "escape/new.txt", []byte("x"))
		t.AssertNE(err, nil)
		_, statErr := os.Stat(filepath.Join(outside, "new.txt"))
		t.Assert(os.IsNotExist(statErr), true)
		err = rootHandle.Remove("escape/victim.txt")
		t.AssertNE(err, nil)
		content, readErr := os.ReadFile(filepath.Join(outside, "victim.txt"))
		t.AssertNil(readErr)
		t.Assert(string(content), "safe")

		// Rooted writes still create missing parent directories inside the root.
		t.AssertNil(WriteFile(filepath.Join(root, "nested", "dir", "file.go"), "content"))
		content, err = os.ReadFile(filepath.Join(root, "nested", "dir", "file.go"))
		t.AssertNil(err)
		t.Assert(string(content), "content")
	})
}

func TestHelpers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Setenv(EnvAllowedRoot, "")
		t.Setenv(EnvDryRun, "1")
		t.Assert(DryRunActive(), true)
		t.Setenv(EnvDryRun, "0")
		t.Assert(DryRunActive(), false)
		t.Setenv(EnvAllowOverwrite, "1")
		t.Assert(OverwriteAllowed(), true)

		t.Assert(withinRoot("/tmp/root", "/tmp/root"), true)
		t.Assert(withinRoot("/tmp/root", "/tmp/root/a/b"), true)
		t.Assert(withinRoot("/tmp/root", "/tmp/rooted"), false)
		t.Assert(withinRoot("/tmp/root", "/tmp/root/.."), false)
		t.Assert(withinRoot("/tmp/root", "/tmp/other"), false)

		root := t.TempDir()
		t.Setenv(EnvAllowedRoot, root)
		t.Assert(displayPath(filepath.Join(root, "a", "b.go")), "a/b.go")
		t.Assert(displayPath("/etc/passwd"), "/etc/passwd")
	})
}
