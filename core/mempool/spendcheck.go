// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

// SpendsOutpoint reports whether any pooled transaction spends rpcPrevTxid:vout.
// rpcPrevTxid is an RPC display txid. Coinbase inputs are ignored.
func (p *Pool) SpendsOutpoint(rpcPrevTxid string, vout uint32) bool {
	return p.SpenderOfOutpoint(rpcPrevTxid, vout) != ""
}
