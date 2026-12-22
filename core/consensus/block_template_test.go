// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"testing"

	"dogego/mempool"
	"dogego/wire"
)

func TestSelectBlockTemplateTxsParentChild(t *testing.T) {
	var prev [32]byte
	prev[0] = 9
	// Test-only fixture: each 60 byte tx pays 1,000,000 koinu, well above the
	// 0.01 DOGE/kB block template floor (60,000 koinu for this size).
	view := stubFeeView{outpointKey(prev, 0): {Value: 10_000_000, PkScript: []byte{0x51}}}
	pool := mempool.New(10)
	parent := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 0, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 9_000_000, PkScript: []byte{0x51}}},
	}
	child := &wire.Tx{
		Version: 1,
		Vin: []wire.TxIn{{
			PrevHash: parent.TxHash(),
			PrevIdx:  0,
			Sequence: 0xffffffff,
		}},
		Vout: []wire.TxOut{{Value: 8_000_000, PkScript: []byte{0x52}}},
	}
	pr, _ := parent.Serialize()
	cr, _ := child.Serialize()
	_ = pool.Add(pr)
	_ = pool.Add(cr)
	sel, err := SelectBlockTemplateTxs(pool, view, MaxBlockWeight)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Txs) != 2 {
		t.Fatalf("selected %d want 2", len(sel.Txs))
	}
	if sel.TotalFees != 2_000_000 {
		t.Fatalf("fees %d want 2000000", sel.TotalFees)
	}
	if len(sel.Txs[1].Depends) != 1 || sel.Txs[1].Depends[0] != 1 {
		t.Fatalf("child depends %#v", sel.Txs[1].Depends)
	}
	if sel.Txs[0].Data == "" || sel.Txs[0].Fee != 1_000_000 {
		t.Fatalf("parent entry %#v", sel.Txs[0])
	}
}

// templateTestSpend is a test-only tx with one input and one output.
func templateTestSpend(prev [32]byte, vout uint32, outValue int64) *wire.Tx {
	return &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: vout, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: outValue, PkScript: []byte{0x51}}},
	}
}

// templateTestFloorFee is the lowest fee the block template accepts for n
// test-only txs of the templateTestSpend shape mined as one package.
func templateTestFloorFee(t *testing.T, n int) int64 {
	t.Helper()
	raw, err := templateTestSpend([32]byte{}, 0, 1).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return FeeForSize(uint64(DefaultBlockMinTxFeePerKB), n*len(raw))
}

func templateTestAdd(t *testing.T, pool *mempool.Pool, tx *wire.Tx) string {
	t.Helper()
	raw, err := tx.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Add(raw); err != nil {
		t.Fatal(err)
	}
	return txidDisplayFromLE(tx.TxHash())
}

func templateTestIDs(sel BlockTemplateSelection) map[string]int {
	out := make(map[string]int, len(sel.Txs))
	for i, tx := range sel.Txs {
		out[tx.TxID] = i
	}
	return out
}

// Core -blockmintxfee: a tx that pays the relay minimum but less than
// 0.01 DOGE/kB stays in the mempool and out of the block.
func TestSelectBlockTemplateTxsSkipsBelowBlockMinFee(t *testing.T) {
	var prevLow, prevOK [32]byte
	prevLow[0], prevOK[0] = 2, 3
	view := stubFeeView{
		outpointKey(prevLow, 0): {Value: 10_000_000, PkScript: []byte{0x51}},
		outpointKey(prevOK, 0):  {Value: 10_000_000, PkScript: []byte{0x51}},
	}
	pool := mempool.New(10)
	floor := templateTestFloorFee(t, 1)
	low := templateTestAdd(t, pool, templateTestSpend(prevLow, 0, 10_000_000-(floor-1))) // one koinu short
	ok := templateTestAdd(t, pool, templateTestSpend(prevOK, 0, 10_000_000-floor))
	sel, err := SelectBlockTemplateTxs(pool, view, MaxBlockWeight)
	if err != nil {
		t.Fatal(err)
	}
	ids := templateTestIDs(sel)
	if _, in := ids[ok]; !in {
		t.Fatal("tx paying exactly the block minimum must be selected")
	}
	if _, in := ids[low]; in {
		t.Fatal("tx below the block minimum must be left out")
	}
	if sel.TotalFees != floor {
		t.Fatalf("fees %d want %d", sel.TotalFees, floor)
	}
}

