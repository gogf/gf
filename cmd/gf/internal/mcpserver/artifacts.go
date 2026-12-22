// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file tracks workspace file changes produced by generation tools.

package mcpserver

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// maxSnapshotFiles bounds the number of files recorded in one workspace snapshot.
const maxSnapshotFiles = 200000

// snapshotSkipDirs lists directory names that never contain generated project artifacts.
var snapshotSkipDirs = map[string]struct{}{
	".git":         {},
	"node_modules": {},
	"vendor":       {},
}

// fileSignature stores the metadata used to detect created or modified files.
type fileSignature struct {
	size    int64
	modTime int64
}

// workspaceSnapshot maps cleaned relative paths to file metadata.
type workspaceSnapshot struct {
	files     map[string]fileSignature
	truncated bool
}

// takeWorkspaceSnapshot records regular files under root while skipping dependency directories.
func takeWorkspaceSnapshot(root string) workspaceSnapshot {
	snapshot := workspaceSnapshot{
		files: make(map[string]fileSignature),
	}
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != root {
				if _, skip := snapshotSkipDirs[entry.Name()]; skip {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if len(snapshot.files) >= maxSnapshotFiles {
			snapshot.truncated = true
			return filepath.SkipAll
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return nil
		}
		relative, relativeErr := filepath.Rel(root, path)
		if relativeErr != nil {
			return nil
		}
		snapshot.files[filepath.ToSlash(relative)] = fileSignature{
			size:    info.Size(),
			modTime: info.ModTime().UnixNano(),
		}
		return nil
	})
	return snapshot
}

// changedPaths returns created or modified files sorted lexicographically.
func changedPaths(before, after workspaceSnapshot) ([]string, bool) {
	changed := make([]string, 0)
	for path, afterSignature := range after.files {
		beforeSignature, exists := before.files[path]
		if !exists || beforeSignature != afterSignature {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	return changed, before.truncated || after.truncated
}

// captureArtifacts runs action and returns workspace files it created or modified.
func captureArtifacts(root string, action func() (toolResponse, bool)) (toolResponse, bool, []string, bool) {
	before := takeWorkspaceSnapshot(root)
	response, isError := action()
	after := takeWorkspaceSnapshot(root)
	artifacts, truncated := changedPaths(before, after)
	return response, isError, artifacts, truncated
}

// normalizeArtifactPaths keeps paths stable and sorted for contract assertions.
func normalizeArtifactPaths(paths []string) []string {
	normalized := make([]string, 0, len(paths))
	for _, path := range paths {
		normalized = append(normalized, strings.ReplaceAll(path, "\\", "/"))
	}
	sort.Strings(normalized)
	return normalized
}
