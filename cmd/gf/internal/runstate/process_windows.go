// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build windows

// This file provides Windows process-tree termination helpers.

package runstate

import (
	"fmt"
	"os/exec"
	"strconv"
)

// configureProcess is a no-op on Windows; taskkill /T handles the process tree.
func configureProcess(_ *exec.Cmd) {}

// gracefulStopProcess stops the process tree using taskkill with tree mode.
func gracefulStopProcess(pid int) error {
	return taskkillProcess(pid)
}

// forceStopProcess stops the process tree using taskkill with tree mode.
func forceStopProcess(pid int) error {
	return taskkillProcess(pid)
}

// taskkillProcess terminates a process and all of its children.
func taskkillProcess(pid int) error {
	command := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	if err := command.Run(); err != nil {
		return fmt.Errorf("taskkill process %d: %w", pid, err)
	}
	return nil
}
