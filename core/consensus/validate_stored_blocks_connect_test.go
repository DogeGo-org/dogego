// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"path/filepath"
	"strings"
	"testing"

	"dogego/chain"
	"dogego/pow"
	"dogego/primitives"
	"dogego/store"
	"dogego/wire"
)

func TestValidateStoredBlockBodiesConnectsWithNilCallerUtxo(t *testing.T) {
	j, rs, ix := storeRebootChain(t, 2)
	if err := ValidateStoredBlockBodies(j, rs, ix, nil, chain.RebootTestnet, 0, 2); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStoredBlockBodiesRejectsMissingPrevout(t *testing.T) {
	dir := t.TempDir()
	gen, err := chain.RebootTestnetGenesisBlockRaw()
	if err != nil {
		t.Fatal(err)
	}
	j, err := store.OpenHeaderJournal(filepath.Join(dir, "headers.bin"), gen[:80])
	if err != nil {
		t.Fatal(err)
	}
	rs, err := store.OpenRawBlockStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rs.Close() })
	ix, err := store.OpenTxIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ix.Close() })
	rs.EnableTxIndexing(ix, true)
	genID := pow.BlockHashLE(gen[:80])
	if err := rs.Put(genID, gen); err != nil {
		t.Fatal(err)
	}
	spend, spendID, err := minedMissingPrevoutBlock(genID)
	if err != nil {
		t.Fatal(err)
	}
	if err := j.AppendHeaders([][]byte{spend[:80]}); err != nil {
		t.Fatal(err)
	}
	if err := rs.Put(spendID, spend); err != nil {
		t.Fatal(err)
	}
	err = ValidateStoredBlockBodies(j, rs, ix, nil, chain.RebootTestnet, 0, 1)
	if err == nil || !strings.Contains(err.Error(), "inputs unavailable") {
		t.Fatalf("missing prevout: %v", err)
	}
}

func storeRebootChain(t *testing.T, tip int64) (*store.HeaderJournal, *store.RawBlockStore, *store.TxIndex) {
	t.Helper()
	dir := t.TempDir()
	gen, err := chain.RebootTestnetGenesisBlockRaw()
	if err != nil {
		t.Fatal(err)
	}
	j, err := store.OpenHeaderJournal(filepath.Join(dir, "headers.bin"), gen[:80])
	if err != nil {
		t.Fatal(err)
	}
	rs, err := store.OpenRawBlockStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rs.Close() })
	ix, err := store.OpenTxIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ix.Close() })
	rs.EnableTxIndexing(ix, true)
	if err := rs.Put(pow.BlockHashLE(gen[:80]), gen); err != nil {
		t.Fatal(err)
	}
	prev := pow.BlockHashLE(gen[:80])
	var headers [][]byte
	for h := int64(1); h <= tip; h++ {
		raw, id, err := minimalChainedBlockRaw(prev, 1747000000+uint32(h)*60, 2139303+uint32(h))
		if err != nil {
			t.Fatal(err)
		}
		headers = append(headers, raw[:80])
		if err := rs.Put(id, raw); err != nil {
			t.Fatal(err)
		}
		prev = id
	}
	if len(headers) > 0 {
		if err := j.AppendHeaders(headers); err != nil {
			t.Fatal(err)
		}
	}
	return j, rs, ix
}

// minedMissingPrevoutBlock is a test-only block whose only non-coinbase tx spends an outpoint that does not exist.
func minedMissingPrevoutBlock(prev [32]byte) ([]byte, [32]byte, error) {
	coinbase := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: [32]byte{}, PrevIdx: 0xffffffff, Script: []byte{2, 1}}},
		Vout:    []wire.TxOut{{Value: 50e8, PkScript: []byte{0x51}}},
	}
	var missing [32]byte
	missing[0] = 0x42
	spend := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: missing, PrevIdx: 0, Script: []byte{0x51}, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 1e8, PkScript: []byte{0x51}}},
	}
	cbRaw, err := coinbase.Serialize()
	if err != nil {
		return nil, [32]byte{}, err
	}
	spRaw, err := spend.Serialize()
	if err != nil {
		return nil, [32]byte{}, err
	}
	root := wire.BlockMerkleRoot([]*wire.Tx{coinbase, spend})
	hdr := primitives.BlockHeader{
		Version:    1,
		PrevBlock:  prev,
		MerkleRoot: root,
		Timestamp:  1747000060,
		Bits:       0x1e0ffff0,
		Nonce:      2139304,
	}
	h80 := hdr.EncodeWire80()
	var buf []byte
	buf = append(buf, h80[:]...)
	buf = append(buf, 2)
	buf = append(buf, cbRaw...)
	buf = append(buf, spRaw...)
	return buf, pow.BlockHashLE(h80[:]), nil
}
