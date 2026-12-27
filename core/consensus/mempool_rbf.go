// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"errors"
	"fmt"

	"dogego/wire"
)

// MempoolRBFPool extends conflict detection with spender lookup and cluster removal for BIP125.
type MempoolRBFPool interface {
	MempoolConflictPool
	SpenderOfOutpoint(rpcPrevTxid string, vout uint32) string
	RemoveCluster(displayTxid string) ([]string, error)
	GetRawByTxID(rpcTxid string) ([]byte, error)
}

// MempoolRBFGraphPool adds descendant counts for BIP125 package limits.
type MempoolRBFGraphPool interface {
	MempoolRBFPool
	MempoolDescendantCount(displayTxid string) (int, error)
}

// mempoolDescendantLister and mempoolAncestorLister are optional pool features used to
// price the whole eviction set and to spot replacements that spend what they evict.
type mempoolDescendantLister interface {
	MempoolDescendantTxIDs(displayTxid string) ([]string, error)
}

type mempoolAncestorLister interface {
	AdmissionAncestorTxIDs(tx *wire.Tx) ([]string, error)
}

// ErrRBFInsufficientFee is returned when a replacement pays less than a conflicting mempool tx.
var ErrRBFInsufficientFee = fmt.Errorf("consensus: insufficient fee for BIP125 replacement")

// ErrRBFNotReplaceable is returned when a mempool conflict does not signal BIP125 replaceability.
var ErrRBFNotReplaceable = fmt.Errorf("consensus: conflicting transaction is not BIP125-replaceable")

// ErrRBFTxTooManyDescendants is returned when a replacement would exceed the mempool descendant limit.
var ErrRBFTxTooManyDescendants = fmt.Errorf("consensus: BIP125 replacement exceeds descendant limit")

// ErrRBFTooManyConflicts is returned when a replacement would evict more than the BIP125 rule-5 limit.
var ErrRBFTooManyConflicts = fmt.Errorf("consensus: BIP125 replacement conflicts with too many transactions")

// ErrRBFNewUnconfirmedInput is returned when a replacement adds an unconfirmed input not spent by a
// directly conflicting transaction (BIP125 rule 2).
var ErrRBFNewUnconfirmedInput = fmt.Errorf("consensus: BIP125 replacement adds a new unconfirmed input")

// ErrSpendsConflictingTx is returned when a replacement spends an output of a tx it would evict.
var ErrSpendsConflictingTx = fmt.Errorf("consensus: bad-txns-spends-conflicting-tx")

// MaxRBFReplacementCandidates matches Core MAX_REPLACEMENT_CANDIDATES (BIP125 rule 5).
const MaxRBFReplacementCandidates = 100

// TryResolveMempoolRBFConflicts removes the conflicts of tx when it satisfies the replacement
// rules. Admission calls it only after signatures and all other checks have passed.
func TryResolveMempoolRBFConflicts(tx *wire.Tx, pool MempoolRBFPool, view PrevOutView, fullRBF bool) error {
	conflicts, err := planMempoolRBF(tx, pool, view, fullRBF)
	if err != nil {
		return err
	}
	for _, id := range conflicts {
		// A conflict may already be gone as a descendant of another conflict.
		_, _ = pool.RemoveCluster(id)
	}
	return nil
}

