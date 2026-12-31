// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package pathguard enforces MCP output root boundaries, overwrite protection
// and dry-run write planning for CLI commands through environment variables.
package pathguard

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/os/gfile"
)

const (
	// EnvAllowedRoot bounds command output paths to the MCP workspace root.
	EnvAllowedRoot = "GF_CLI_ALLOWED_ROOT"
	// EnvDryRun disables writes while recording planned changes.
	EnvDryRun = "GF_CLI_DRY_RUN"
	// EnvAllowOverwrite permits replacing existing generated files.
	EnvAllowOverwrite = "GF_CLI_ALLOW_OVERWRITE"
	// EnvPlanFile is the JSONL file receiving planned write entries.
	EnvPlanFile = "GF_CLI_WRITE_PLAN_FILE"
)

const (
	// ActionCreate marks a planned new file write.
	ActionCreate = "create"
	// ActionOverwrite marks a planned replacement of an existing file.
	ActionOverwrite = "overwrite"
	// ActionAppend marks a planned append to an existing file.
	ActionAppend = "append"
	// ActionDelete marks a planned file deletion.
	ActionDelete = "delete"
)

var planMu sync.Mutex

// PlanEntry describes one planned write recorded during dry-run.
type PlanEntry struct {
	Path   string `json:"path"`   // Path is relative to the allowed root when available.
	Action string `json:"action"` // Action is one of create, overwrite, append or delete.
}

// DryRunActive reports whether writes are disabled and only planned.
func DryRunActive() bool {
	return os.Getenv(EnvDryRun) == "1"
}

// OverwriteAllowed reports whether replacing existing files is explicitly allowed.
func OverwriteAllowed() bool {
	return os.Getenv(EnvAllowOverwrite) == "1"
}

// AllowedRoot returns the resolved root boundary, or empty when unrestricted.
func AllowedRoot() string {
	root := strings.TrimSpace(os.Getenv(EnvAllowedRoot))
	if root == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		return resolved
	}
	if absolute, err := filepath.Abs(root); err == nil {
		return absolute
	}
	return root
}

// ValidatePath rejects paths that resolve outside the configured allowed root.
func ValidatePath(path string) error {
	root := AllowedRoot()
	if root == "" {
		return nil
	}
	resolved, err := resolvePath(path)
	if err != nil {
		return err
	}
	if !withinRoot(root, resolved) {
		return fmt.Errorf("output path %q is outside the allowed root %q", path, root)
	}
	return nil
}

// ValidatePathList validates every non-empty comma-separated path in value.
func ValidatePathList(value string) error {
	for _, candidate := range strings.Split(value, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if err := ValidatePath(candidate); err != nil {
			return err
		}
	}
	return nil
}

// WriteFile writes content with boundary, overwrite and dry-run safeguards.
func WriteFile(path, content string) error {
	return WriteBytes(path, []byte(content))
}

// WriteBytes writes bytes with boundary, overwrite and dry-run safeguards.
// When a root boundary is configured, mutations are performed through os.Root
// so each path component is resolved relative to the already opened root
// descriptor, closing the TOCTOU window between validation and write.
func WriteBytes(path string, content []byte) (err error) {
	rootPath := AllowedRoot()
	if rootPath == "" {
		return writeBytesUnrestricted(path, content)
	}
	if err = ValidatePath(path); err != nil {
		return err
	}
	root, relative, openErr := openRootForPath(rootPath, path)
	if openErr != nil {
		return openErr
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close allowed root %q: %w", rootPath, closeErr)
		}
	}()
	return writeBytesInRoot(root, path, relative, content)
}

// writeBytesUnrestricted writes bytes when no root boundary is configured.
func writeBytesUnrestricted(path string, content []byte) error {
	if err := ValidatePath(path); err != nil {
		return err
	}
	action, exists, err := planAction(path, content, false)
	if err != nil {
		return err
	}
	if exists {
		existingContent, readErr := os.ReadFile(path)
		if readErr != nil {
			return fmt.Errorf("read existing output file %q: %w", path, readErr)
		}
		if string(content) == string(existingContent) {
			return nil
		}
	}
	if err := allowMutation(path, exists); err != nil {
		return err
	}
	if DryRunActive() {
		return RecordPlan(path, action)
	}
	if err := gfile.PutBytes(path, content); err != nil {
		return err
	}
	return RecordPlan(path, action)
}

