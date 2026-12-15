// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"fmt"
	"path/filepath"
	"strings"
)

// sanitizeZipEntryRel rejects zip entries that could escape the install directory.
// A ".." segment, a leading slash, a Windows drive, or a NUL is refused.
func sanitizeZipEntryRel(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("empty zip entry path")
	}
	if err := rejectUnsafeRel(name); err != nil {
		return "", fmt.Errorf("zip path rejected: %w", err)
	}
	slash := strings.TrimPrefix(strings.ReplaceAll(name, `\`, "/"), "./")
	if slash == "" || slash == "." {
		return "", fmt.Errorf("empty zip entry path")
	}
	clean := filepath.Clean(filepath.FromSlash(slash))
	if err := rejectUnsafeRel(clean); err != nil {
		return "", fmt.Errorf("zip path rejected: %w", err)
	}
	if filepath.IsAbs(clean) {
		return "", fmt.Errorf("zip path absolute: %q", name)
	}
	return clean, nil
}
