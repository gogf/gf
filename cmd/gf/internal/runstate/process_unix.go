// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build !windows

// This file configures Unix process groups and signal-based tree termination.

package runstate

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// configureProcess places each managed child in its own process group so
// termination also cleans up descendants spawned by the application.
func configureProcess(command *exec.Cmd) {
	if command.SysProcAttr == nil {
		command.SysProcAttr = &syscall.SysProcAttr{}
	}
	command.SysProcAttr.Setpgid = true
}

// gracefulStopProcess sends SIGTERM to the process group.
func gracefulStopProcess(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGTERM)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// forceStopProcess sends SIGKILL to the process group, falling back to the process itself.
func forceStopProcess(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if err == nil {
		return nil
	}
	// The PID may not be a process-group leader; in that case kill only the process.
	process, findErr := os.FindProcess(pid)
	if findErr != nil {
		return findErr
	}
	killErr := process.Kill()
	if killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
		return killErr
	}
	return nil
}
