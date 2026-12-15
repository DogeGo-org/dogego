//go:build linux

// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/unix"
)

func restrictThenExec(extDir string, argv []string) error {
	if err := applyLandlock(extDir, argv[0]); err != nil {
		return err
	}
	return unix.Exec(argv[0], argv, os.Environ())
}

func applyLandlock(extDir, binary string) error {
	// ABI 1 ruleset (8 bytes). Enough for read, write, and execute.
	type rulesetAttr struct {
		AccessFS uint64
	}
	access := uint64(unix.LANDLOCK_ACCESS_FS_EXECUTE |
		unix.LANDLOCK_ACCESS_FS_WRITE_FILE |
		unix.LANDLOCK_ACCESS_FS_READ_FILE |
		unix.LANDLOCK_ACCESS_FS_READ_DIR |
		unix.LANDLOCK_ACCESS_FS_REMOVE_DIR |
		unix.LANDLOCK_ACCESS_FS_REMOVE_FILE |
		unix.LANDLOCK_ACCESS_FS_MAKE_CHAR |
		unix.LANDLOCK_ACCESS_FS_MAKE_DIR |
		unix.LANDLOCK_ACCESS_FS_MAKE_REG |
		unix.LANDLOCK_ACCESS_FS_MAKE_SOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_FIFO |
		unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_SYM)
	attr := rulesetAttr{AccessFS: access}
	fd, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("landlock unavailable: %w", errno)
	}
	ruleset := int(fd)
	defer unix.Close(ruleset)

	if err := landlockAllow(ruleset, extDir, access); err != nil {
		return err
	}
	if binary != "" {
		if st, err := os.Stat(binary); err == nil && !st.IsDir() {
			_ = landlockAllow(ruleset, binary, unix.LANDLOCK_ACCESS_FS_READ_FILE|unix.LANDLOCK_ACCESS_FS_EXECUTE)
		}
	}
	readExec := uint64(unix.LANDLOCK_ACCESS_FS_EXECUTE | unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR)
	readOnly := uint64(unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR)
	for _, dir := range []string{"/usr", "/lib", "/lib64", "/etc/ssl", "/proc/self", "/dev"} {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			bits := readOnly
			if dir != "/proc/self" && dir != "/dev" && dir != "/etc/ssl" {
				bits = readExec
			}
			_ = landlockAllow(ruleset, dir, bits)
		}
	}
	for _, file := range []string{"/etc/resolv.conf", "/etc/hosts", "/dev/urandom", "/proc/self/auxv"} {
		if st, err := os.Stat(file); err == nil && !st.IsDir() {
			_ = landlockAllow(ruleset, file, unix.LANDLOCK_ACCESS_FS_READ_FILE)
		}
	}
	if st, err := os.Stat("/dev/null"); err == nil && !st.IsDir() {
		_ = landlockAllow(ruleset, "/dev/null", unix.LANDLOCK_ACCESS_FS_READ_FILE|unix.LANDLOCK_ACCESS_FS_WRITE_FILE)
	}
	if _, _, errno := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, uintptr(ruleset), 0, 0); errno != 0 {
		return fmt.Errorf("landlock restrict: %w", errno)
	}
	return nil
}

func landlockAllow(ruleset int, path string, access uint64) error {
	fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		fd, err = unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
	}
	defer unix.Close(fd)
	rule := unix.LandlockPathBeneathAttr{
		Allowed_access: access,
		Parent_fd:      int32(fd),
	}
	if _, _, errno := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, uintptr(ruleset), uintptr(unix.LANDLOCK_RULE_PATH_BENEATH), uintptr(unsafe.Pointer(&rule)), 0, 0, 0); errno != 0 {
		return fmt.Errorf("landlock add %s: %w", filepath.Base(path), errno)
	}
	return nil
}
