// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain

import "fmt"

// Network identifies which chain params set to use.
type Network int

const (
	// RebootTestnet matches CTestNetParams in parent src/chainparams.cpp (rebooted testnet).
	RebootTestnet Network = iota
	// MainnetDogecoin matches CMainParams (magic 0xc0c0c0c0, port 22556).
	MainnetDogecoin
	// Regtest matches CRegTestParams in Dogecoin Core 1.14.9 (magic fabfb5da, port 18444).
	Regtest
)

// RequireStandard reports whether the mempool enforces the standard
// transaction rules on this network (Core CChainParams::RequireStandard: true
// on mainnet, false on testnet, where non-standard transactions are relayed
// and mined by default).
func (n Network) RequireStandard() bool {
	if spec, ok := SpecFor(n); ok {
		return spec.RequireStandard
	}
	return n == MainnetDogecoin
}

// IsRegtest reports Core-style local regression test chain params.
func (n Network) IsRegtest() bool {
	return n == Regtest
}

// Params holds P2P and genesis fields for one network.
type Params struct {
	Net Network

	Magic [4]byte
	Port  int

	// DNSSeeds are hostnames for peer discovery (A/AAAA lookup, default Port).
	DNSSeeds []string
	// FixedPeers are host:port entries from chainparamsseeds.h (Core pnSeed6_*), appended after DNS.
	FixedPeers []string

	GenesisVer           int32
	GenesisTime          uint32
	GenesisNonce         uint32
	GenesisBits          uint32
	GenesisMerkleRootHex string
	GenesisBlockHashHex  string

	ProtocolVersion int32
	NodeNetwork     uint64

	// PubkeyHashAddrID is the base58 version byte for P2PKH addresses (see CChainParams::base58Prefixes).
	PubkeyHashAddrID byte
	// ScriptHashAddrID is the base58 version byte for P2SH addresses (PUBKEY_ADDRESS / SCRIPT_ADDRESS in chainparams.cpp).
	ScriptHashAddrID byte
	// PrivKeyWIFVersion is the Base58Check version byte for WIF-encoded private keys (SECRET_KEY in chainparams.cpp).
	PrivKeyWIFVersion byte

	// RelaxedPoW skips CheckScryptPoW when linking headers (legacy test helper; reboot testnet uses real scrypt PoW).
	RelaxedPoW bool

	// PowLimitHex is the MSB-first proof-of-work ceiling (Core consensus.powLimit).
	// Empty means the Dogecoin mainnet / reboot testnet limit.
	PowLimitHex string
}

// IsRebootTestnet reports reboot testnet chain params (CTestNetParams in Core).
func (p Params) IsRebootTestnet() bool {
	return p.Net == RebootTestnet
}

// IsRegtest reports Core 1.14.9 regtest chain params.
func (p Params) IsRegtest() bool {
	return p.Net == Regtest
}

// ParamsFor returns bundled chain parameters for a registered network.
func ParamsFor(net Network) (Params, error) {
	spec, ok := SpecFor(net)
	if !ok {
		return Params{}, fmt.Errorf("unknown network %d", net)
	}
	return spec.Params, nil
}
