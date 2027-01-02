// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements workspace single-instance locking with OS advisory file locks.

package runstate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Lock is an exclusive single-instance lock for a workspace root.
type Lock struct {
	path      string     // path is the lock file path.
	sessionID string     // sessionID identifies the lock owner.
	file      *os.File   // file holds the OS-level advisory lock descriptor.
	mu        sync.Mutex // mu serializes release calls.
	released  bool       // released reports whether the lock has been released.
}

// LockPath returns the single-instance lock file path associated with a workspace root.
func LockPath(root string) string {
	canonicalRoot := CanonicalRoot(root)
	sum := sha256.Sum256([]byte(canonicalRoot))
	name := "gf-run-" + hex.EncodeToString(sum[:8]) + ".lock"
	return filepath.Join(os.TempDir(), name)
}

// AcquireLock acquires the single-instance lock for a workspace root.
// Ownership is enforced with an OS-level advisory file lock, so a crashed owner
// is released automatically by the kernel and stale lock cleanup has no unlink race.
func AcquireLock(root, sessionID string) (*Lock, error) {
	path := LockPath(root)
	owner := fmt.Sprintf("%d\n%s\n", os.Getpid(), sessionID)
	for attempt := 0; attempt < 4; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("open run lock file: %w", err)
		}
		locked, lockErr := tryLockFile(file)
		if lockErr != nil {
			closeErr := file.Close()
			return nil, combineLockErrors(fmt.Errorf("lock run lock file: %w", lockErr), closeErr)
		}
		if !locked {
			closeErr := file.Close()
			if closeErr != nil {
				return nil, fmt.Errorf("close run lock file: %w", closeErr)
			}
			existingPID, existingSession, readErr := readLockOwner(path)
			if readErr == nil && existingPID > 0 && processAlive(existingPID) {
				if existingSession == sessionID {
					return nil, fmt.Errorf("gf run session %q already holds the lock for workspace %q", sessionID, CanonicalRoot(root))
				}
				return nil, fmt.Errorf("another gf run instance is already running for workspace %q (pid %d)", CanonicalRoot(root), existingPID)
			}
			return nil, fmt.Errorf("another gf run instance is already running for workspace %q", CanonicalRoot(root))
		}
		matches, matchErr := lockFileMatchesPath(file, path)
		if matchErr != nil {
			unlockErr := unlockFile(file)
			closeErr := file.Close()
			return nil, combineLockErrors(fmt.Errorf("verify run lock file: %w", matchErr), unlockErr, closeErr)
		}
		if !matches {
			unlockErr := unlockFile(file)
			closeErr := file.Close()
			if err = combineLockErrors(unlockErr, closeErr); err != nil {
				return nil, err
			}
			continue
		}
		if err = writeLockOwner(file, owner); err != nil {
			unlockErr := unlockFile(file)
			closeErr := file.Close()
			return nil, combineLockErrors(fmt.Errorf("write run lock file: %w", err), unlockErr, closeErr)
		}
		return &Lock{path: path, sessionID: sessionID, file: file}, nil
	}
	return nil, fmt.Errorf("failed to acquire run lock for workspace %q", CanonicalRoot(root))
}

// writeLockOwner replaces the lock file owner record while holding the advisory lock.
func writeLockOwner(file *os.File, owner string) error {
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := file.WriteString(owner); err != nil {
		return err
	}
	return file.Sync()
}

// lockFileMatchesPath reports whether path still refers to the locked file descriptor.
func lockFileMatchesPath(file *os.File, path string) (bool, error) {
	fileInfo, err := file.Stat()
	if err != nil {
		return false, err
	}
	pathInfo, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return os.SameFile(fileInfo, pathInfo), nil
}

// combineLockErrors joins primary and secondary lock cleanup errors.
func combineLockErrors(primary error, secondary ...error) error {
	joined := make([]error, 0, len(secondary)+1)
	if primary != nil {
		joined = append(joined, primary)
	}
	for _, err := range secondary {
		if err != nil {
			joined = append(joined, err)
		}
	}
	return errors.Join(joined...)
}

// readLockOwner reads the PID and session identifier stored in a lock file.
func readLockOwner(path string) (int, string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return 0, "", err
	}
	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) == 0 {
		return 0, "", fmt.Errorf("empty run lock file")
	}
	pid, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || pid <= 0 {
		return 0, "", fmt.Errorf("invalid run lock owner")
	}
	sessionID := ""
	if len(lines) > 1 {
		sessionID = strings.TrimSpace(lines[1])
	}
	return pid, sessionID, nil
}

// Release removes the lock file when it still belongs to this owner and releases the OS lock.
func (l *Lock) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return nil
	}
	l.released = true
	if l.file == nil {
		return nil
	}
	var (
		removeErr error
		unlockErr error
		closeErr  error
		matchErr  error
	)
	removeAllowed := true
	if _, existingSession, err := readLockOwner(l.path); err == nil && existingSession != "" && existingSession != l.sessionID {
		removeAllowed = false
	}
	matches, err := lockFileMatchesPath(l.file, l.path)
	if err != nil {
		matchErr = err
		removeAllowed = false
	} else if !matches {
		removeAllowed = false
	}
	if removeAllowed {
		if err = os.Remove(l.path); err != nil && !os.IsNotExist(err) {
			removeErr = fmt.Errorf("remove run lock file: %w", err)
		}
	}
	if err = unlockFile(l.file); err != nil {
		unlockErr = fmt.Errorf("unlock run lock file: %w", err)
	}
	if err = l.file.Close(); err != nil {
		closeErr = fmt.Errorf("close run lock file: %w", err)
	}
	l.file = nil
	if matchErr != nil {
		matchErr = fmt.Errorf("verify run lock file: %w", matchErr)
	}
	return errors.Join(removeErr, matchErr, unlockErr, closeErr)
}
