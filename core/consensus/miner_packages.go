// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"container/heap"
	"slices"
)

// MinerPackageGraph describes pooled transactions for package selection.
// Sizes lists every transaction that may be selected. A parent that has no
// Sizes entry is treated as already confirmed.
type MinerPackageGraph struct {
	Parents map[string][]string // in-mempool parents per txid
	Fees    map[string]int64    // modified fee in koinu (fee plus prioritisetransaction delta)
	Sizes   map[string]int      // serialized size in bytes
}

type minerPackageItem struct {
	id   string
	fee  int64
	size int
}

// minerPackageHeap orders packages like Core CompareModifiedEntry: highest
// package feerate first, txid as the tie break.
type minerPackageHeap []minerPackageItem

func (h minerPackageHeap) Len() int { return len(h) }

func (h minerPackageHeap) Less(i, j int) bool {
	a, b := h[i], h[j]
	f1 := float64(a.fee) * float64(b.size)
	f2 := float64(b.fee) * float64(a.size)
	if f1 != f2 {
		return f1 > f2
	}
	return a.id < b.id
}

func (h minerPackageHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *minerPackageHeap) Push(x any) { *h = append(*h, x.(minerPackageItem)) }

func (h *minerPackageHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

// SelectMinerPackages walks g in the order of Core BlockAssembler::addPackageTxs.
// A package is a transaction plus its ancestors that are not yet in the block.
// The package with the highest feerate is taken first, and selection stops at
// the first best package that pays less than floorPerKB (Core -blockmintxfee),
// because every remaining package pays less still.
//
// accept receives each package in block order (ancestors first). Returning
// false means the package does not fit: it is left out, and its transactions
// are only considered again as part of a smaller package once some of their
// ancestors are in the block.
func SelectMinerPackages(g MinerPackageGraph, floorPerKB uint64, accept func(pkg []string) bool) {
	if len(g.Sizes) == 0 || accept == nil {
		return
	}
	parents := make(map[string][]string, len(g.Sizes))
	children := make(map[string][]string, len(g.Sizes))
	for id, size := range g.Sizes {
		if size <= 0 {
			continue
		}
		var own []string
		for _, pid := range g.Parents[id] {
			if pid == id || g.Sizes[pid] <= 0 || slices.Contains(own, pid) {
				continue
			}
			own = append(own, pid)
			children[pid] = append(children[pid], id)
		}
		parents[id] = own
	}
	inBlock := make(map[string]bool, len(parents))

	// pendingAncestors lists the transitive parents of id that are not in the block.
	pendingAncestors := func(id string) []string {
		var out []string
		seen := map[string]bool{id: true}
		stack := append([]string(nil), parents[id]...)
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[cur] || inBlock[cur] {
				continue
			}
			seen[cur] = true
			out = append(out, cur)
			stack = append(stack, parents[cur]...)
		}
		return out
	}

	pkgFee := make(map[string]int64, len(parents))
	pkgSize := make(map[string]int, len(parents))
	ancCount := make(map[string]int, len(parents))
	h := make(minerPackageHeap, 0, len(parents))
	for id := range parents {
		fee, size := g.Fees[id], g.Sizes[id]
		anc := pendingAncestors(id)
		for _, a := range anc {
			fee += g.Fees[a]
			size += g.Sizes[a]
		}
		pkgFee[id], pkgSize[id], ancCount[id] = fee, size, len(anc)
		h = append(h, minerPackageItem{id: id, fee: fee, size: size})
	}
	heap.Init(&h)

	for h.Len() > 0 {
		it := heap.Pop(&h).(minerPackageItem)
		if inBlock[it.id] || it.fee != pkgFee[it.id] || it.size != pkgSize[it.id] {
			continue // stale: an ancestor was mined after this entry was queued
		}
		if it.fee < FeeForSize(floorPerKB, it.size) {
			return
		}
		pkg := append(pendingAncestors(it.id), it.id)
		// A tx always has more ancestors than any one of them, so ancestor
		// count gives a valid block order (Core SortForBlock).
		slices.SortFunc(pkg, func(a, b string) int {
			if ancCount[a] != ancCount[b] {
				return ancCount[a] - ancCount[b]
			}
			return cmpString(a, b)
		})
		if !accept(pkg) {
			continue
		}
		for _, id := range pkg {
			inBlock[id] = true
		}
		// Descendants no longer carry the mined transactions in their package.
		touched := make(map[string]bool)
		for _, id := range pkg {
			seen := map[string]bool{id: true}
			queue := append([]string(nil), children[id]...)
			for head := 0; head < len(queue); head++ {
				d := queue[head]
				if seen[d] {
					continue
				}
				seen[d] = true
				queue = append(queue, children[d]...)
				if inBlock[d] {
					continue
				}
				pkgFee[d] -= g.Fees[id]
				pkgSize[d] -= g.Sizes[id]
				touched[d] = true
			}
		}
		for d := range touched {
			heap.Push(&h, minerPackageItem{id: d, fee: pkgFee[d], size: pkgSize[d]})
		}
	}
}
