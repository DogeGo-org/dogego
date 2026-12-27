// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"os"
	"strings"

	"dogego/netfw"
)

func runFirewall(args []string) {
	if len(args) == 0 || strings.ToLower(strings.TrimSpace(args[0])) != "remove" {
		fmt.Fprintln(os.Stderr, "usage: dogego firewall remove")
		os.Exit(2)
	}
	if err := netfw.Remove(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("removed DogeGo firewall rules")
}
