// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package runstate

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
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

func TestLock_ConcurrentAcquirePublishesAtomically(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		isolateTempDir(t)
		root := t.TempDir()
		const contenders = 16
		var (
			wg        sync.WaitGroup
			lockMu    sync.Mutex
			start     = make(chan struct{})
			successes atomic.Int32
			locks     []*Lock
			errs      = make(chan error, contenders)
		)
		for index := 0; index < contenders; index++ {
			wg.Add(1)
			go func(sessionIndex int) {
				defer wg.Done()
				<-start
				lock, err := AcquireLock(root, fmt.Sprintf("session-%d", sessionIndex))
				if err != nil {
					errs <- err
					return
				}
				successes.Add(1)
				lockMu.Lock()
				locks = append(locks, lock)
				lockMu.Unlock()
			}(index)
		}
		close(start)
		wg.Wait()
		close(errs)
		t.Assert(successes.Load(), int32(1))
		for err := range errs {
			t.AssertNE(err, nil)
		}
		t.Assert(len(locks), 1)
		pid, session, err := readLockOwner(LockPath(root))
		t.AssertNil(err)
		t.Assert(pid, os.Getpid())
		t.AssertNE(session, "")
		t.AssertNil(locks[0].Release())
	})
}

func TestRemoveStaleLockMatchesOwner(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := t.TempDir()

		missing := dir + "/missing.lock"
		removed, err := removeStaleLock(missing, 0, "")
		t.AssertNil(err)
		t.Assert(removed, false)

		malformed := dir + "/malformed.lock"
		t.AssertNil(os.WriteFile(malformed, []byte("malformed\n"), 0o600))
		removed, err = removeStaleLock(malformed, 1234, "session")
		t.AssertNil(err)
		t.Assert(removed, false)

		removed, err = removeStaleLock(malformed, 0, "")
		t.AssertNil(err)
		t.Assert(removed, true)

		owned := dir + "/owned.lock"
		t.AssertNil(os.WriteFile(owned, []byte("1234\nsession\n"), 0o600))
		removed, err = removeStaleLock(owned, 1234, "other-session")
		t.AssertNil(err)
		t.Assert(removed, false)
		removed, err = removeStaleLock(owned, 1234, "session")
		t.AssertNil(err)
		t.Assert(removed, true)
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
