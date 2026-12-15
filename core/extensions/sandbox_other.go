//go:build !linux && !darwin && !windows

// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import "fmt"

func restrictThenExec(extDir string, argv []string) error {
	return fmt.Errorf("no extension directory sandbox for this OS (%s)", extDir)
}
