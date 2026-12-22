// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"encoding/hex"
	"slices"

	"dogego/mempool"
)

// Coinbase template reservations (Core BlockAssembler::resetBlock).
const (
	coinbaseTemplateWeight  = 4000
	coinbaseTemplateSigops  = int64(400)
)

// BlockTemplateTx is one non-coinbase transaction for BIP22 getblocktemplate.
type BlockTemplateTx struct {
	TxID    string
	Hash    string
	Data    string
	Fee     int64
	SigOps  int64
	Weight  int
	Depends []int
}

// BlockTemplateSelection is the result of mempool block assembly.
type BlockTemplateSelection struct {
	Txs         []BlockTemplateTx
	TotalFees   int64
	TotalWeight int
	TotalSigOps int64
}

// SelectBlockTemplateTxs chooses mempool transactions for a block template the
// way Core BlockAssembler::addPackageTxs does. Packages (a transaction plus its
// ancestors that are not yet in the block) are taken by feerate, highest
// first, and a package paying less than BlockMinTxFeePerKB is left out. A
// low-fee parent is still mined when a child pays enough for both.
//
// Ordering uses modified fees (prioritisetransaction deltas included). Fee and
// TotalFees report the fees the transactions really pay, because the coinbase
// may claim no more than that.
func SelectBlockTemplateTxs(pool *mempool.Pool, view PrevOutView, maxBlockWeight int) (BlockTemplateSelection, error) {
	var out BlockTemplateSelection
	if pool == nil {
		return out, nil
	}
	if maxBlockWeight <= 0 {
		maxBlockWeight = MaxBlockWeight
	}
	if maxBlockWeight <= coinbaseTemplateWeight {
		return out, nil
	}
	fullView := MultiPrevOutView{&MempoolPrevOutView{Pool: pool}, view}
	txs, parents, _, err := pool.SpendEdges()
	if err != nil {
		return out, err
	}
	if len(txs) == 0 {
		return out, nil
	}
	baseFees := make(map[string]int64, len(txs))
	for id, tx := range txs {
		if fee, err := TxFee(tx, fullView); err == nil && fee >= 0 {
			baseFees[id] = fee
		}
	}
	if len(baseFees) == 0 {
		return out, nil
	}
	// A tx whose inputs do not resolve cannot be checked for a block, so it and
	// everything that spends it stay out of the template.
	usable := make(map[string]bool, len(txs))
	visited := make(map[string]bool, len(txs))
	var resolve func(id string) bool
	resolve = func(id string) bool {
		if visited[id] {
			return usable[id]
		}
		visited[id] = true
		ok := false
		if _, known := baseFees[id]; known {
			ok = true
			for _, pid := range parents[id] {
				if !resolve(pid) {
					ok = false
				}
			}
		}
		usable[id] = ok
		return ok
	}
	sizes, err := pool.BuildMempoolSizes()
	if err != nil {
		return out, err
	}
	graph := MinerPackageGraph{
		Parents: make(map[string][]string, len(txs)),
		Fees:    make(map[string]int64, len(txs)),
		Sizes:   make(map[string]int, len(txs)),
	}
	for id := range txs {
		if !resolve(id) || sizes[id] <= 0 {
			continue
		}
		graph.Parents[id] = parents[id]
		graph.Fees[id] = baseFees[id]
		graph.Sizes[id] = sizes[id]
	}
	pool.ApplyFeeDeltas(graph.Fees)

	vtxIndex := make(map[string]int) // coinbase is 0; first selected tx is 1
	curWeight := coinbaseTemplateWeight
	curSigOps := coinbaseTemplateSigops
	intra := &blockUndoView{}
	chainView := MultiPrevOutView{intra, fullView}
	var selected []string
	var selectedRaw [][]byte

	SelectMinerPackages(graph, BlockMinTxFeePerKB(), func(pkg []string) bool {
		pkgWeight := 0
		var pkgSigOps int64
		raws := make([][]byte, len(pkg))
		for i, id := range pkg {
			raw, err := pool.GetRawByTxID(id)
			if err != nil {
				return false // left the pool while the template was assembled
			}
			wt, err := TransactionWeight(txs[id])
			if err != nil {
				return false
			}
			raws[i] = raw
			pkgWeight += wt
			pkgSigOps += GetTransactionSigOpCost(txs[id], chainView)
		}
		if curWeight+pkgWeight > maxBlockWeight || curSigOps+pkgSigOps > MaxBlockSigopsCost {
			return false
		}
		for i, id := range pkg {
			vtxIndex[id] = len(selected) + 1
			selected = append(selected, id)
			selectedRaw = append(selectedRaw, raws[i])
			out.TotalFees += baseFees[id]
			intra.addTx(txs[id], 0)
		}
		curWeight += pkgWeight
		curSigOps += pkgSigOps
		out.TotalWeight = curWeight
		out.TotalSigOps = curSigOps
		return true
	})

	out.Txs = make([]BlockTemplateTx, 0, len(selected))
	for i, id := range selected {
		tx := txs[id]
		var deps []int
		for i := range tx.Vin {
			in := &tx.Vin[i]
			if IsNullOutpoint(in) {
				continue
			}
			pid := txidDisplayFromLE(in.PrevHash)
			if idx, ok := vtxIndex[pid]; ok {
				deps = append(deps, idx)
			}
		}
		slices.Sort(deps)
		wt, _ := TransactionWeight(tx)
		wth := tx.WTxHash()
		out.Txs = append(out.Txs, BlockTemplateTx{
			TxID:    id,
			Hash:    txidDisplayFromLE(wth),
			Data:    hex.EncodeToString(selectedRaw[i]),
			Fee:     baseFees[id],
			SigOps:  GetTransactionSigOpCost(tx, chainView) / WitnessScaleFactor,
			Weight:  wt,
			Depends: deps,
		})
	}
	return out, nil
}

func cmpString(a, b string) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