// writeBytesInRoot writes bytes through an opened root descriptor.
func writeBytesInRoot(root *os.Root, path, relative string, content []byte) error {
	action, exists, err := planActionInRoot(root, path, relative)
	if err != nil {
		return err
	}
	if exists {
		existingContent, readErr := root.ReadFile(relative)
		if readErr != nil {
			return fmt.Errorf("read existing output file %q: %w", path, readErr)
		}
		if string(content) == string(existingContent) {
			return nil
		}
	}
	if err := allowMutation(path, exists); err != nil {
		return err
	}
	if DryRunActive() {
		return RecordPlan(path, action)
	}
	if err := writeRootFile(root, path, relative, content, false); err != nil {
		return err
	}
	return RecordPlan(path, action)
}

// WriteFileAppend appends content with boundary and dry-run safeguards.
// When a root boundary is configured, the write goes through os.Root so a
// symlink swap cannot redirect the append outside the allowed root.
func WriteFileAppend(path, content string) (err error) {
	rootPath := AllowedRoot()
	if rootPath == "" {
		return writeFileAppendUnrestricted(path, content)
	}
	if err = ValidatePath(path); err != nil {
		return err
	}
	root, relative, openErr := openRootForPath(rootPath, path)
	if openErr != nil {
		return openErr
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close allowed root %q: %w", rootPath, closeErr)
		}
	}()
	exists, statErr := rootPathExists(root, path, relative)
	if statErr != nil {
		return statErr
	}
	action := ActionCreate
	if exists {
		action = ActionAppend
	}
	if DryRunActive() {
		return RecordPlan(path, action)
	}
	if err = writeRootFile(root, path, relative, []byte(content), true); err != nil {
		return err
	}
	return RecordPlan(path, action)
}

// writeFileAppendUnrestricted appends content when no root boundary is configured.
func writeFileAppendUnrestricted(path, content string) error {
	if err := ValidatePath(path); err != nil {
		return err
	}
	exists := gfile.Exists(path)
	if DryRunActive() {
		action := ActionCreate
		if exists {
			action = ActionAppend
		}
		return RecordPlan(path, action)
	}
	if err := gfile.PutContentsAppend(path, content); err != nil {
		return err
	}
	action := ActionCreate
	if exists {
		action = ActionAppend
	}
	return RecordPlan(path, action)
}

// RemoveFile deletes a file with boundary and dry-run safeguards.
// When a root boundary is configured, removal is rooted in os.Root to prevent
// a replaced path component from deleting files outside the allowed root.
func RemoveFile(path string) (err error) {
	rootPath := AllowedRoot()
	if rootPath == "" {
		return removeFileUnrestricted(path)
	}
	if err = ValidatePath(path); err != nil {
		return err
	}
	root, relative, openErr := openRootForPath(rootPath, path)
	if openErr != nil {
		return openErr
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close allowed root %q: %w", rootPath, closeErr)
		}
	}()
	exists, statErr := rootPathExists(root, path, relative)
	if statErr != nil {
		return statErr
	}
	if !exists {
		return nil
	}
	if DryRunActive() {
		return RecordPlan(path, ActionDelete)
	}
	if err = root.Remove(relative); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove output file %q: %w", path, err)
	}
	return RecordPlan(path, ActionDelete)
}

// removeFileUnrestricted deletes a file when no root boundary is configured.
func removeFileUnrestricted(path string) error {
	if err := ValidatePath(path); err != nil {
		return err
	}
	if !gfile.Exists(path) {
		return nil
	}
	if DryRunActive() {
		return RecordPlan(path, ActionDelete)
	}
	if err := gfile.RemoveFile(path); err != nil {
		return err
	}
	return RecordPlan(path, ActionDelete)
}

// openRootForPath opens the allowed root and computes the root-relative path.
func openRootForPath(rootPath, path string) (*os.Root, string, error) {
	resolved, err := resolvePath(path)
	if err != nil {
		return nil, "", err
	}
	if !withinRoot(rootPath, resolved) {
		return nil, "", fmt.Errorf("output path %q is outside the allowed root %q", path, rootPath)
	}
	relative, err := filepath.Rel(rootPath, resolved)
	if err != nil {
		return nil, "", fmt.Errorf("resolve output path %q: %w", path, err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, "", fmt.Errorf("open allowed root %q: %w", rootPath, err)
	}
	return root, relative, nil
}

// planActionInRoot determines the planned action for a rooted file write.
func planActionInRoot(root *os.Root, path, relative string) (string, bool, error) {
	info, err := root.Stat(relative)
	if err != nil {
		if os.IsNotExist(err) {
			return ActionCreate, false, nil
		}
		return "", false, fmt.Errorf("inspect output file %q: %w", path, err)
	}
	if info.IsDir() {
		return "", false, fmt.Errorf("output path %q is a directory", path)
	}
	return ActionOverwrite, true, nil
}

// rootPathExists reports whether a rooted path exists and rejects directories for appends.
func rootPathExists(root *os.Root, path, relative string) (bool, error) {
	info, err := root.Stat(relative)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("inspect output file %q: %w", path, err)
	}
	if info.IsDir() {
		return false, fmt.Errorf("output path %q is a directory", path)
	}
	return true, nil
}

