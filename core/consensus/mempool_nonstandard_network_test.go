// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"errors"
	"testing"

	"dogego/chain"
	"dogego/wire"
)

// Core chainparams.cpp: CMainParams fRequireStandard = true, CTestNetParams
// fRequireStandard = false. Mainnet rejects a non-standard tx at the mempool,
// testnet relays and mines it.
func TestMempoolAdmissionStandardnessFollowsNetwork(t *testing.T) {
	if !chain.MainnetDogecoin.RequireStandard() {
		t.Fatal("mainnet must require standard transactions")
	}
	if chain.RebootTestnet.RequireStandard() {
		t.Fatal("testnet must accept non-standard transactions")
	}

	// Test-only fixture: version 3 is valid by consensus and non-standard by policy.
	tx := &wire.Tx{
		Version: 3,
		Vin:     []wire.TxIn{{PrevHash: [32]byte{1}, PrevIdx: 0, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 100_000_000, PkScript: append(append([]byte{0x76, 0xa9, 0x14}, make([]byte, 20)...), 0x88, 0xac)}},
	}

	mainnet := NewMempoolAdmission(nil, nil, nil, nil, nil, chain.MainnetDogecoin)
	if mainnet.AcceptNonStandard {
		t.Fatal("mainnet admission must not accept non-standard transactions")
	}
	if err := mainnet.CheckStandard(tx); !errors.Is(err, ErrNonStandardTx) {
		t.Fatalf("mainnet: got %v want ErrNonStandardTx", err)
	}

	testnet := NewMempoolAdmission(nil, nil, nil, nil, nil, chain.RebootTestnet)
	if !testnet.AcceptNonStandard {
		t.Fatal("testnet admission must accept non-standard transactions")
	}
	if err := testnet.CheckStandard(tx); err != nil {
		t.Fatalf("testnet: non-standard tx rejected: %v", err)
	}

	// An admission built without a network keeps the strict rules, so a
	// forgotten Net field can never relax mainnet policy.
	if err := (MempoolAdmission{}).CheckStandard(tx); !errors.Is(err, ErrNonStandardTx) {
		t.Fatalf("zero value: got %v want ErrNonStandardTx", err)
	}
}
