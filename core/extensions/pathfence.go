// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SafeJoin joins rel under root and rejects any path that escapes root.
// Existing parent directories are resolved with EvalSymlinks so a symlink
// inside root cannot point the write at another directory.
func SafeJoin(root, rel string) (string, error) {
	root = filepath.Clean(root)
	if root == "" || root == "." {
		return "", fmt.Errorf("extension root required")
	}
	rel = strings.TrimSpace(rel)
	if rel == "" || strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("empty relative path")
	}
	if err := rejectUnsafeRel(rel); err != nil {
		return "", err
	}
	cleaned := filepath.Clean(filepath.FromSlash(strings.ReplaceAll(rel, `\`, "/")))
	if err := rejectUnsafeRel(cleaned); err != nil {
		return "", err
	}
	if filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("absolute path rejected")
	}
	target := filepath.Join(root, cleaned)
	resolved, err := resolveExistingPrefix(root, target)
	if err != nil {
		return "", err
	}
	if err := contained(root, resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

// contained reports whether target is root or a path below root.
func contained(root, target string) error {
	rootResolved, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		rootResolved = real
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootResolved, targetAbs)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path escapes extension directory")
	}
	return nil
}

func rejectUnsafeRel(rel string) error {
	s := strings.ReplaceAll(rel, `\`, "/")
	if strings.HasPrefix(s, "/") {
		return fmt.Errorf("absolute path rejected")
	}
	if len(s) >= 2 && s[1] == ':' {
		return fmt.Errorf("drive path rejected")
	}
	for _, part := range strings.Split(s, "/") {
		if part == ".." {
			return fmt.Errorf("path traversal rejected")
		}
	}
	return nil
}

// resolveExistingPrefix EvalSymlinks the deepest existing ancestor of target
// and reattaches the not-yet-created suffix, then checks that ancestor is inside root.
func resolveExistingPrefix(root, target string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	cur := target
	var suffix []string
	for {
		_, statErr := os.Lstat(cur)
		if statErr == nil {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			cur = rootAbs
			break
		}
		suffix = append([]string{filepath.Base(cur)}, suffix...)
		cur = parent
	}
	resolved, err := filepath.EvalSymlinks(cur)
	if err != nil {
		resolved = cur
	}
	if err := contained(rootAbs, resolved); err != nil {
		return "", err
	}
	for _, name := range suffix {
		if name == ".." || name == "." || name == "" {
			return "", fmt.Errorf("path traversal rejected")
		}
		resolved = filepath.Join(resolved, name)
	}
	return resolved, nil
}
