// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT License was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tests the parent process notifying logic of the graceful reload feature.

package ghttp

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func Test_shouldNotifyParentProcess(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originGracefulEnabled := gracefulEnabled
		defer func() {
			gracefulEnabled = originGracefulEnabled
		}()

		// A plain child process, eg: started by command "gf run", should not notify its parent.
		t.Setenv("GPROC_PPID", "123456")
		gracefulEnabled = false
		t.Assert(shouldNotifyParentProcess(), false)

		// A child process forked by the graceful reload feature should notify its parent.
		gracefulEnabled = true
		t.Assert(shouldNotifyParentProcess(), true)

		// A top-level process has no parent process to notify.
		t.Setenv("GPROC_PPID", "")
		t.Assert(shouldNotifyParentProcess(), false)
	})
}
