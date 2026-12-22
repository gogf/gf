// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package runstate

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestLock_AcquireAndRelease(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		first, err := AcquireLock(root, "session-1")
		t.AssertNil(err)
		t.AssertNE(LockPath(root), "")

		_, err = AcquireLock(root, "session-2")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "another gf run instance"), true)

		_, err = AcquireLock(root, "session-1")
		t.AssertNE(err, nil)
		t.Assert(strings.Contains(err.Error(), "already holds the lock"), true)

		t.AssertNil(first.Release())
		t.AssertNil(first.Release())

		second, err := AcquireLock(root, "session-2")
		t.AssertNil(err)
		t.AssertNil(second.Release())
		_, err = os.Stat(LockPath(root))
		t.Assert(os.IsNotExist(err), true)
	})
}

func TestLock_StaleAndMalformed(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		path := LockPath(root)
		t.AssertNil(os.WriteFile(path, []byte("2147483647\nold-session\n"), 0o600))
		lock, err := AcquireLock(root, "new-session")
		t.AssertNil(err)
		t.AssertNil(lock.Release())

		t.AssertNil(os.WriteFile(path, []byte("malformed\n"), 0o600))
		lock, err = AcquireLock(root, "new-session")
		t.AssertNil(err)
		t.AssertNil(lock.Release())

		t.AssertNil(os.WriteFile(path, []byte(""), 0o600))
		lock, err = AcquireLock(root, "new-session")
		t.AssertNil(err)
		// Simulate another owner replacing the lock file before this owner releases it.
		t.AssertNil(os.WriteFile(path, []byte("2147483647\nother\n"), 0o600))
		t.AssertNil(lock.Release())
		_, err = os.Stat(path)
		t.AssertNil(err)
		t.AssertNil(os.Remove(path))
	})
}

func TestLock_ReadOwnerErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := t.TempDir()
		missing := dir + "/missing.lock"
		_, _, err := readLockOwner(missing)
		t.AssertNE(err, nil)
		empty := dir + "/empty.lock"
		t.AssertNil(os.WriteFile(empty, []byte(""), 0o600))
		_, _, err = readLockOwner(empty)
		t.AssertNE(err, nil)
		invalid := dir + "/invalid.lock"
		t.AssertNil(os.WriteFile(invalid, []byte("not-a-pid\nsession\n"), 0o600))
		_, _, err = readLockOwner(invalid)
		t.AssertNE(err, nil)
	})
}

func TestProcessAlive(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(processAlive(os.Getpid()), true)
		t.Assert(processAlive(0), false)
		t.Assert(processAlive(-1), false)
		t.Assert(processAlive(2147483647), false)
	})
}