// planMempoolRBF applies the Core replacement rules (AcceptToMemoryPoolWorker) and returns the
// directly conflicting txids, or none when nothing conflicts. It never changes the pool, so a
// replacement that later fails a fee, maturity or signature check cannot push out a valid tx.
// Unless fullRBF is true, every conflict must signal BIP125 replaceability via nSequence.
func planMempoolRBF(tx *wire.Tx, pool MempoolRBFPool, view PrevOutView, fullRBF bool) ([]string, error) {
	if tx == nil || pool == nil {
		return nil, fmt.Errorf("consensus: nil tx or pool")
	}
	conflicts := make(map[string]struct{})
	for i := range tx.Vin {
		in := &tx.Vin[i]
		if IsNullOutpoint(in) {
			continue
		}
		if spender := pool.SpenderOfOutpoint(txidDisplayFromLE(in.PrevHash), in.PrevIdx); spender != "" {
			conflicts[spender] = struct{}{}
		}
	}
	if len(conflicts) == 0 {
		return nil, nil
	}
	pooled := func(id string) (*wire.Tx, error) {
		raw, err := pool.GetRawByTxID(id)
		if err != nil {
			return nil, err
		}
		return wire.DeserializeTx(raw)
	}
	direct := make(map[string]*wire.Tx, len(conflicts))
	for id := range conflicts {
		old, err := pooled(id)
		if err != nil {
			return nil, ErrRBFNotReplaceable
		}
		if !fullRBF && !wire.IsBIP125Replaceable(old) {
			return nil, fmt.Errorf("%w (%s)", ErrRBFNotReplaceable, id)
		}
		direct[id] = old
	}
	if lister, ok := pool.(mempoolAncestorLister); ok {
		ancestors, err := lister.AdmissionAncestorTxIDs(tx)
		if err != nil {
			return nil, err
		}
		for _, id := range ancestors {
			if _, bad := conflicts[id]; bad {
				return nil, fmt.Errorf("%w (%s)", ErrSpendsConflictingTx, id)
			}
		}
	}
	if graphPool, ok := pool.(MempoolRBFGraphPool); ok {
		for id := range conflicts {
			if n, err := graphPool.MempoolDescendantCount(id); err == nil && n > DefaultMaxMempoolDescendants {
				return nil, fmt.Errorf("%w (conflict %s has %d)", ErrRBFTxTooManyDescendants, id, n)
			}
		}
		// BIP125 rule 5: total original transactions replaced (conflicts + their descendants) <= 100.
		if err := checkRBFConflictCount(conflicts, graphPool); err != nil {
			return nil, err
		}
	}
	if err := checkRBFNoNewUnconfirmedInputs(tx, direct, pool); err != nil {
		return nil, err
	}

	newFee, err := TxFee(tx, view)
	if errors.Is(err, ErrMissingPrevout) {
		return nil, err
	}
	newSize := int64(len(tx.SerializeForHash()))
	if err != nil || newFee < 0 || newSize <= 0 {
		return nil, ErrRBFInsufficientFee
	}
	// The replacement is judged on its own fee. Counting its unconfirmed parents let a
	// replacement pass without paying more than the tx it evicts.
	newRate := newFee * 1000 / newSize
	replaced := make(map[string]struct{}, len(direct))
	for id, old := range direct {
		oldFee, err := TxFee(old, view)
		if err != nil || oldFee < 0 {
			return nil, ErrRBFInsufficientFee
		}
		if oldRate := oldFee * 1000 / int64(len(old.SerializeForHash())); newRate <= oldRate {
			return nil, fmt.Errorf("%w: feerate %d <= conflict %d", ErrRBFInsufficientFee, newRate, oldRate)
		}
		replaced[id] = struct{}{}
		if lister, ok := pool.(mempoolDescendantLister); ok {
			desc, err := lister.MempoolDescendantTxIDs(id)
			if err != nil {
				return nil, ErrRBFInsufficientFee
			}
			for _, d := range desc {
				replaced[d] = struct{}{}
			}
		}
	}
	// A tx that descends from two conflicts is evicted once, so it is charged once.
	var replacedFees int64
	for id := range replaced {
		old, err := pooled(id)
		if err != nil {
			continue // left the pool meanwhile
		}
		fee, err := TxFee(old, view)
		if err != nil || fee < 0 {
			return nil, ErrRBFInsufficientFee
		}
		replacedFees += fee
	}
	if need := replacedFees + FeeForSize(IncrementalRelayFeePerKB(), int(newSize)); newFee < need {
		return nil, fmt.Errorf("%w: need %d koinu, have %d", ErrRBFInsufficientFee, need, newFee)
	}
	out := make([]string, 0, len(direct))
	for id := range direct {
		out = append(out, id)
	}
	return out, nil
}

// checkRBFConflictCount enforces BIP125 rule 5: the number of original transactions to be
// replaced (each conflict plus its in-mempool descendants) must not exceed 100.
func checkRBFConflictCount(conflicts map[string]struct{}, graphPool MempoolRBFGraphPool) error {
	total := 0
	for spender := range conflicts {
		total++ // the conflict itself
		if n, err := graphPool.MempoolDescendantCount(spender); err == nil && n > 0 {
			total += n
		}
		if total > MaxRBFReplacementCandidates {
			return fmt.Errorf("%w (%d > %d)", ErrRBFTooManyConflicts, total, MaxRBFReplacementCandidates)
		}
	}
	return nil
}

// checkRBFNoNewUnconfirmedInputs enforces BIP125 rule 2 the way Core does: an input from a
// pooled parent is allowed only when a direct conflict spends the same parent transaction
// (any output of it, Core setConflictsParents).
func checkRBFNoNewUnconfirmedInputs(tx *wire.Tx, direct map[string]*wire.Tx, pool MempoolRBFPool) error {
	parents := make(map[[32]byte]struct{})
	for _, old := range direct {
		for i := range old.Vin {
			parents[old.Vin[i].PrevHash] = struct{}{}
		}
	}
	for i := range tx.Vin {
		in := &tx.Vin[i]
		if IsNullOutpoint(in) {
			continue
		}
		if _, ok := parents[in.PrevHash]; ok {
			continue
		}
		parentID := txidDisplayFromLE(in.PrevHash)
		if raw, err := pool.GetRawByTxID(parentID); err == nil && len(raw) > 0 {
			return fmt.Errorf("%w (%s)", ErrRBFNewUnconfirmedInput, rpcOutpointKey(parentID, in.PrevIdx))
		}
	}
	return nil
}
