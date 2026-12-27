// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"dogego/wire"
)

// FeeRateKoinuPerKB maps RPC display txid to fee rate in koinu per kilobyte.
type FeeRateKoinuPerKB map[string]int64

// RemoveByTxID drops a pooled transaction by RPC display txid.
func (p *Pool) RemoveByTxID(displayTxid string) bool {
	p.mu.Lock()
	ok := p.removeByDisplayTxidLocked(displayTxid)
	p.mu.Unlock()
	if ok {
		p.notifyRemoved(displayTxid)
	}
	return ok
}

// mempoolLeafTxIDs returns txids that have no in-pool children (safe eviction leaves).
func (p *Pool) mempoolLeafTxIDs() ([]string, error) {
	_, _, children, err := p.spendEdges()
	if err != nil {
		return nil, err
	}
	var leaves []string
	for id, ch := range children {
		if len(ch) == 0 {
			leaves = append(leaves, id)
		}
	}
	return leaves, nil
}

// EvictLowestFeeRateLeaf removes one leaf transaction with the lowest known per-tx fee rate.
func (p *Pool) EvictLowestFeeRateLeaf(feeRates FeeRateKoinuPerKB) (string, error) {
	leaves, err := p.mempoolLeafTxIDs()
	if err != nil {
		return "", err
	}
	if len(leaves) == 0 {
		return "", nil
	}
	worst := leaves[0]
	worstRate := int64(math.MaxInt64)
	for _, id := range leaves {
		r := feeRates[id]
		if r < worstRate {
			worstRate = r
			worst = id
		}
	}
	if p.RemoveByTxID(worst) {
		return worst, nil
	}
	return "", nil
}

// EvictLowestAncestorFeeRateLeaf removes a leaf whose ancestor package has the lowest fee rate (koinu/kB).
func (p *Pool) EvictLowestAncestorFeeRateLeaf(feesKoinu map[string]int64, sizes map[string]int) (string, error) {
	worst, _, _, err := p.lowestAncestorFeeRateLeaf(feesKoinu, sizes, nil)
	if err != nil {
		return "", err
	}
	if worst != "" && p.RemoveByTxID(worst) {
		return worst, nil
	}
	return "", nil
}

// lowestAncestorFeeRateLeaf picks the leaf whose ancestor package has the lowest
// fee rate (koinu/kB), ignoring ids in skip. id is "" when no leaf can be scored.
func (p *Pool) lowestAncestorFeeRateLeaf(feesKoinu map[string]int64, sizes map[string]int, skip []string) (id string, pkg PackageStats, rate int64, err error) {
	leaves, err := p.mempoolLeafTxIDs()
	if err != nil {
		return "", PackageStats{}, 0, err
	}
	rate = math.MaxInt64
	for _, leaf := range leaves {
		if slices.Contains(skip, leaf) {
			continue
		}
		st, err := p.PackageStatsForTxID(leaf, feesKoinu, sizes)
		if err != nil || st.AncestorSize <= 0 {
			continue
		}
		r := p.MiningAncestorFeesKoinu(st, leaf) * 1000 / int64(st.AncestorSize)
		if r < rate {
			id, pkg, rate = leaf, st, r
		}
	}
	return id, pkg, rate, nil
}

// AddWithEviction stores rawTx, evicting lowest ancestor-package-fee leaves until there is room.
// The candidate must pay a higher feerate than every leaf it pushes out (Core
// TrimToSize drops the new tx itself otherwise), and each eviction raises the
// rolling minimum fee. Parents of the candidate are never evicted for it.
func (p *Pool) AddWithEviction(rawTx []byte, feesKoinu map[string]int64, sizes map[string]int) error {
	if len(rawTx) == 0 {
		return fmt.Errorf("empty tx")
	}
	tx, err := wire.DeserializeTx(rawTx)
	if err != nil {
		return err
	}
	candID := txidDisplayHex(tx.TxHash())
	candPkgFee := feesKoinu[candID]
	candSize := sizes[candID]
	if candSize <= 0 {
		candSize = len(rawTx)
	}
	// One 100 kB tx can need the room of several hundred small ones.
	const maxEvictions = 1024
	for attempt := 0; attempt <= maxEvictions; attempt++ {
		p.PruneExpired()
		err := p.add(rawTx, true)
		if err == nil {
			return nil
		}
		// Compare with the candidate size. A pool a few bytes under the cap is
		// not full by itself, and used to reject new txs without evicting.
		if errors.Is(err, ErrSpendConflict) || !p.NeedsEvictionFor(len(rawTx)) {
			return err
		}
		parents, _ := p.AdmissionAncestorTxIDs(tx)
		worst, pkg, rate, lerr := p.lowestAncestorFeeRateLeaf(feesKoinu, sizes, parents)
		if lerr != nil || worst == "" {
			return err
		}
		// Compare before removing: the package stats of a removed tx are gone.
		if candRate := candPkgFee * 1000 / int64(candSize); candPkgFee > 0 && candRate <= rate {
			return fmt.Errorf("mempool full: feerate %d <= lowest pooled %d", candRate, rate)
		}
		if !p.RemoveByTxID(worst) {
			continue // left the pool meanwhile, so there may be room now
		}
		p.trackPackageRemoved(pkg.AncestorFeesKoinu, pkg.AncestorSize)
	}
	return fmt.Errorf("mempool full (%d): eviction limit reached", p.max)
}
