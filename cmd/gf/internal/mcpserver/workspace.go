// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file confines MCP command working directories to a root workspace.

package mcpserver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// workspace confines command execution directories to a root directory.
type workspace struct {
	root       string // root is the resolved absolute boundary for working directories.
	defaultDir string // defaultDir is used when a tool call does not specify a working directory.
}

// newWorkspace creates a workspace from root.
// When root is empty, the current working directory is used as the boundary.
func newWorkspace(root string) (*workspace, error) {
	currentDir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("retrieve current working directory: %w", err)
	}
	if root == "" {
		root = currentDir
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace root %q: %w", root, err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(absoluteRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace root %q: %w", root, err)
	}
	rootInfo, err := os.Stat(resolvedRoot)
	if err != nil {
		return nil, fmt.Errorf("inspect workspace root %q: %w", root, err)
	}
	if !rootInfo.IsDir() {
		return nil, fmt.Errorf("workspace root %q is not a directory", root)
	}
	defaultDir := resolvedRoot
	resolvedCurrentDir, err := filepath.EvalSymlinks(currentDir)
	if err != nil {
		return nil, fmt.Errorf("resolve current working directory %q: %w", currentDir, err)
	}
	if pathWithin(resolvedRoot, resolvedCurrentDir) {
		defaultDir = resolvedCurrentDir
	}
	return &workspace{
		root:       resolvedRoot,
		defaultDir: defaultDir,
	}, nil
}

// resolve validates the requested working directory and returns its absolute path.
// Relative paths are resolved against the workspace root.
func (w *workspace) resolve(requested string) (string, error) {
	if requested == "" {
		return w.defaultDir, nil
	}
	candidate := requested
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(w.root, candidate)
	}
	if err := w.validateCandidate(candidate); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("working directory %q does not exist", requested)
		}
		return "", fmt.Errorf("resolve working directory %q: %w", requested, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("inspect working directory %q: %w", requested, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("working directory %q is not a directory", requested)
	}
	if !pathWithin(w.root, resolved) {
		return "", fmt.Errorf("working directory %q is outside the allowed root %q", requested, w.root)
	}
	return resolved, nil
}

// validateCandidate rejects paths that lexically escape the workspace root.
func (w *workspace) validateCandidate(candidate string) error {
	absolute, err := filepath.Abs(candidate)
	if err != nil {
		return fmt.Errorf("resolve working directory %q: %w", candidate, err)
	}
	if !pathWithin(w.root, absolute) {
		return fmt.Errorf("working directory %q is outside the allowed root %q", candidate, w.root)
	}
	return nil
}

// pathWithin reports whether path is equal to or below root.
func pathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(relative) {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)))
}