// writeRootFile creates parent directories and writes content through os.Root.
func writeRootFile(root *os.Root, path, relative string, content []byte, appendMode bool) error {
	parent := filepath.Dir(relative)
	if parent != "." && parent != "" {
		if err := root.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("create output directory for %q: %w", path, err)
		}
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if appendMode {
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	file, err := root.OpenFile(relative, flags, 0o666)
	if err != nil {
		return fmt.Errorf("open output file %q: %w", path, err)
	}
	written, writeErr := file.Write(content)
	if writeErr == nil && written < len(content) {
		writeErr = io.ErrShortWrite
	}
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return fmt.Errorf("write output file %q: %v (close: %v)", path, writeErr, closeErr)
	}
	return nil
}

// RecordPlan appends one entry to the configured plan file.
func RecordPlan(path, action string) (err error) {
	planFile := strings.TrimSpace(os.Getenv(EnvPlanFile))
	if planFile == "" {
		return nil
	}
	entry := PlanEntry{
		Path:   displayPath(path),
		Action: action,
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode write plan entry: %w", err)
	}
	planMu.Lock()
	defer planMu.Unlock()
	file, err := os.OpenFile(planFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open write plan file: %w", err)
	}
	if _, err = file.Write(append(encoded, '\n')); err != nil {
		closeErr := file.Close()
		if closeErr != nil {
			return fmt.Errorf("write plan entry: %v (close: %w)", err, closeErr)
		}
		return fmt.Errorf("write plan entry: %w", err)
	}
	if err = file.Close(); err != nil {
		return fmt.Errorf("close write plan file: %w", err)
	}
	return nil
}

// ReadPlanFile reads planned write entries from a plan file.
func ReadPlanFile(planFile string) (entries []PlanEntry, err error) {
	file, err := os.Open(planFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("open write plan file: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close write plan file: %w", closeErr)
		}
	}()
	entries = make([]PlanEntry, 0)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry PlanEntry
		if err = json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, fmt.Errorf("decode write plan entry: %w", err)
		}
		entries = append(entries, entry)
	}
	if err = scanner.Err(); err != nil {
		return nil, fmt.Errorf("read write plan file: %w", err)
	}
	return entries, nil
}

// planAction determines the planned action for a file write.
func planAction(path string, content []byte, appendMode bool) (string, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ActionCreate, false, nil
		}
		return "", false, fmt.Errorf("inspect output file %q: %w", path, err)
	}
	if info.IsDir() {
		return "", false, fmt.Errorf("output path %q is a directory", path)
	}
	if appendMode {
		return ActionAppend, true, nil
	}
	return ActionOverwrite, true, nil
}

// allowMutation rejects overwriting existing files without explicit consent.
// The guard only applies when a root boundary is configured (MCP-managed runs),
// preserving the default overwrite behavior of direct CLI invocations.
func allowMutation(path string, exists bool) error {
	if !exists || OverwriteAllowed() || DryRunActive() || AllowedRoot() == "" {
		return nil
	}
	return fmt.Errorf(`output file %q already exists; pass overwrite=true to replace it`, path)
}

// resolvePath resolves a path while following symlinks of existing ancestors.
// A dangling symlink whose target does not exist is rejected rather than treated
// as a missing path so callers cannot follow it outside the allowed root.
func resolvePath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve output path %q: %w", path, err)
	}
	var suffix []string
	current := absolute
	for {
		if _, lstatErr := os.Lstat(current); lstatErr == nil {
			resolved, evalErr := filepath.EvalSymlinks(current)
			if evalErr != nil {
				return "", fmt.Errorf("resolve output path %q: %w", path, evalErr)
			}
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return filepath.Clean(resolved), nil
		} else if !os.IsNotExist(lstatErr) {
			return "", fmt.Errorf("resolve output path %q: %w", path, lstatErr)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return filepath.Clean(absolute), nil
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

// withinRoot reports whether path is equal to or below root.
func withinRoot(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil || filepath.IsAbs(relative) {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)))
}

// displayPath converts a path to a stable root-relative slash path when possible.
func displayPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	root := AllowedRoot()
	if root != "" {
		if relative, relErr := filepath.Rel(root, absolute); relErr == nil && withinRoot(root, absolute) {
			return filepath.ToSlash(relative)
		}
	}
	return filepath.ToSlash(absolute)
}
