// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build !windows && !darwin

// Static disk path entry-name verification for case-sensitive Unix platforms.

package ghttp

// matchStaticDiskPath reports whether every client-supplied segment of relURI
// matches the on-disk entry name under rootPath. Case-sensitive Unix filesystems
// enforce exact names during lookup, so no additional check is required here.
func matchStaticDiskPath(_, _ string) bool {
	return true
}
