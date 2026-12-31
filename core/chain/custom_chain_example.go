// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

//go:build ignore

package chain

// This file is a template for a new Layer 1 or private testnet. It is not
// compiled. Copy it to chain/mychain.go, remove the ignore tag, fill every
// field with values that do not collide with Dogecoin mainnet, reboot testnet,
// or regtest, mine a real genesis block, then rebuild.
//
// Overlay Layer 2 systems (for example the ZK L2 extension) do not belong here.
// They sit on top of an existing chain and do not register a new Network.
func init() {
	_ = Register(Spec{
		ID:       "mychain",
		Kind:     KindMainnet, // or KindTestnet / KindRegtest
		Title:    "My chain",
		Summary:  "Example custom chain. Replace every parameter before compiling.",
		DataDir:  "mychain",
		RPCChain: "mychain",
		RPCPort:  19555, // must not be 22555, 44555, or 18332
		Params: Params{
			Magic:                [4]byte{0x00, 0x00, 0x00, 0x00}, // pick unique magic
			Port:                 19556,                           // must not be 22556, 44556, or 18444
			ProtocolVersion:      ProtocolVersion,
			NodeNetwork:          NodeNetwork,
			PubkeyHashAddrID:     0x30, // unique P2PKH prefix
			ScriptHashAddrID:     0x32,
			PrivKeyWIFVersion:    0xb0,
			GenesisMerkleRootHex: "", // fill after you mine genesis
			GenesisBlockHashHex:  "",
			GenesisVer:           1,
			GenesisTime:          0,
			GenesisNonce:         0,
			GenesisBits:          0x1e0ffff0,
			PowLimitHex:          DogePowLimitHex,
		},
		Eras: []ConsensusEra{{
			FromHeight: 0, PowTargetSpacing: 60, PowTargetTimespan: 60,
			Digishield: true, AllowLegacyBlocks: true, AuxpowChainID: 0x0062,
			CoinbaseMaturity: 30, BIP34Height: 1, BIP65Height: 1, BIP66Height: 1, CSVHeight: 1,
		}},
		HalvingInterval: 100_000,
		Checkpoints:     []HeaderCheckpoint{{Height: 0, HashHex: ""}},
	})
}
