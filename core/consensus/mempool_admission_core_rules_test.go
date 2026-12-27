// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"errors"
	"testing"

	"dogego/wire"
)

// All transactions here spend test-only coins from newAdmissionCostFixture.

const (
	testRBFSequence   = wire.MaxBIP125RBFSequence
	testFinalSequence = 0xffffffff
)

func (f *admissionCostFixture) accept(tx *wire.Tx, raw []byte) error {
	return AcceptMempoolTxWithOrphans(raw, tx, f.pool, nil, f.adm, "")
}

func (f *admissionCostFixture) mustAccept(t *testing.T, tx *wire.Tx, raw []byte) string {
	t.Helper()
	if err := f.accept(tx, raw); err != nil {
		t.Fatal(err)
	}
	return txidDisplayFromLE(tx.TxHash())
}

// A second copy of a pooled tx must not be judged as a replacement of itself.
func TestAdmissionSecondCopyIsAlreadyInMempool(t *testing.T) {
	f := newAdmissionCostFixture(t)
	parent, parentRaw := f.spend(t, f.coin(1), 9*KoinuPerCoin, testRBFSequence)
	f.mustAccept(t, parent, parentRaw)
	child, childRaw := f.spend(t, parent.TxHash(), 8*KoinuPerCoin, testRBFSequence)
	f.mustAccept(t, child, childRaw)
	for _, raw := range [][]byte{parentRaw, childRaw} {
		tx, err := wire.DeserializeTx(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.accept(tx, raw); !errors.Is(err, ErrTxInMempool) {
			t.Fatalf("second copy: %v", err)
		}
	}
	if f.pool.Count() != 2 {
		t.Fatalf("pool has %d txs, want 2", f.pool.Count())
	}
}

// Core evicts only after all checks pass, so an unsigned replacement cannot remove a payment.
func TestInvalidReplacementKeepsOriginal(t *testing.T) {
	f := newAdmissionCostFixture(t)
	coin := f.coin(1)
	old, oldRaw := f.spend(t, coin, 9*KoinuPerCoin, testRBFSequence)
	oldID := f.mustAccept(t, old, oldRaw)

	bad, _ := f.spend(t, coin, 8*KoinuPerCoin, testRBFSequence)
	bad.Vin[0].Script = append([]byte(nil), old.Vin[0].Script...) // signature of another tx
	badRaw, err := bad.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.accept(bad, badRaw); err == nil {
		t.Fatal("badly signed replacement accepted")
	}
	if !f.pool.ContainsTxID(oldID) {
		t.Fatal("badly signed replacement removed the original")
	}

	good, goodRaw := f.spend(t, coin, 8*KoinuPerCoin, testRBFSequence)
	if err := CheckMempoolTxAdmission(good, f.adm); err != nil {
		t.Fatal(err)
	}
	if !f.pool.ContainsTxID(oldID) {
		t.Fatal("dry run removed the original")
	}
	goodID := f.mustAccept(t, good, goodRaw)
	if f.pool.ContainsTxID(oldID) || !f.pool.ContainsTxID(goodID) {
		t.Fatal("valid replacement did not replace the original")
	}
}

// The fee of an unconfirmed parent does not help a replacement (Core uses its own fee).
func TestReplacementJudgedOnOwnFee(t *testing.T) {
	f := newAdmissionCostFixture(t)
	parent, parentRaw := f.spend(t, f.coin(1), 5*KoinuPerCoin, testFinalSequence) // pays 5 DOGE
	f.mustAccept(t, parent, parentRaw)
	old, oldRaw := f.spend(t, parent.TxHash(), 4*KoinuPerCoin, testRBFSequence) // pays 1 DOGE
	oldID := f.mustAccept(t, old, oldRaw)

	cheaper, cheaperRaw := f.spend(t, parent.TxHash(), 4*KoinuPerCoin+KoinuPerCoin/2, testRBFSequence)
	if err := f.accept(cheaper, cheaperRaw); !errors.Is(err, ErrRBFInsufficientFee) {
		t.Fatalf("cheaper replacement: %v", err)
	}
	if !f.pool.ContainsTxID(oldID) {
		t.Fatal("original gone")
	}
}

func TestReplacementMustNotSpendWhatItEvicts(t *testing.T) {
	f := newAdmissionCostFixture(t)
	coin := f.coin(1)
	old, oldRaw := f.spend(t, coin, 9*KoinuPerCoin, testRBFSequence)
	f.mustAccept(t, old, oldRaw)
	tx := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: coin, Sequence: testRBFSequence}, {PrevHash: old.TxHash(), Sequence: testRBFSequence}},
		Vout:    []wire.TxOut{{Value: 10 * KoinuPerCoin, PkScript: f.pk}},
	}
	if _, err := planMempoolRBF(tx, f.pool, f.adm.View, false); !errors.Is(err, ErrSpendsConflictingTx) {
		t.Fatalf("got %v", err)
	}
}

// Core allows chains of 25 unconfirmed transactions, counting the new one.
func TestAncestorLimitCountsTheTransactionItself(t *testing.T) {
	f := newAdmissionCostFixture(t)
	prev, val := f.coin(1), int64(9*KoinuPerCoin)
	for i := 1; i <= DefaultMaxMempoolAncestors+1; i++ {
		tx, raw := f.spend(t, prev, val, testFinalSequence)
		err := f.accept(tx, raw)
		if i <= DefaultMaxMempoolAncestors && err != nil {
			t.Fatalf("tx %d of the chain: %v", i, err)
		}
		if i > DefaultMaxMempoolAncestors && err == nil {
			t.Fatalf("tx %d accepted, limit is %d", i, DefaultMaxMempoolAncestors)
		}
		prev, val = tx.TxHash(), val-KoinuPerCoin/10
	}
}

// Pay-to-pubkey outputs and inputs are standard in Core.
func TestPayToPubKeyRelays(t *testing.T) {
	f := newAdmissionCostFixture(t)
	tx, _ := f.spend(t, f.coin(1), 9*KoinuPerCoin, testFinalSequence)
	tx.Vout[0].PkScript = append(append([]byte{33}, f.pubC...), 0xac)
	if err := IsStandardTx(tx, DefaultStandardPolicy(), DustRelayFeePerKB); err != nil {
		t.Fatalf("output: %v", err)
	}
	raw, err := tx.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.pool.Add(raw); err != nil {
		t.Fatal(err)
	}
	spend, _ := f.spend(t, tx.TxHash(), 8*KoinuPerCoin, testFinalSequence)
	if err := AreInputsStandard(spend, f.adm.View); err != nil {
		t.Fatalf("input: %v", err)
	}
}

// Admission must not look up the coins of the whole pool. At 2,000 pooled txs that cost about
// 6,000 lookups per tx, for every peer that offered it.
func TestAdmissionCostDoesNotGrowWithPool(t *testing.T) {
	f := newAdmissionCostFixture(t)
	f.fill(t, 300)
	tx, raw := f.spend(t, f.coin(5000), 9*KoinuPerCoin, testFinalSequence)
	f.coins.lookups = 0
	f.mustAccept(t, tx, raw)
	if f.coins.lookups > 50 {
		t.Fatalf("%d coin lookups for one tx with 300 pooled", f.coins.lookups)
	}
}
