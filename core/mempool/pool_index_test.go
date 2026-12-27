// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"errors"
	"strings"
	"testing"

	"dogego/wire"
)

// indexTestTx is a test-only transaction. pad grows its size.
func indexTestTx(t *testing.T, prev [32]byte, vout uint32, pad int) (id string, hash [32]byte, raw []byte) {
	t.Helper()
	tx := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: vout, Script: make([]byte, pad), Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 1, PkScript: []byte{0x51}}, {Value: 2, PkScript: []byte{0x51}}},
	}
	raw, err := tx.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return TxIDDisplayHex(tx.TxHash()), tx.TxHash(), raw
}

func TestPoolIndexFollowsAddAndRemove(t *testing.T) {
	p := New(0)
	coin := [32]byte{1}
	aID, aHash, aRaw := indexTestTx(t, coin, 0, 0)
	bID, bHash, bRaw := indexTestTx(t, aHash, 1, 0)
	cID, _, cRaw := indexTestTx(t, bHash, 0, 0)
	for _, raw := range [][]byte{aRaw, bRaw, cRaw, bRaw} {
		if err := p.Add(raw); err != nil {
			t.Fatal(err)
		}
	}
	if want := len(aRaw) + len(bRaw) + len(cRaw); p.TotalBytes() != want {
		t.Fatalf("bytes %d want %d", p.TotalBytes(), want)
	}
	if got := p.SpenderOfOutpoint(aID, 1); got != bID {
		t.Fatalf("spender %q want %q", got, bID)
	}
	if p.SpendsOutpoint(aID, 0) {
		t.Fatal("output 0 is unspent")
	}
	if n, _ := p.MempoolAncestorCount(cID); n != 2 {
		t.Fatalf("ancestors %d want 2", n)
	}
	if n, _ := p.MempoolDescendantCount(aID); n != 2 {
		t.Fatalf("descendants %d want 2", n)
	}
	if removed, err := p.RemoveCluster(bID); err != nil || len(removed) != 2 {
		t.Fatalf("removed %v %v", removed, err)
	}
	if p.SpendsOutpoint(aID, 1) || p.TotalBytes() != len(aRaw) || p.Count() != 1 {
		t.Fatal("index kept removed transactions")
	}
	p.Clear()
	if p.SpendsOutpoint(TxIDDisplayHex(coin), 0) || p.TotalBytes() != 0 {
		t.Fatal("index kept cleared transactions")
	}
}

func TestAddWithEvictionByteCap(t *testing.T) {
	p := New(0)
	p.SetPolicy(1, 24) // 1 MB
	const pad = 300_000
	fees, sizes := map[string]int64{}, map[string]int{}
	ids := make([]string, 4)
	raws := make([][]byte, 4)
	for i := range ids {
		ids[i], _, raws[i] = indexTestTx(t, [32]byte{byte(i + 1)}, 0, pad)
		sizes[ids[i]] = len(raws[i])
	}
	fees[ids[0]], fees[ids[1]], fees[ids[2]] = 5_000_000, 1_000_000, 9_000_000
	for _, raw := range raws[:3] {
		if err := p.Add(raw); err != nil {
			t.Fatal(err)
		}
	}
	if p.IsFull() {
		t.Fatal("the pool is below its cap here. The candidate is what does not fit")
	}

	fees[ids[3]] = 500_000 // pays less than everything pooled
	if err := p.AddWithEviction(raws[3], fees, sizes); err == nil || !strings.Contains(err.Error(), "mempool full") {
		t.Fatalf("low fee candidate: %v", err)
	}
	if p.Count() != 3 {
		t.Fatal("a refused candidate evicted a better transaction")
	}

	fees[ids[3]] = 6_000_000
	if err := p.AddWithEviction(raws[3], fees, sizes); err != nil {
		t.Fatal(err)
	}
	if p.ContainsTxID(ids[1]) || !p.ContainsTxID(ids[3]) || p.Count() != 3 {
		t.Fatal("expected the lowest fee transaction to make room")
	}
	if p.MinRelayFeePerKB() == 0 {
		t.Fatal("eviction must raise the rolling minimum fee")
	}
}

func TestAddWithEvictionRefusesDoubleSpend(t *testing.T) {
	p := New(0)
	_, _, a := indexTestTx(t, [32]byte{1}, 0, 0)
	_, _, b := indexTestTx(t, [32]byte{1}, 0, 5)
	if err := p.AddWithEviction(a, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.AddWithEviction(b, nil, nil); !errors.Is(err, ErrSpendConflict) {
		t.Fatalf("got %v", err)
	}
}
