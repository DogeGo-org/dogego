// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package node

import (
	"path/filepath"
	"testing"

	"dogego/chain"
	"dogego/mempool"
	"dogego/pow"
	"dogego/store"
	"dogego/wire"
)

func TestDropMempoolTxsAlreadyInChainKeepsChild(t *testing.T) {
	dir := t.TempDir()
	p, err := chain.ParamsFor(chain.RebootTestnet)
	if err != nil {
		t.Fatal(err)
	}
	g80, err := pow.Header80FromParams(p)
	if err != nil {
		t.Fatal(err)
	}
	genesisRaw := store.MakeTestBlockRaw(t, g80[:])
	j, err := store.OpenHeaderJournal(filepath.Join(dir, "headers.bin"), genesisRaw[:80])
	if err != nil {
		t.Fatal(err)
	}
	rs, err := store.OpenRawBlockStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := store.OpenTxIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ix.Close() })
	rs.EnableTxIndexing(ix, true)
	genID := pow.BlockHashLE(genesisRaw[:80])
	if err := rs.Put(genID, genesisRaw); err != nil {
		t.Fatal(err)
	}

	parent := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: [32]byte{0xcc}, PrevIdx: 0, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 3_000_000, PkScript: []byte{0x51}}},
	}
	child := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: parent.TxHash(), PrevIdx: 0, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 2_000_000, PkScript: []byte{0x52}}},
	}
	parentRaw, err := parent.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	childRaw, err := child.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	parentID := mempool.TxIDDisplayHex(parent.TxHash())
	childID := mempool.TxIDDisplayHex(child.TxHash())

	prev, _ := j.ReadHeaderAt(0)
	hdr := append([]byte(nil), prev...)
	copy(hdr[4:36], genID[:])
	hdr[76] ^= 1
	body := makeTestBlockWithTxs(t, hdr, []*wire.Tx{testCoinbaseTx(t), parent})
	id := pow.BlockHashLE(body[:80])
	if err := j.AppendHeaders([][]byte{body[:80]}); err != nil {
		t.Fatal(err)
	}
	if err := rs.Put(id, body); err != nil {
		t.Fatal(err)
	}
	if _, _, lerr := ix.Lookup(parentID); lerr != nil {
		t.Fatalf("parent should be indexed after Put: %v", lerr)
	}

	pool := mempool.New(10)
	if err := pool.Add(parentRaw); err != nil {
		t.Fatal(err)
	}
	if err := pool.Add(childRaw); err != nil {
		t.Fatal(err)
	}

	bs := NewBlockStoreCtx(j, nil, p, rs, ix, store.NewUtxoCache())
	n := dropMempoolTxsAlreadyInChain(bs, pool, nil)
	if n < 1 {
		t.Fatalf("expected sweep to drop the confirmed parent, got %d", n)
	}
	if pool.ContainsTxID(parentID) {
		t.Fatal("confirmed parent should leave the pool")
	}
	if !pool.ContainsTxID(childID) {
		t.Fatal("child spending a confirmed output should stay in the pool")
	}
}
