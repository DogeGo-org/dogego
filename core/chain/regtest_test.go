// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain_test

import (
	"testing"

	"dogego/chain"
	"dogego/pow"
)

func TestParseNetworkRegtestAndBuiltins(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want chain.Network
	}{
		{"regtest", chain.Regtest},
		{"main", chain.MainnetDogecoin},
		{"test", chain.RebootTestnet},
	} {
		got, err := chain.ParseNetwork(tc.in)
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.in, got, tc.want)
		}
	}
}

func TestRegtestParamsMatchCore1149(t *testing.T) {
	p, err := chain.ParamsFor(chain.Regtest)
	if err != nil {
		t.Fatal(err)
	}
	if p.Magic != [4]byte{0xfa, 0xbf, 0xb5, 0xda} {
		t.Fatalf("magic %x", p.Magic)
	}
	if p.Port != 18444 {
		t.Fatalf("port %d", p.Port)
	}
	if p.GenesisTime != 1296688602 || p.GenesisNonce != 2 || p.GenesisBits != 0x207fffff {
		t.Fatalf("genesis header fields time=%d nonce=%d bits=0x%x", p.GenesisTime, p.GenesisNonce, p.GenesisBits)
	}
	if p.PubkeyHashAddrID != 111 || p.ScriptHashAddrID != 196 || p.PrivKeyWIFVersion != 239 {
		t.Fatalf("address prefixes %d %d %d", p.PubkeyHashAddrID, p.ScriptHashAddrID, p.PrivKeyWIFVersion)
	}
	if p.PowLimitHex != "7fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff" {
		t.Fatalf("pow limit %s", p.PowLimitHex)
	}
	if len(p.DNSSeeds) != 0 || len(p.FixedPeers) != 0 {
		t.Fatal("regtest must not ship DNS or fixed seeds")
	}
	raw, err := chain.GenesisBlockRaw(chain.Regtest)
	if err != nil {
		t.Fatal(err)
	}
	if got := pow.BlockHashHex(raw[:80]); got != p.GenesisBlockHashHex {
		t.Fatalf("genesis hash %s want %s", got, p.GenesisBlockHashHex)
	}
	if err := pow.CheckScryptPoW(raw[:80], p.GenesisBits); err != nil {
		t.Fatalf("regtest genesis pow: %v", err)
	}
}

func TestBuiltinNetworksDoNotCollide(t *testing.T) {
	seenMagic := map[[4]byte]string{}
	seenDir := map[string]string{}
	seenP2P := map[int]string{}
	seenRPC := map[int]string{}
	seenPKH := map[byte]string{}
	for _, spec := range chain.ListSpecs() {
		if prev, ok := seenMagic[spec.Params.Magic]; ok {
			t.Fatalf("magic collision %s %s", prev, spec.ID)
		}
		seenMagic[spec.Params.Magic] = spec.ID
		if prev, ok := seenDir[spec.DataDir]; ok {
			t.Fatalf("datadir collision %s %s", prev, spec.ID)
		}
		seenDir[spec.DataDir] = spec.ID
		if prev, ok := seenP2P[spec.Params.Port]; ok {
			t.Fatalf("p2p collision %s %s", prev, spec.ID)
		}
		seenP2P[spec.Params.Port] = spec.ID
		if prev, ok := seenRPC[spec.RPCPort]; ok {
			t.Fatalf("rpc collision %s %s", prev, spec.ID)
		}
		seenRPC[spec.RPCPort] = spec.ID
		if prev, ok := seenPKH[spec.Params.PubkeyHashAddrID]; ok {
			t.Fatalf("p2pkh collision %s %s", prev, spec.ID)
		}
		seenPKH[spec.Params.PubkeyHashAddrID] = spec.ID
	}
	dir, err := chain.ChainDataDirName(chain.Regtest)
	if err != nil || dir != "regtest" {
		t.Fatalf("datadir %q %v", dir, err)
	}
	if !chain.LocalOnly(chain.Regtest) {
		t.Fatal("regtest must be local-only")
	}
	if chain.LocalOnly(chain.MainnetDogecoin) || chain.LocalOnly(chain.RebootTestnet) {
		t.Fatal("public networks must not be local-only")
	}
}

func TestLocalOnlyPeerAllowed(t *testing.T) {
	if !chain.LocalOnlyPeerAllowed(chain.Regtest, "127.0.0.1:18444") {
		t.Fatal("regtest must allow loopback")
	}
	if !chain.LocalOnlyPeerAllowed(chain.Regtest, "localhost:18444") {
		t.Fatal("regtest must allow localhost")
	}
	if chain.LocalOnlyPeerAllowed(chain.Regtest, "8.8.8.8:18444") {
		t.Fatal("regtest must refuse a public peer")
	}
	if !chain.LocalOnlyPeerAllowed(chain.RebootTestnet, "8.8.8.8:44556") {
		t.Fatal("reboot testnet must still allow public peers")
	}
}

func TestRegisterRejectsDogecoinCollisions(t *testing.T) {
	main, err := chain.ParamsFor(chain.MainnetDogecoin)
	if err != nil {
		t.Fatal(err)
	}
	err = chain.Register(chain.Spec{
		ID: "collide-main", DataDir: "collide-main", RPCChain: "collide-main", RPCPort: 19555,
		Params: chain.Params{
			Magic: main.Magic, Port: 19556,
			GenesisMerkleRootHex: main.GenesisMerkleRootHex,
			GenesisBlockHashHex:  "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			PowLimitHex:          chain.DogePowLimitHex, PubkeyHashAddrID: 0x30,
		},
		Eras:            []chain.ConsensusEra{{FromHeight: 0, PowTargetSpacing: 60, PowTargetTimespan: 60, CoinbaseMaturity: 30}},
		HalvingInterval: 100000,
	})
	if err == nil {
		t.Fatal("expected magic collision with mainnet")
	}
}
