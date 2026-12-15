//go:build darwin

// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func restrictThenExec(extDir string, argv []string) error {
	binary := ""
	if len(argv) > 0 {
		binary = argv[0]
	}
	profile, err := writeSeatbeltProfile(extDir, binary)
	if err != nil {
		return err
	}
	sbArgs := append([]string{"sandbox-exec", "-f", profile, "--"}, argv...)
	return unix.Exec("/usr/bin/sandbox-exec", sbArgs, os.Environ())
}

func writeSeatbeltProfile(extDir, binary string) (string, error) {
	extDir = filepath.Clean(extDir)
	binary = filepath.Clean(binary)
	// Seatbelt compares resolved paths. /tmp and /var are symlinks into
	// /private on macOS, so an unresolved path would never match.
	if real, err := filepath.EvalSymlinks(extDir); err == nil {
		extDir = real
	}
	if real, err := filepath.EvalSymlinks(binary); err == nil {
		binary = real
	}
	if strings.ContainsAny(extDir, "\"\n") || strings.ContainsAny(binary, "\"\n") {
		return "", fmt.Errorf("extension path cannot be quoted in a seatbelt profile")
	}
	dir := filepath.Join(extDir, "data", "tmp")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	profile := filepath.Join(dir, "seatbelt.sb")
	body := "(version 1)\n" +
		"(deny default)\n" +
		"(allow file-read* file-write* file-ioctl (subpath \"" + extDir + "\"))\n" +
		"(allow file-read* file-map-executable file-exec\n" +
		"  (subpath \"/usr/lib\")\n" +
		"  (subpath \"/System/Library\")\n" +
		"  (literal \"/usr/lib/dyld\"))\n" +
		"(allow file-read-data\n" +
		"  (literal \"/dev/urandom\")\n" +
		"  (literal \"/dev/random\")\n" +
		"  (literal \"/dev/null\")\n" +
		"  (literal \"/dev/dtracehelper\")\n" +
		"  (literal \"/etc/resolv.conf\")\n" +
		"  (literal \"/private/etc/resolv.conf\")\n" +
		"  (literal \"/etc/hosts\")\n" +
		"  (literal \"/private/etc/hosts\"))\n" +
		"(allow file-write-data (literal \"/dev/null\"))\n" +
		"(allow file-read* (subpath \"/private/etc/ssl\") (subpath \"/etc/ssl\"))\n" +
		"(allow network*)\n" +
		"(allow signal (target self))\n" +
		"(allow process-fork)\n" +
		"(allow process-exec (subpath \"" + extDir + "\") (literal \"" + binary + "\") (literal \"/usr/lib/dyld\"))\n" +
		"(allow file-read* file-exec (literal \"" + binary + "\"))\n" +
		"(allow sysctl-read)\n" +
		"(allow mach-lookup)\n" +
		"(allow system-socket)\n"
	if err := os.WriteFile(profile, []byte(body), 0o644); err != nil {
		return "", err
	}
	return profile, nil
}
