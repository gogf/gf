// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build windows

// Static disk path entry-name verification on Windows filesystems.

package ghttp

import (
	"path/filepath"
	"strings"
	"syscall"
)

// matchStaticDiskPath verifies that every client-supplied segment of relURI
// matches the exact on-disk entry name under rootPath on Windows, preventing
// case-insensitive lookups, trailing dots or spaces, and 8.3 short names from
// bypassing case-sensitive HTTP hooks.
func matchStaticDiskPath(rootPath, relURI string) bool {
	relPath := strings.TrimPrefix(relURI, "/")
	if relPath == "" {
		return true
	}
	current := rootPath
	for _, segment := range strings.Split(relPath, "/") {
		if segment == "" || strings.ContainsAny(segment, "*?") {
			return false
		}
		current = filepath.Join(current, segment)
		realName, err := getWindowsEntryName(current)
		if err != nil || realName != segment {
			return false
		}
	}
	return true
}

// getWindowsEntryName returns the canonical on-disk directory entry name for filePath
// without following symbolic links.
func getWindowsEntryName(filePath string) (name string, err error) {
	utf16Path, err := syscall.UTF16PtrFromString(filePath)
	if err != nil {
		return "", err
	}
	var data syscall.Win32finddata
	handle, err := syscall.FindFirstFile(utf16Path, &data)
	if err != nil {
		return "", err
	}
	defer func() {
		if closeErr := syscall.FindClose(handle); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	return syscall.UTF16ToString(data.FileName[:]), nil
}
