// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// ThIs Source Code Form Is subject to the terms of the MIT License.
// If a copy of the MIT was not dIstributed with thIs file,
// You can obtain one at https://github.com/gogf/gf.

package gfsnotify

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
)

// fileDir returns all but the last element of path, typically the path's directory.
// After dropping the final element, Dir calls Clean on the path and trailing
// slashes are removed.
// If the path is empty, Dir returns ".".
// If the path consists entirely of separators, Dir returns a single separator.
// The returned path does not end in a separator unless it is the root directory.
func fileDir(path string) string {
	return filepath.Dir(path)
}

// fileRealPath converts the given `path` to its absolute path
// and checks if the file path exists.
// If the file does not exist, return an empty string.
func fileRealPath(path string) string {
	p, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if !fileExists(p) {
		return ""
	}
	return p
}

// fileExists checks whether given `path` exist.
func fileExists(path string) bool {
	if stat, err := os.Stat(path); stat != nil && !os.IsNotExist(err) {
		return true
	}
	return false
}

// fileIsDir checks whether given `path` a directory.
func fileIsDir(path string) bool {
	s, err := os.Stat(path)
	if err != nil {
		return false
	}
	return s.IsDir()
}

// dirAliasesAncestor checks whether the given directory is the same directory as one of
// the given ancestors.
// A directory entry may be an alias of one of its ancestors, for example:
//  1. A directory physically named "..." on Windows: the system trims trailing dots of a
//     path component, so "C:\dir\..." actually resolves to "C:\dir".
//  2. A symbolic link or junction pointing to a parent directory.
//
// Recursively scanning such a directory results in infinite recursion, so it must be skipped.
func dirAliasesAncestor(dir string, ancestors []os.FileInfo) bool {
	info, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for _, ancestor := range ancestors {
		if os.SameFile(info, ancestor) {
			return true
		}
	}
	return false
}

// appendAncestor returns a new ancestor slice with the file info of given directory appended.
// It never writes into the underlying array of given slice, as the slice is shared by
// sibling directories during recursion.
func appendAncestor(ancestors []os.FileInfo, path string) []os.FileInfo {
	info, err := os.Stat(path)
	if err != nil {
		return ancestors
	}
	return append(ancestors[:len(ancestors):len(ancestors)], info)
}

// fileAllDirs returns all sub-folders including itself of given `path` recursively.
func fileAllDirs(path string) []string {
	return append([]string{path}, fileSubDirs(path, nil)...)
}

// fileSubDirs recursively returns all sub-folders of given `path`, excluding itself.
// The `ancestors` are the file infos of all ancestor directories of `path`, which are used
// to skip directories aliasing one of their ancestors.
func fileSubDirs(path string, ancestors []os.FileInfo) (list []string) {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	names, err := file.Readdirnames(-1)
	if err != nil {
		return nil
	}
	ancestors = appendAncestor(ancestors, path)
	for _, name := range names {
		subPath := fmt.Sprintf("%s%s%s", path, string(filepath.Separator), name)
		if !fileIsDir(subPath) || dirAliasesAncestor(subPath, ancestors) {
			continue
		}
		list = append(list, subPath)
		list = append(list, fileSubDirs(subPath, ancestors)...)
	}
	return
}

// fileScanDir returns all sub-files with absolute paths of given `path`,
// It scans directory recursively if given parameter `recursive` is true.
func fileScanDir(path string, pattern string, recursive ...bool) ([]string, error) {
	list, err := doFileScanDir(path, pattern, nil, recursive...)
	if err != nil {
		return nil, err
	}
	if len(list) > 0 {
		slices.Sort(list)
	}
	return list, nil
}

// doFileScanDir is an internal method which scans directory
// and returns the absolute path list of files that are not sorted.
//
// The pattern parameter `pattern` supports multiple file name patterns,
// using the ',' symbol to separate multiple patterns.
//
// The `ancestors` are the file infos of all ancestor directories of `path`, which are used
// to skip directories aliasing one of their ancestors.
//
// It scans directory recursively if given parameter `recursive` is true.
func doFileScanDir(path string, pattern string, ancestors []os.FileInfo, recursive ...bool) ([]string, error) {
	var (
		list           []string
		isRecursive    = len(recursive) > 0 && recursive[0]
		childAncestors = ancestors
		file, err      = os.Open(path)
	)
	if err != nil {
		return nil, gerror.Wrapf(err, `os.Open failed for path "%s"`, path)
	}
	defer file.Close()
	names, err := file.Readdirnames(-1)
	if err != nil {
		return nil, gerror.Wrapf(err, `read directory files failed for path "%s"`, path)
	}
	if isRecursive {
		childAncestors = appendAncestor(ancestors, path)
	}
	filePath := ""
	for _, name := range names {
		filePath = fmt.Sprintf("%s%s%s", path, string(filepath.Separator), name)
		if fileIsDir(filePath) && isRecursive {
			if dirAliasesAncestor(filePath, childAncestors) {
				continue
			}
			array, _ := doFileScanDir(filePath, pattern, childAncestors, true)
			if len(array) > 0 {
				list = append(list, array...)
			}
		}
		for _, p := range strings.Split(pattern, ",") {
			if match, _ := filepath.Match(strings.TrimSpace(p), name); match {
				list = append(list, filePath)
			}
		}
	}
	return list, nil
}
