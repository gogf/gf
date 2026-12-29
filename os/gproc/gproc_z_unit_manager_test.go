// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gproc_test

import (
	"os"
	"testing"

	"github.com/gogf/gf/v2/os/gproc"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_Manager(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			manager = gproc.NewManager()
			pid     = os.Getpid()
		)
		manager.AddProcess(pid)
		t.Assert(manager.Size(), 1)
		t.Assert(manager.GetProcess(pid) != nil, true)
		t.Assert(manager.Pids(), []int{pid})
		processes := manager.Processes()
		t.Assert(len(processes), 1)
		t.Assert(processes[0].Process.Pid, pid)

		manager.RemoveProcess(pid)
		t.Assert(manager.Size(), 0)
		t.Assert(manager.GetProcess(pid), nil)
	})
}
