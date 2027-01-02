// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package runstate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

// isolateTempDir points temp-file based discovery and lock helpers at a test temp directory.
func isolateTempDir(t *gtest.T) string {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	return dir
}

func TestDiscovery_RoundTripAndRemoval(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		metadata := Discovery{
			Root:      root,
			Address:   "127.0.0.1:12345",
			Token:     "token",
			PID:       os.Getpid(),
			SessionID: "session-1",
			StartedAt: "2026-01-01T00:00:00Z",
		}
		t.AssertNil(WriteDiscovery(root, metadata))
		read, err := ReadDiscovery(root)
		t.AssertNil(err)
		t.AssertNE(read, nil)
		t.Assert(read.Root, CanonicalRoot(root))
		t.Assert(read.Address, metadata.Address)
		t.Assert(read.Token, metadata.Token)
		t.Assert(read.PID, metadata.PID)
		t.Assert(read.SessionID, metadata.SessionID)

		t.AssertNil(RemoveDiscovery(root, "other-session"))
		stillThere, err := ReadDiscovery(root)
		t.AssertNil(err)
		t.AssertNE(stillThere, nil)

		t.AssertNil(RemoveDiscovery(root, "session-1"))
		removed, err := ReadDiscovery(root)
		t.AssertNil(err)
		t.Assert(removed, nil)
		t.AssertNil(RemoveDiscovery(root, "session-1"))
	})
}

func TestDiscovery_ValidationAndErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		err := WriteDiscovery(root, Discovery{})
		t.AssertNE(err, nil)
		t.AssertNE(DiscoveryPath(root), "")

		missing, err := ReadDiscovery(root)
		t.AssertNil(err)
		t.Assert(missing, nil)

		encoded, err := json.Marshal(Discovery{Root: "/different/root", SessionID: "s"})
		t.AssertNil(err)
		t.AssertNil(os.WriteFile(DiscoveryPath(root), encoded, 0o600))
		_, err = ReadDiscovery(root)
		t.AssertNE(err, nil)

		t.AssertNil(os.WriteFile(DiscoveryPath(root), []byte("not-json"), 0o600))
		_, err = ReadDiscovery(root)
		t.AssertNE(err, nil)

		// A directory at the discovery path makes reading fail with a non-not-exist error.
		t.AssertNil(os.Remove(DiscoveryPath(root)))
		t.AssertNil(os.Mkdir(DiscoveryPath(root), 0o700))
		_, err = ReadDiscovery(root)
		t.AssertNE(err, nil)
	})
}

func TestDiscovery_WriteRenameFailure(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		target := DiscoveryPath(root)
		// A non-empty directory at the destination makes the publish rename fail.
		t.AssertNil(os.MkdirAll(filepath.Join(target, "child"), 0o700))
		err := WriteDiscovery(root, Discovery{
			Root:      root,
			Address:   "127.0.0.1:1",
			Token:     "token",
			SessionID: "session",
		})
		t.AssertNE(err, nil)
	})
}

func TestCanonicalRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := t.TempDir()
		link := filepath.Join(dir, "link")
		target := filepath.Join(dir, "target")
		t.AssertNil(os.MkdirAll(target, 0o755))
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symbolic link unsupported: %v", err)
		}
		resolvedTarget, err := filepath.EvalSymlinks(target)
		t.AssertNil(err)
		t.Assert(CanonicalRoot(link), resolvedTarget)
		t.Assert(CanonicalRoot(""), CanonicalRoot("."))
		t.AssertNE(CanonicalRoot(filepath.Join(dir, "missing")), "")
	})
}