// A child that pays for itself and its parent pulls the low-fee parent into
// the block (CPFP), parent first.
func TestSelectBlockTemplateTxsChildPaysForLowFeeParent(t *testing.T) {
	var prev [32]byte
	prev[0] = 4
	view := stubFeeView{outpointKey(prev, 0): {Value: 10_000_000, PkScript: []byte{0x51}}}
	pool := mempool.New(10)
	parentTx := templateTestSpend(prev, 0, 10_000_000-1_000) // 1,000 koinu: far below the floor
	parent := templateTestAdd(t, pool, parentTx)
	// The child pays exactly what the two-tx package still owes.
	pairFloor := templateTestFloorFee(t, 2)
	child := templateTestAdd(t, pool, templateTestSpend(parentTx.TxHash(), 0, 10_000_000-pairFloor))
	sel, err := SelectBlockTemplateTxs(pool, view, MaxBlockWeight)
	if err != nil {
		t.Fatal(err)
	}
	ids := templateTestIDs(sel)
	pi, pIn := ids[parent]
	ci, cIn := ids[child]
	if !pIn || !cIn {
		t.Fatalf("selected %d want parent and child", len(sel.Txs))
	}
	if pi > ci {
		t.Fatal("parent must come before its child in the block")
	}
	if sel.TotalFees != pairFloor {
		t.Fatalf("fees %d want %d", sel.TotalFees, pairFloor)
	}
}

// A child that pays too little for the pair leaves both out.
func TestSelectBlockTemplateTxsLowFeeChainStaysOut(t *testing.T) {
	var prev [32]byte
	prev[0] = 5
	view := stubFeeView{outpointKey(prev, 0): {Value: 10_000_000, PkScript: []byte{0x51}}}
	pool := mempool.New(10)
	parentTx := templateTestSpend(prev, 0, 10_000_000-1_000)
	templateTestAdd(t, pool, parentTx)
	// One koinu short of what the two-tx package needs.
	templateTestAdd(t, pool, templateTestSpend(parentTx.TxHash(), 0, 10_000_000-(templateTestFloorFee(t, 2)-1)))
	sel, err := SelectBlockTemplateTxs(pool, view, MaxBlockWeight)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Txs) != 0 {
		t.Fatalf("selected %d want 0", len(sel.Txs))
	}
}

// Core -blockmintxfee=0 mines every tx the mempool accepted.
func TestSelectBlockTemplateTxsZeroFloorTakesLowFee(t *testing.T) {
	orig := BlockMinTxFeePerKB()
	t.Cleanup(func() { SetBlockMinTxFeePerKB(orig) })
	SetBlockMinTxFeePerKB(0)
	var prev [32]byte
	prev[0] = 6
	view := stubFeeView{outpointKey(prev, 0): {Value: 10_000_000, PkScript: []byte{0x51}}}
	pool := mempool.New(10)
	templateTestAdd(t, pool, templateTestSpend(prev, 0, 10_000_000-1_000))
	sel, err := SelectBlockTemplateTxs(pool, view, MaxBlockWeight)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Txs) != 1 || sel.TotalFees != 1_000 {
		t.Fatalf("selected %d fees %d want 1 and 1000", len(sel.Txs), sel.TotalFees)
	}
}

// A tx whose input cannot be resolved has no known fee and cannot be checked
// for a block. It stays out, and so does the tx that spends it.
func TestSelectBlockTemplateTxsSkipsUnresolvedInputs(t *testing.T) {
	var prevKnown, prevMissing [32]byte
	prevKnown[0], prevMissing[0] = 7, 8
	view := stubFeeView{outpointKey(prevKnown, 0): {Value: 10_000_000, PkScript: []byte{0x51}}}
	pool := mempool.New(10)
	known := templateTestAdd(t, pool, templateTestSpend(prevKnown, 0, 9_000_000))
	orphanTx := templateTestSpend(prevMissing, 0, 9_000_000)
	templateTestAdd(t, pool, orphanTx)
	templateTestAdd(t, pool, templateTestSpend(orphanTx.TxHash(), 0, 8_000_000))
	sel, err := SelectBlockTemplateTxs(pool, view, MaxBlockWeight)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Txs) != 1 || sel.Txs[0].TxID != known {
		t.Fatalf("selected %d want only the tx with a resolved input", len(sel.Txs))
	}
}

// Core takes the best package first. A high-fee parent is mined alone, and
// the low-fee sibling parent plus the child that spends both are then judged
// without it. An order that starts from the child would let the high-fee
// parent carry them over the floor.
func TestSelectMinerPackagesHighFeeParentDoesNotCarryLowFeeSibling(t *testing.T) {
	g := MinerPackageGraph{
		Parents: map[string][]string{"rich": nil, "poor": nil, "child": {"rich", "poor"}},
		Fees:    map[string]int64{"rich": 1_000_000, "poor": 0, "child": 0},
		Sizes:   map[string]int{"rich": 100, "poor": 100, "child": 100},
	}
	var order []string
	SelectMinerPackages(g, uint64(DefaultBlockMinTxFeePerKB), func(pkg []string) bool {
		order = append(order, pkg...)
		return true
	})
	if len(order) != 1 || order[0] != "rich" {
		t.Fatalf("selected %v want only rich", order)
	}
}

