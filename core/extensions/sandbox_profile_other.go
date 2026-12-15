//go:build !windows

// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

// SandboxProfileName is empty outside Windows. Linux and macOS fences have no named profile.
func SandboxProfileName(extDir string) string { return "" }

// RemoveSandboxProfile does nothing outside Windows.
func RemoveSandboxProfile(extDir string) error { return nil }
