// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dogego/wire"
)

const persistFileVersion = 2
const persistFileVersionLegacy = 1

// PersistFileName is the DogeGo mempool dump under the chain data directory (not Core binary mempool.dat).
const PersistFileName = "dogego_mempool.json"

// PersistPath returns the absolute path for a chain data directory.
func PersistPath(chainDataDir string) string {
	return filepath.Join(chainDataDir, PersistFileName)
}

type persistFile struct {
	Version      int              `json:"version"`
	SavedAt      int64            `json:"saved_at"`
	Transactions []string         `json:"transactions"`
	FeeDeltas    map[string]int64 `json:"fee_deltas,omitempty"`
	// EntryTimes is optional in both file versions. A build that predates the
	// field ignores it and reloads every tx with the current time.
	EntryTimes map[string]int64 `json:"entry_times,omitempty"`
	DogegoNote string           `json:"dogego_note,omitempty"`
}

// PersistSnapshot is a mempool dump payload (transactions + Core mapDeltas fee deltas).
type PersistSnapshot struct {
	Transactions [][]byte
	FeeDeltas    map[string]int64
	// EntryTimes maps RPC display txid to the unix second the tx entered this
	// node's mempool (Core mempool.dat nTime).
	EntryTimes map[string]int64
}

// ReloadPersisted re-admits the transactions of a dump. accept runs the
// caller's mempool admission and stores the tx in this pool. As in Core
// LoadMempool, a tx keeps the entry time it had when the dump was written, and
// a tx that is already past mempoolexpiry is dropped without being admitted.
// Fee deltas are restored separately with RestoreFeeDeltas.
func (p *Pool) ReloadPersisted(snap PersistSnapshot, accept func(raw []byte, tx *wire.Tx) error) (loaded, skipped, expired int) {
	if p == nil || accept == nil {
		return 0, 0, 0
	}
	for _, raw := range snap.Transactions {
		tx, err := wire.DeserializeTx(raw)
		if err != nil {
			skipped++
			continue
		}
		txid := txidDisplayHex(tx.TxHash())
		enteredAt := snap.EntryTimes[txid]
		if p.EntryTimeExpired(enteredAt) {
			expired++
			continue
		}
		if err := accept(raw, tx); err != nil {
			skipped++
			continue
		}
		p.RestoreEntryTime(txid, enteredAt)
		loaded++
	}
	return loaded, skipped, expired
}

// SavePersisted writes serialized transactions to path (atomic replace).
func SavePersisted(path string, rawTxs [][]byte, feeDeltas map[string]int64) error {
	return SavePersistedSnapshot(path, PersistSnapshot{Transactions: rawTxs, FeeDeltas: feeDeltas})
}

// SavePersistedSnapshot writes a full mempool dump (v2 when fee_deltas present).
func SavePersistedSnapshot(path string, snap PersistSnapshot) error {
	if path == "" {
		return fmt.Errorf("mempool persist: empty path")
	}
	hexes := make([]string, 0, len(snap.Transactions))
	for _, raw := range snap.Transactions {
		if len(raw) == 0 {
			continue
		}
		hexes = append(hexes, hex.EncodeToString(raw))
	}
	version := persistFileVersionLegacy
	if len(snap.FeeDeltas) > 0 {
		version = persistFileVersion
	}
	payload := persistFile{
		Version:      version,
		SavedAt:      time.Now().Unix(),
		Transactions: hexes,
		FeeDeltas:    snap.FeeDeltas,
		EntryTimes:   snap.EntryTimes,
		DogegoNote:   "DogeGo JSON mempool dump; fee_deltas mirrors Core mapDeltas; entry_times mirrors Core nTime; not compatible with Dogecoin Core mempool.dat",
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadPersisted reads serialized transactions from path. Missing file returns nil, nil.
func LoadPersisted(path string) ([][]byte, error) {
	snap, err := LoadPersistedSnapshot(path)
	if err != nil {
		return nil, err
	}
	return snap.Transactions, nil
}

// LoadPersistedSnapshot reads transactions and fee deltas from path.
func LoadPersistedSnapshot(path string) (PersistSnapshot, error) {
	if path == "" {
		return PersistSnapshot{}, fmt.Errorf("mempool persist: empty path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return PersistSnapshot{}, nil
		}
		return PersistSnapshot{}, err
	}
	var pf persistFile
	if err := json.Unmarshal(data, &pf); err != nil {
		return PersistSnapshot{}, fmt.Errorf("mempool persist: %w", err)
	}
	if pf.Version != 0 && pf.Version != persistFileVersionLegacy && pf.Version != persistFileVersion {
		return PersistSnapshot{}, fmt.Errorf("mempool persist: unsupported version %d", pf.Version)
	}
	out := make([][]byte, 0, len(pf.Transactions))
	for _, h := range pf.Transactions {
		raw, err := hex.DecodeString(h)
		if err != nil || len(raw) == 0 {
			continue
		}
		out = append(out, raw)
	}
	deltas := pf.FeeDeltas
	if len(deltas) == 0 {
		deltas = nil
	}
	var times map[string]int64
	for id, at := range pf.EntryTimes {
		if at <= 0 {
			continue
		}
		if times == nil {
			times = make(map[string]int64, len(pf.EntryTimes))
		}
		times[strings.ToLower(strings.TrimSpace(id))] = at
	}
	return PersistSnapshot{Transactions: out, FeeDeltas: deltas, EntryTimes: times}, nil
}
