// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"fmt"

	"dogego/wire"
)

func isNullOutpoint(in wire.TxIn) bool {
	var z [32]byte
	return in.PrevHash == z && in.PrevIdx == 0xffffffff
}

// mempoolTxMap returns pooled txs keyed by RPC display txid (64 lowercase hex).
func (p *Pool) mempoolTxMap() (map[string]*wire.Tx, error) {
	p.mu.RLock()
	if len(p.txs) == len(p.raw) {
		out := make(map[string]*wire.Tx, len(p.txs))
		for id, tx := range p.txs {
			out[id] = tx
		}
		p.mu.RUnlock()
		return out, nil
	}
	p.mu.RUnlock()
	entries, err := p.sortedTxEntries()
	if err != nil {
		return nil, err
	}
	out := make(map[string]*wire.Tx, len(entries))
	for _, e := range entries {
		tx, err := wire.DeserializeTx(e.raw)
		if err != nil {
			return nil, fmt.Errorf("mempool corrupt %s: %w", e.txid, err)
		}
		got := txidDisplayHex(tx.TxHash())
		if got != e.txid {
			return nil, fmt.Errorf("mempool txid mismatch for %s", e.txid)
		}
		out[e.txid] = tx
	}
	return out, nil
}

// SpendEdges builds parent/child links for txs whose inputs spend outputs of other pooled txs.
func (p *Pool) SpendEdges() (txs map[string]*wire.Tx, parents map[string][]string, children map[string][]string, err error) {
	return p.spendEdges()
}

// spendEdges builds parent/child links for txs whose inputs spend outputs of other pooled txs.
func (p *Pool) spendEdges() (txs map[string]*wire.Tx, parents map[string][]string, children map[string][]string, err error) {
	txs, err = p.mempoolTxMap()
	if err != nil {
		return nil, nil, nil, err
	}
	parents = make(map[string][]string)
	children = make(map[string][]string)
	for id := range txs {
		parents[id] = nil
		children[id] = nil
	}
	for txid, tx := range txs {
		seenP := make(map[string]bool)
		for _, in := range tx.Vin {
			if isNullOutpoint(in) {
				continue
			}
			pid := txidDisplayHex(in.PrevHash)
			if _, ok := txs[pid]; !ok {
				continue
			}
			if seenP[pid] {
				continue
			}
			seenP[pid] = true
			parents[txid] = append(parents[txid], pid)
			children[pid] = append(children[pid], txid)
		}
	}
	return txs, parents, children, nil
}

// pooledTx returns the parsed pooled tx and its normalized display txid.
func (p *Pool) pooledTx(rpcTxid string) (*wire.Tx, string, error) {
	if _, err := p.GetRawByTxID(rpcTxid); err != nil {
		return nil, "", err
	}
	hash, ok := displayTxidToWire(rpcTxid)
	if !ok {
		return nil, "", fmt.Errorf("txid must be hex")
	}
	id := txidDisplayHex(hash)
	p.mu.RLock()
	defer p.mu.RUnlock()
	tx := p.txs[id]
	if tx == nil {
		return nil, "", fmt.Errorf("transaction not in mempool")
	}
	return tx, id, nil
}

// MempoolAncestorTxIDs returns distinct in-mempool ancestors of seed (not including seed), sorted lexically.
func (p *Pool) MempoolAncestorTxIDs(seed string) ([]string, error) {
	tx, _, err := p.pooledTx(seed)
	if err != nil {
		return nil, err
	}
	return p.AdmissionAncestorTxIDs(tx)
}

// AdmissionAncestorTxIDs returns in-mempool ancestors for a candidate tx (parents via inputs, not including the candidate).
func (p *Pool) AdmissionAncestorTxIDs(tx *wire.Tx) ([]string, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.ancestorsLocked(tx), nil
}

// AdmissionAncestorCount returns in-mempool ancestor count for a candidate tx (excludes the candidate).
func (p *Pool) AdmissionAncestorCount(tx *wire.Tx) (int, error) {
	anc, err := p.AdmissionAncestorTxIDs(tx)
	if err != nil {
		return 0, err
	}
	return len(anc), nil
}

// MempoolDescendantTxIDs returns distinct in-mempool descendants of seed (not including seed), sorted lexically.
func (p *Pool) MempoolDescendantTxIDs(seed string) ([]string, error) {
	_, id, err := p.pooledTx(seed)
	if err != nil {
		return nil, err
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.descendantsLocked(id), nil
}
