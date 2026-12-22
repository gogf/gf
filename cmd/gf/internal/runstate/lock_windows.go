// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build windows

package runstate

import "syscall"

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
