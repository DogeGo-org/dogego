// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"time"
)

// PruneExpired removes transactions older than mempoolexpiry (Core CTxMemPool::Expire).
func (p *Pool) PruneExpired() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	if p.expirySec <= 0 || len(p.addedAt) == 0 {
		p.mu.Unlock()
		return 0
	}
	cutoff := time.Now().Unix() - p.expirySec
	var expired []string
	for rpcID, at := range p.addedAt {
		if at > 0 && at < cutoff {
			expired = append(expired, rpcID)
		}
	}
	n := 0
	removed := make([]string, 0, len(expired))
	for _, rpcID := range expired {
		if p.removeByDisplayTxidLocked(rpcID) {
			removed = append(removed, rpcID)
			n++
		}
	}
	p.mu.Unlock()
	for _, rpcID := range removed {
		p.notifyRemoved(rpcID)
	}
	return n
}

func (p *Pool) removeByDisplayTxidLocked(displayTxid string) bool {
	id, ok := p.byTxid[displayTxid]
	if !ok {
		return false
	}
	delete(p.byTxid, displayTxid)
	p.unindexTxLocked(displayTxid)
	raw, present := p.raw[id]
	if !present {
		return false
	}
	p.rawBytes -= len(raw)
	p.clearFeeDeltaLocked(displayTxid)
	delete(p.raw, id)
	delete(p.addedAt, displayTxid)
	if p.addedAtHeight != nil {
		delete(p.addedAtHeight, displayTxid)
	}
	p.bumpChangeSeqLocked()
	return true
}

// notifyRemoved runs the remove callback after the pool lock is released.
// The callback records fee history and may read the journal; holding the pool
// write lock across that work froze connect, RPC, and the dashboard.
func (p *Pool) notifyRemoved(displayTxid string) {
	if p == nil {
		return
	}
	p.mu.RLock()
	rm := p.onRemove
	p.mu.RUnlock()
	if rm != nil {
		rm(displayTxid)
	}
}
