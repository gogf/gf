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
	for attempt := 0; attempt < 2; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			owner := fmt.Sprintf("%d\n%s\n", os.Getpid(), sessionID)
			if _, writeErr := file.WriteString(owner); writeErr != nil {
				closeErr := file.Close()
				removeErr := os.Remove(path)
				if closeErr != nil || removeErr != nil {
					return nil, fmt.Errorf("write run lock file: %v (close: %v, remove: %v)", writeErr, closeErr, removeErr)
				}
				return nil, fmt.Errorf("write run lock file: %w", writeErr)
			}
			if err = file.Close(); err != nil {
				if removeErr := os.Remove(path); removeErr != nil {
					return nil, fmt.Errorf("close run lock file: %v (remove: %v)", err, removeErr)
				}
				return nil, fmt.Errorf("close run lock file: %w", err)
			}
			return &Lock{path: path, sessionID: sessionID}, nil
		}
		if !os.IsExist(err) {
			return nil, fmt.Errorf("create run lock file: %w", err)
		}
		existingPID, existingSession, readErr := readLockOwner(path)
		if readErr != nil && !os.IsNotExist(readErr) {
			// An unreadable or malformed lock file is treated as stale.
			if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
				return nil, fmt.Errorf("remove stale run lock file: %w", removeErr)
			}
			continue
		}
		if existingPID > 0 && processAlive(existingPID) {
			if existingSession == sessionID {
				return nil, fmt.Errorf("gf run session %q already holds the lock for workspace %q", sessionID, CanonicalRoot(root))
			}
			return nil, fmt.Errorf("another gf run instance is already running for workspace %q (pid %d)", CanonicalRoot(root), existingPID)
		}
		if removeErr := os.Remove(path); removeErr != nil && !os.IsNotExist(removeErr) {
			return nil, fmt.Errorf("remove stale run lock file: %w", removeErr)
		}
	}
	return nil, fmt.Errorf("failed to acquire run lock for workspace %q", CanonicalRoot(root))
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
