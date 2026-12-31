// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package config

import (
	"fmt"
	"strings"

	"dogego/chain"
)

// DefaultRPCListenAddr returns the loopback JSON-RPC bind address for a full node when rpc is unset.
// Ports match Dogecoin Core: mainnet :22555, testnet :44555, regtest :18332.
// If Core is already bound to :22555, set "rpc": "127.0.0.1:22557" for side-by-side.
func DefaultRPCListenAddr(network string) string {
	if spec, ok := chain.SpecByName(network); ok {
		return fmt.Sprintf("127.0.0.1:%d", spec.RPCPort)
	}
	return "127.0.0.1:22555"
}

// DefaultP2PPort is the inbound Dogecoin P2P listen port (Core CMainParams / CTestNetParams / CRegTestParams).
func DefaultP2PPort(network string) int {
	if spec, ok := chain.SpecByName(network); ok {
		return spec.Params.Port
	}
	return 22556
}

// EffectiveP2PPort returns Core -port when set, otherwise the network default.
// Used for inbound listen, UPnP/firewall, externalip advertise, and host-only addnode.
func (f File) EffectiveP2PPort() int {
	if f.Port > 0 && f.Port <= 65535 {
		return f.Port
	}
	return DefaultP2PPort(f.Network)
}

// DefaultDGRRelayPort is the QUIC UDP port for DogeGo relay CGNAT (DGR).
func DefaultDGRRelayPort() int {
	return defaultDGRRelayPort
}

// NormalizeRPCListenAddr remaps a leftover default from another registered network
// (for example testnet :44555 saved while network is mainnet). Custom binds
// such as :22557 (Core already on :22555) are left alone.
func NormalizeRPCListenAddr(network, addr string) string {
	a := strings.ToLower(strings.TrimSpace(addr))
	if a == "" {
		return strings.TrimSpace(addr)
	}
	want := DefaultRPCListenAddr(network)
	if a == strings.ToLower(want) {
		return strings.TrimSpace(addr)
	}
	for _, spec := range chain.ListSpecs() {
		stock := fmt.Sprintf("127.0.0.1:%d", spec.RPCPort)
		if a == stock {
			return want
		}
	}
	switch a {
	case "127.0.0.1:22557", "127.0.0.1:44556", "127.0.0.1:18556":
		if spec, ok := chain.SpecByName(network); ok && spec.ID != "mainnet" {
			return want
		}
	}
	return strings.TrimSpace(addr)
}