// A package that does not fit is skipped, and a tx from it is taken later as
// a smaller package once its parent is in the block.
func TestSelectMinerPackagesRetriesAfterParentIsMined(t *testing.T) {
	g := MinerPackageGraph{
		Parents: map[string][]string{"parent": nil, "child": {"parent"}},
		Fees:    map[string]int64{"parent": 200_000, "child": 900_000},
		Sizes:   map[string]int{"parent": 100, "child": 100},
	}
	var got [][]string
	SelectMinerPackages(g, uint64(DefaultBlockMinTxFeePerKB), func(pkg []string) bool {
		if len(pkg) > 1 {
			return false // test-only rule: only single-tx packages fit
		}
		got = append(got, pkg)
		return true
	})
	if len(got) != 2 || got[0][0] != "parent" || got[1][0] != "child" {
		t.Fatalf("selected %v want parent then child", got)
	}
}

func TestSelectBlockTemplateTxsPrioritisedChildBoostsParent(t *testing.T) {
	var prev [32]byte
	prev[0] = 8
	view := stubFeeView{outpointKey(prev, 0): {Value: 10_000, PkScript: []byte{0x51}}}
	pool := mempool.New(10)
	parent := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 0, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 9000, PkScript: []byte{0x51}}},
	}
	child := &wire.Tx{
		Version: 1,
		Vin: []wire.TxIn{{
			PrevHash: parent.TxHash(),
			PrevIdx:  0,
			Sequence: 0xffffffff,
		}},
		Vout: []wire.TxOut{{Value: 8990, PkScript: []byte{0x52}}},
	}
	pr, _ := parent.Serialize()
	cr, _ := child.Serialize()
	_ = pool.Add(pr)
	_ = pool.Add(cr)
	childID := txidDisplayFromLE(child.TxHash())
	if err := pool.AddFeeDelta(childID, 100_000_000); err != nil {
		t.Fatal(err)
	}
	sel, err := SelectBlockTemplateTxs(pool, view, MaxBlockWeight)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Txs) != 2 {
		t.Fatalf("selected %d want 2 (prioritised child should pull parent)", len(sel.Txs))
	}
	// The priority delta orders the package. It is not money, so the coinbase
	// can only claim the 1,000 + 10 koinu the two txs really pay.
	if sel.TotalFees != 1_010 {
		t.Fatalf("fees %d want 1010 (real fees, no priority delta)", sel.TotalFees)
	}
	for _, tx := range sel.Txs {
		if tx.Fee > 1_000 {
			t.Fatalf("tx %s fee %d includes the priority delta", tx.TxID, tx.Fee)
		}
	}
}

func TestBlockAndRelayFeeDefaultsMatchCore(t *testing.T) {
	// Dogecoin Core policy.h and wallet.h, with RECOMMENDED_MIN_TX_FEE = COIN / 100.
	if DefaultMinRelayTxFeePerKB != 100_000 {
		t.Fatalf("min relay %d want 100000 (0.001 DOGE/kB)", DefaultMinRelayTxFeePerKB)
	}
	if DefaultIncrementalRelayFeePerKB != 10_000 {
		t.Fatalf("incremental relay %d want 10000 (0.0001 DOGE/kB)", DefaultIncrementalRelayFeePerKB)
	}
	if DefaultWalletIncrementalRelayFeePerKB != 100_000 {
		t.Fatalf("wallet incremental %d want 100000 (0.001 DOGE/kB)", DefaultWalletIncrementalRelayFeePerKB)
	}
	if DefaultBlockMinTxFeePerKB != 1_000_000 {
		t.Fatalf("block min tx fee %d want 1000000 (0.01 DOGE/kB)", DefaultBlockMinTxFeePerKB)
	}
}

func TestSelectBlockTemplateTxsRespectsWeight(t *testing.T) {
	var prev [32]byte
	prev[0] = 1
	view := stubFeeView{outpointKey(prev, 0): {Value: 1_000_000, PkScript: []byte{0x51}}}
	pool := mempool.New(10)
	tx := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 0, Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{Value: 900_000, PkScript: []byte{0x51}}},
	}
	raw, _ := tx.Serialize()
	_ = pool.Add(raw)
	sel, err := SelectBlockTemplateTxs(pool, view, coinbaseTemplateWeight)
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Txs) != 0 {
		t.Fatalf("expected none, got %d", len(sel.Txs))
	}
}
