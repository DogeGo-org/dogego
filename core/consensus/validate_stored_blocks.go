// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"fmt"
	"log"
	"os"

	"dogego/chain"
	"dogego/pow"
	"dogego/store"
	"dogego/wire"
)

// ValidateStoredBlockBodies runs CheckBlockPayload and ConnectBlockRaw on stored raw blocks
// from genesis through endHeight, then requires every height in startHeight..endHeight to
// have connected. A nil caller UTXO used to skip ConnectBlock and report success. Connect
// now replays a temporary UTXO set from the stored bodies. The caller's tip cache is not
// used, because coins spent after endHeight are already gone from that cache.
func ValidateStoredBlockBodies(j *store.HeaderJournal, raw *store.RawBlockStore, index TxIndexer, utxo UtxoOutpointSource, net chain.Network, startHeight, endHeight int64) error {
	return WithFullScriptVerification(func() error {
		return validateStoredBlockBodies(j, raw, index, utxo, net, startHeight, endHeight)
	})
}

func validateStoredBlockBodies(j *store.HeaderJournal, raw *store.RawBlockStore, index TxIndexer, utxo UtxoOutpointSource, net chain.Network, startHeight, endHeight int64) error {
	if j == nil || raw == nil || index == nil {
		return fmt.Errorf("validate block bodies: nil journal, raw store, or tx index")
	}
	if startHeight < 0 || endHeight < startHeight {
		return fmt.Errorf("invalid height range %d..%d", startHeight, endHeight)
	}
	// The tip cache cannot answer historical spends. Replay stored bodies instead.
	_ = utxo
	coins := store.NewUtxoCache()
	defer func() { _ = coins.Close() }()
	chainView := ConnectBlockPrevOutView(index, raw, coins)
	span := endHeight + 1
	verbose := os.Getenv("DOGEGO_FIELD_DISK_CONNECT_VERBOSE") == "1"
	for h := int64(0); h <= endHeight; h++ {
		if verbose && span >= 256 && h%256 == 0 && h > 0 {
			log.Printf("dogego: disk connect progress height %d / %d", h, endHeight)
		}
		h80, err := j.ReadHeaderAt(h)
		if err != nil {
			return err
		}
		id := pow.BlockHashLE(h80)
		if !raw.Has(id) {
			return fmt.Errorf("height %d: missing raw block", h)
		}
		payload, err := raw.Get(id)
		if err != nil {
			return fmt.Errorf("height %d: %w", h, err)
		}
		if err := wire.ValidateBlockPayload(payload, id); err != nil {
			return fmt.Errorf("height %d payload: %w", h, err)
		}
		if err := CheckBlockPayload(payload, id, h, net); err != nil {
			return fmt.Errorf("height %d payload check: %w", h, err)
		}
		hdr, err := wire.BlockHeaderFromPayload(payload)
		if err != nil {
			return fmt.Errorf("height %d header: %w", h, err)
		}
		if err := ConnectBlockRaw(payload, hdr, h, net, chainView, index, j); err != nil {
			return fmt.Errorf("height %d connect: %w", h, err)
		}
		if err := coins.ApplyBlockRaw(payload, h); err != nil {
			return fmt.Errorf("height %d utxo: %w", h, err)
		}
	}
	return nil
}

// storedBodiesThrough reports whether raw block files exist for heights [0, height).
func storedBodiesThrough(j *store.HeaderJournal, raw *store.RawBlockStore, height int64) bool {
	var frontier int64 = -1
	return extendStoredBodiesFrontier(j, raw, &frontier, height-1)
}

// extendStoredBodiesFrontier advances *frontier through want inclusive when ancestors exist.
func extendStoredBodiesFrontier(j *store.HeaderJournal, raw *store.RawBlockStore, frontier *int64, want int64) bool {
	if j == nil || raw == nil || frontier == nil {
		return false
	}
	if want < 0 {
		return true
	}
	for h := *frontier + 1; h <= want; h++ {
		h80, err := j.ReadHeaderAt(h)
		if err != nil {
			return false
		}
		if !raw.Has(pow.BlockHashLE(h80)) {
			return false
		}
		*frontier = h
	}
	return *frontier >= want
}
