// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package runstate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
func AcquireLock(root, sessionID string) (*Lock, error) {
	path := LockPath(root)
	owner := fmt.Sprintf("%d\n%s\n", os.Getpid(), sessionID)
	for attempt := 0; attempt < 2; attempt++ {
		acquired, err := publishLockFile(path, owner)
		if err != nil {
			return nil, err
		}
		if acquired {
			return &Lock{path: path, sessionID: sessionID}, nil
		}
		existingPID, existingSession, readErr := readLockOwner(path)
		if os.IsNotExist(readErr) {
			continue
		}
		if readErr != nil {
			// An unreadable or malformed lock file is treated as stale.
			if _, removeErr := removeStaleLock(path, 0, ""); removeErr != nil {
				return nil, removeErr
			}
			continue
		}
		if existingPID > 0 && processAlive(existingPID) {
			if existingSession == sessionID {
				return nil, fmt.Errorf("gf run session %q already holds the lock for workspace %q", sessionID, CanonicalRoot(root))
			}
			return nil, fmt.Errorf("another gf run instance is already running for workspace %q (pid %d)", CanonicalRoot(root), existingPID)
		}
		removed, removeErr := removeStaleLock(path, existingPID, existingSession)
		if removeErr != nil {
			return nil, removeErr
		}
		if !removed {
			continue
		}
	}
	return nil, fmt.Errorf("failed to acquire run lock for workspace %q", CanonicalRoot(root))
}

// publishLockFile atomically publishes a fully written lock file using a temporary
// file and a hard link, so concurrent readers never observe an empty or partially
// written owner record.
func publishLockFile(path, owner string) (bool, error) {
	tempFile, err := os.CreateTemp(filepath.Dir(path), ".gf-run-lock-*")
	if err != nil {
		return false, fmt.Errorf("create temporary run lock file: %w", err)
	}
	tempPath := tempFile.Name()
	if _, err = tempFile.WriteString(owner); err != nil {
		closeErr := tempFile.Close()
		cleanupErr := cleanupTempLockFile(tempPath)
		return false, combineLockErrors(fmt.Errorf("write run lock file: %w", err), closeErr, cleanupErr)
	}
	if err = tempFile.Close(); err != nil {
		cleanupErr := cleanupTempLockFile(tempPath)
		return false, combineLockErrors(fmt.Errorf("close run lock file: %w", err), nil, cleanupErr)
	}
	linkErr := os.Link(tempPath, path)
	cleanupErr := cleanupTempLockFile(tempPath)
	if linkErr == nil {
		if cleanupErr != nil {
			rollbackErr := cleanupTempLockFile(path)
			return false, combineLockErrors(fmt.Errorf("remove temporary run lock file: %w", cleanupErr), nil, rollbackErr)
		}
		return true, nil
	}
	if cleanupErr != nil {
		return false, combineLockErrors(fmt.Errorf("publish run lock file: %w", linkErr), nil, cleanupErr)
	}
	if os.IsExist(linkErr) {
		return false, nil
	}
	return false, fmt.Errorf("publish run lock file: %w", linkErr)
}

// cleanupTempLockFile removes a temporary or rollback lock file, treating a missing file as success.
func cleanupTempLockFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// combineLockErrors attaches close and cleanup failures to the primary lock error.
func combineLockErrors(primary error, closeErr, cleanupErr error) error {
	if closeErr != nil {
		primary = fmt.Errorf("%w (close: %v)", primary, closeErr)
	}
	if cleanupErr != nil {
		primary = fmt.Errorf("%w (cleanup: %v)", primary, cleanupErr)
	}
	return primary
}

// removeStaleLock removes a stale lock file only if its owner record still matches
// the expected PID and session, avoiding deletion of a lock freshly published by
// another process between the read and the removal. Passing a zero PID targets
// malformed or unreadable lock files.
func removeStaleLock(path string, expectedPID int, expectedSession string) (bool, error) {
	currentPID, currentSession, err := readLockOwner(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		if expectedPID != 0 {
			// The file changed into a malformed record; leave the next attempt to inspect it.
			return false, nil
		}
	} else if currentPID != expectedPID || currentSession != expectedSession {
		return false, nil
	}
	if err = os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("remove stale run lock file: %w", err)
	}
	return true, nil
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

// Release removes the lock file when it still belongs to this owner.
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
	_, existingSession, err := readLockOwner(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return nil
	}
	if existingSession != "" && existingSession != l.sessionID {
		return nil
	}
	if err = os.Remove(l.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove run lock file: %w", err)
	}
	return nil
}
