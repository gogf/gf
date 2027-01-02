// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

//go:build darwin

// Static disk path entry-name verification on Darwin case-insensitive filesystems.

package ghttp

import (
	"bytes"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	// darwinMaxPathLen matches MAXPATHLEN in <sys/param.h> for F_GETPATH buffers.
	darwinMaxPathLen = 1024
)

// matchStaticDiskPath verifies that every client-supplied segment of relURI
// matches the exact on-disk entry name under rootPath on Darwin, preventing
// case-insensitive filesystem aliases from bypassing case-sensitive HTTP hooks.
func matchStaticDiskPath(rootPath, relURI string) bool {
	relPath := strings.TrimPrefix(relURI, "/")
	if relPath == "" {
		return true
	}
	current := rootPath
	for _, segment := range strings.Split(relPath, "/") {
		current = filepath.Join(current, segment)
		realPath, err := getDarwinRealPath(current)
		if err != nil || filepath.Base(realPath) != segment {
			return false
		}
	}
	return true
}

// getDarwinRealPath queries the canonical on-disk path of filePath via F_GETPATH
// without following a trailing symbolic link, preserving its own on-disk entry name.
func getDarwinRealPath(filePath string) (realPath string, err error) {
	fd, err := syscall.Open(filePath, syscall.O_SYMLINK|syscall.O_RDONLY, 0)
	if err != nil {
		return "", err
	}
	defer func() {
		if closeErr := syscall.Close(fd); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	var buf [darwinMaxPathLen]byte
	_, _, errno := syscall.Syscall(
		syscall.SYS_FCNTL,
		uintptr(fd),
		syscall.F_GETPATH,
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if errno != 0 {
		return "", errno
	}
	before, _, _ := bytes.Cut(buf[:], []byte{0})
	return string(before), nil
}
