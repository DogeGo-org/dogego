// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"encoding/hex"
	"slices"
	"strings"

	"dogego/wire"
)

// spentOutpoint is one output spent by a pooled transaction (Core mapNextTx key).
type spentOutpoint struct {
	hash [32]byte // wire byte order
	idx  uint32
}

// indexTxLocked records a parsed pooled tx and the outputs it spends. Without
// it every admission re-parsed the whole pool several times, so a node with a
// few thousand pooled txs could not keep up with the network.
// Pooled txs are never modified after Add, so readers share the pointer.
func (p *Pool) indexTxLocked(displayTxid string, tx *wire.Tx) {
	if tx == nil {
		return
	}
	if p.txs == nil {
		p.txs = make(map[string]*wire.Tx)
	}
	if p.spenders == nil {
		p.spenders = make(map[spentOutpoint][]string)
	}
	p.txs[displayTxid] = tx
	for i := range tx.Vin {
		if isNullOutpoint(tx.Vin[i]) {
			continue
		}
		key := spentOutpoint{hash: tx.Vin[i].PrevHash, idx: tx.Vin[i].PrevIdx}
		if !slices.Contains(p.spenders[key], displayTxid) {
			p.spenders[key] = append(p.spenders[key], displayTxid)
		}
	}
}

func (p *Pool) unindexTxLocked(displayTxid string) {
	tx := p.txs[displayTxid]
	if tx == nil {
		return
	}
	delete(p.txs, displayTxid)
	for i := range tx.Vin {
		key := spentOutpoint{hash: tx.Vin[i].PrevHash, idx: tx.Vin[i].PrevIdx}
		ids := slices.DeleteFunc(p.spenders[key], func(id string) bool { return id == displayTxid })
		if len(ids) == 0 {
			delete(p.spenders, key)
		} else {
			p.spenders[key] = ids
		}
	}
}

// displayTxidToWire parses a 64-character RPC txid into wire byte order.
func displayTxidToWire(rpcTxid string) ([32]byte, bool) {
	var le [32]byte
	rpcTxid = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(rpcTxid), "0x"))
	if len(rpcTxid) != 64 {
		return le, false
	}
	b, err := hex.DecodeString(rpcTxid)
	if err != nil {
		return le, false
	}
	for i := range le {
		le[i] = b[31-i]
	}
	return le, true
}

func (p *Pool) spenderLocked(hash [32]byte, vout uint32) string {
	ids := p.spenders[spentOutpoint{hash: hash, idx: vout}]
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// parentsLocked lists the distinct in-pool parents of tx.
func (p *Pool) parentsLocked(tx *wire.Tx) []string {
	var out []string
	for i := range tx.Vin {
		if isNullOutpoint(tx.Vin[i]) {
			continue
		}
		pid := txidDisplayHex(tx.Vin[i].PrevHash)
		if _, ok := p.txs[pid]; ok && !slices.Contains(out, pid) {
			out = append(out, pid)
		}
	}
	return out
}

// ancestorsLocked walks from the direct in-pool parents of tx (tx excluded).
func (p *Pool) ancestorsLocked(tx *wire.Tx) []string {
	seen := make(map[string]struct{})
	var out []string
	stack := p.parentsLocked(tx)
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, dup := seen[cur]; dup {
			continue
		}
		seen[cur] = struct{}{}
		out = append(out, cur)
		stack = append(stack, p.parentsLocked(p.txs[cur])...)
	}
	slices.Sort(out)
	return out
}

// descendantsLocked walks in-pool children of a pooled tx (seed excluded).
func (p *Pool) descendantsLocked(seed string) []string {
	seen := map[string]struct{}{seed: {}}
	var out []string
	queue := []string{seed}
	for head := 0; head < len(queue); head++ {
		tx := p.txs[queue[head]]
		hash, ok := displayTxidToWire(queue[head])
		if tx == nil || !ok {
			continue
		}
		for vout := range tx.Vout {
			for _, id := range p.spenders[spentOutpoint{hash: hash, idx: uint32(vout)}] {
				if _, dup := seen[id]; dup {
					continue
				}
				seen[id] = struct{}{}
				out = append(out, id)
				queue = append(queue, id)
			}
		}
	}
	slices.Sort(out)
	return out
}

// HasPooledParent reports whether tx spends an output of a pooled transaction.
func (p *Pool) HasPooledParent(tx *wire.Tx) bool {
	if p == nil || tx == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.parentsLocked(tx)) > 0
}

// NeedsEvictionFor reports whether a tx of this serialized size only fits after
// lower-fee entries are evicted.
func (p *Pool) NeedsEvictionFor(rawLen int) bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.needsEvictionLocked(rawLen)
}
