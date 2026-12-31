// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file manages discovery metadata for active gf run control endpoints.

package runstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Discovery describes how a local client can reach a running `gf run` control endpoint.
type Discovery struct {
	Root      string `json:"root"`      // Root is the canonical workspace root.
	Address   string `json:"address"`   // Address is the loopback control server address.
	Token     string `json:"token"`     // Token authenticates control requests.
	PID       int    `json:"pid"`       // PID is the gf run process ID.
	SessionID string `json:"sessionId"` // SessionID identifies the specific run session.
	StartedAt string `json:"startedAt"` // StartedAt is the RFC3339 session start time.
}

// CanonicalRoot resolves root to an absolute, symlink-free path when possible.
func CanonicalRoot(root string) string {
	if root == "" {
		root = "."
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return filepath.Clean(root)
	}
	if resolved, evalErr := filepath.EvalSymlinks(absolute); evalErr == nil {
		return resolved
	}
	return filepath.Clean(absolute)
}

// DiscoveryPath returns the discovery file path associated with a workspace root.
// The file lives under the system temp directory with a predictable name derived
// from the workspace root and is written with mode 0600. It documents how local
// clients reach the loopback control endpoint but does not isolate processes
// running as the same OS user; stale files may remain after a crash and are
// overwritten by later sessions.
func DiscoveryPath(root string) string {
	canonicalRoot := CanonicalRoot(root)
	sum := sha256.Sum256([]byte(canonicalRoot))
	name := "gf-run-" + hex.EncodeToString(sum[:8]) + ".json"
	return filepath.Join(os.TempDir(), name)
}

// WriteDiscovery atomically writes discovery metadata for a workspace root.
func WriteDiscovery(root string, discovery Discovery) error {
	discovery.Root = CanonicalRoot(root)
	if discovery.Address == "" || discovery.Token == "" || discovery.SessionID == "" {
		return fmt.Errorf("incomplete discovery metadata for %q", discovery.Root)
	}
	path := DiscoveryPath(discovery.Root)
	encoded, err := json.MarshalIndent(discovery, "", "  ")
	if err != nil {
		return fmt.Errorf("encode discovery metadata: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".gf-run-discovery-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary discovery file: %w", err)
	}
	tempPath := temp.Name()
	if err = temp.Chmod(0o600); err != nil {
		closeErr := temp.Close()
		removeErr := os.Remove(tempPath)
		if closeErr != nil || removeErr != nil {
			return fmt.Errorf("set discovery file permission: %v (close: %v, remove: %v)", err, closeErr, removeErr)
		}
		return fmt.Errorf("set discovery file permission: %w", err)
	}
	if _, err = temp.Write(encoded); err != nil {
		closeErr := temp.Close()
		removeErr := os.Remove(tempPath)
		if closeErr != nil || removeErr != nil {
			return fmt.Errorf("write discovery file: %v (close: %v, remove: %v)", err, closeErr, removeErr)
		}
		return fmt.Errorf("write discovery file: %w", err)
	}
	if err = temp.Close(); err != nil {
		if removeErr := os.Remove(tempPath); removeErr != nil {
			return fmt.Errorf("close discovery file: %v (remove: %v)", err, removeErr)
		}
		return fmt.Errorf("close discovery file: %w", err)
	}
	if err = os.Rename(tempPath, path); err != nil {
		removeErr := os.Remove(tempPath)
		if removeErr != nil {
			return fmt.Errorf("publish discovery file: %v (remove: %v)", err, removeErr)
		}
		return fmt.Errorf("publish discovery file: %w", err)
	}
	return nil
}

// ReadDiscovery reads discovery metadata for a workspace root.
// It returns nil, nil when no discovery file exists.
func ReadDiscovery(root string) (*Discovery, error) {
	canonicalRoot := CanonicalRoot(root)
	path := DiscoveryPath(canonicalRoot)
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read discovery file: %w", err)
	}
	var discovery Discovery
	if err = json.Unmarshal(content, &discovery); err != nil {
		return nil, fmt.Errorf("decode discovery file: %w", err)
	}
	if discovery.Root != canonicalRoot {
		return nil, fmt.Errorf("discovery file root %q does not match workspace %q", discovery.Root, canonicalRoot)
	}
	return &discovery, nil
}

// RemoveDiscovery removes the discovery file only when it belongs to the given session.
func RemoveDiscovery(root, sessionID string) error {
	discovery, err := ReadDiscovery(root)
	if err != nil {
		return err
	}
	if discovery == nil || (sessionID != "" && discovery.SessionID != sessionID) {
		return nil
	}
	if err = os.Remove(DiscoveryPath(root)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove discovery file: %w", err)
	}
	return nil
}
