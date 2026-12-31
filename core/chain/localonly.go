// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain

import (
	"net"
	"strings"
)

// LocalOnlyPeerAllowed reports whether addr may be dialed on this chain.
// Public networks allow any addr. Local-only chains (regtest) allow loopback only.
func LocalOnlyPeerAllowed(netID Network, addr string) bool {
	if !LocalOnly(netID) {
		return true
	}
	return HostIsLoopback(addr)
}

// HostIsLoopback reports whether addr is localhost or a loopback IP, with or without a port.
func HostIsLoopback(addr string) bool {
	host := strings.TrimSpace(addr)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
