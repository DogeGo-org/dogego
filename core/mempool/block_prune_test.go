// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"testing"

	"dogego/wire"
)

func TestRemoveForBlock(t *testing.T) {
	pool := New(10)
	a := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: [32]byte{1}, PrevIdx: 0, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 1, PkScript: []byte{0x51}}}}
	b := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: [32]byte{2}, PrevIdx: 0, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 1, PkScript: []byte{0x51}}}}
	child := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: a.TxHash(), PrevIdx: 0, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 1, PkScript: []byte{0x52}}}}
	conflict := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: [32]byte{1}, PrevIdx: 0, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 1, PkScript: []byte{0x53}}}}
	conflictChild := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: conflict.TxHash(), PrevIdx: 0, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 1, PkScript: []byte{0x54}}}}
	for _, tx := range []*wire.Tx{a, b, child, conflict, conflictChild} {
		raw, err := tx.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Add(raw); err != nil {
			t.Fatal(err)
		}
	}

	pb := &wire.ParsedBlock{
		Txs: []*wire.Tx{
			{Version: 1, Vin: []wire.TxIn{{Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 50, PkScript: []byte{0x51}}}},
			a,
		},
	}
	removed := pool.RemoveForBlock(pb)
	if pool.ContainsTxID(txidDisplayHex(a.TxHash())) {
		t.Fatal("block tx should be removed from mempool")
	}
	if pool.ContainsTxID(txidDisplayHex(conflict.TxHash())) {
		t.Fatal("double-spend of a confirmed input should be removed")
	}
	if pool.ContainsTxID(txidDisplayHex(conflictChild.TxHash())) {
		t.Fatal("descendant of a conflicting spend should be removed")
	}
	if !pool.ContainsTxID(txidDisplayHex(child.TxHash())) {
		t.Fatalf("child spending a confirmed output should remain; removed %v", removed)
	}
	if !pool.ContainsTxID(txidDisplayHex(b.TxHash())) {
		t.Fatalf("unrelated tx should remain; removed %v", removed)
	}
}

func TestRemoveForBlockRawKeepsChild(t *testing.T) {
	pool := New(10)
	parent := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: [32]byte{9}, PrevIdx: 0, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 1, PkScript: []byte{0x51}}}}
	child := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: parent.TxHash(), PrevIdx: 0, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 1, PkScript: []byte{0x52}}}}
	for _, tx := range []*wire.Tx{parent, child} {
		raw, err := tx.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Add(raw); err != nil {
			t.Fatal(err)
		}
	}
	cb := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: [32]byte{}, PrevIdx: 0xffffffff, Sequence: 0xffffffff}}, Vout: []wire.TxOut{{Value: 50, PkScript: []byte{0x51}}}}
	raw, err := wire.SerializeBlock(&wire.ParsedBlock{Txs: []*wire.Tx{cb, parent}})
	if err != nil {
		t.Fatal(err)
	}
	_ = pool.RemoveForBlockRaw(raw)
	if pool.ContainsTxID(txidDisplayHex(parent.TxHash())) {
		t.Fatal("mined parent should leave the pool")
	}
	if !pool.ContainsTxID(txidDisplayHex(child.TxHash())) {
		t.Fatal("unconfirmed child should stay after the parent is mined")
	}
}
