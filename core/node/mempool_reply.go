// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package node

import (
	"encoding/hex"
	"fmt"

	"dogego/applog"
	"dogego/bloom"
	"dogego/consensus"
	"dogego/mempool"
	"dogego/store"
	"dogego/wire"
)

const maxMempoolInv = 50000 // MAX_INV_SZ

// ReplyMempoolRequest answers a BIP35 mempool message with inv of pooled txs
// (Core SendMessages when fSendMempool). Fee filter and bloom apply. A full node
// advertises NODE_BLOOM, so peers expect this reply.
func ReplyMempoolRequest(mw *MsgWriter, pool *mempool.Pool, utxo consensus.UtxoOutpointSource, txIx *store.TxIndex, rawBlocks *store.RawBlockStore, feeFilter uint64, f *bloom.Filter) error {
	if mw == nil || pool == nil {
		return nil
	}
	view := consensus.AdmissionPrevOutViewWithUtxo(pool, utxo, txIx, rawBlocks)
	var inv []wire.InvEntry
	var sendErr error
	pool.ForEachTxID(func(txidLE [32]byte, raw []byte) {
		if sendErr != nil || len(inv) >= maxMempoolInv {
			return
		}
		tx, err := wire.DeserializeTx(raw)
		if err != nil {
			return
		}
		if f != nil && !f.IsEmpty() && !bloom.MatchRelevantTx(f, tx) {
			return
		}
		if feeFilter > 0 {
			rate, ok := consensus.TxFeeRateKoinuPerKB(tx, raw, view)
			if ok && !consensus.MeetsPeerFeeFilter(rate, feeFilter) {
				return
			}
		}
		inv = append(inv, wire.InvEntry{Type: wire.InvTypeTx, Hash: txidLE})
		if len(inv) == maxMempoolInv {
			body, err := wire.EncodeInvPayload(inv)
			if err != nil {
				sendErr = err
				return
			}
			sendErr = mw.Write("inv", body)
			inv = inv[:0]
		}
	})
	if sendErr != nil {
		return sendErr
	}
	if len(inv) == 0 {
		return nil
	}
	body, err := wire.EncodeInvPayload(inv)
	if err != nil {
		return err
	}
	return mw.Write("inv", body)
}

// RequestOrphanParents asks the peer that sent an orphan for the parent txs
// (Core adds those parents to the peer's request list on missing inputs).
func RequestOrphanParents(mw *MsgWriter, raw []byte, pool *mempool.Pool, orphans *mempool.OrphanPool, txIx *store.TxIndex, view consensus.PrevOutView) {
	if mw == nil {
		return
	}
	tx, err := wire.DeserializeTx(raw)
	if err != nil {
		return
	}
	var inv []wire.InvEntry
	seen := map[string]struct{}{}
	for _, id := range consensus.MissingParentTxIDs(tx, view) {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if pool != nil && pool.ContainsTxID(id) {
			continue
		}
		if orphans != nil && orphans.Contains(id) {
			continue
		}
		if txIx != nil {
			if _, _, err := txIx.Lookup(id); err == nil {
				continue
			}
		}
		hash, ok := displayTxidLE(id)
		if !ok {
			continue
		}
		inv = append(inv, wire.InvEntry{Type: wire.InvTypeTx, Hash: hash})
	}
	if len(inv) == 0 {
		return
	}
	body, err := wire.EncodeGetData(inv)
	if err != nil {
		return
	}
	if err := mw.Write("getdata", body); err != nil {
		applog.Line("mempool", "orphan parent getdata: "+err.Error())
		return
	}
	applog.Debug("mempool", fmt.Sprintf("requested %d orphan parent tx(s)", len(inv)))
}

func displayTxidLE(id string) ([32]byte, bool) {
	var le [32]byte
	b, err := hex.DecodeString(id)
	if err != nil || len(b) != 32 {
		return le, false
	}
	for i := 0; i < 32; i++ {
		le[i] = b[31-i]
	}
	return le, true
}
