// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build windows

// This file provides Windows process liveness checks and advisory file locking.

package runstate

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	// lockfileExclusiveLock requests an exclusive Windows file lock.
	lockfileExclusiveLock = 0x00000002
	// lockfileFailImmediately makes failed lock attempts return immediately.
	lockfileFailImmediately = 0x00000001
	// errorLockViolation is returned when another handle holds the lock.
	errorLockViolation = syscall.Errno(33)
)

// processAlive reports whether a process with the given PID currently exists.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	const processQueryLimitedInformation = 0x1000
	handle, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return false
	}
	if closeErr := syscall.CloseHandle(handle); closeErr != nil {
		return false
	}
	return true
}

// ProcessAlive reports whether a process with the given PID currently exists.
func ProcessAlive(pid int) bool {
	return processAlive(pid)
}

// tryLockFile acquires a non-blocking exclusive lock on the file.
func tryLockFile(file *os.File) (bool, error) {
	var overlapped windows.Overlapped
	err := windows.LockFileEx(
		windows.Handle(file.Fd()),
		lockfileExclusiveLock|lockfileFailImmediately,
		0,
		1,
		0,
		&overlapped,
	)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, errorLockViolation) {
		return false, nil
	}
	return false, err
}

// unlockFile releases the exclusive lock held on the file.
func unlockFile(file *os.File) error {
	var overlapped windows.Overlapped
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &overlapped)
}
