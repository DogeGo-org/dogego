// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"dogego/wire"
)

func TestSaveLoadPersistedRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, PersistFileName)
	raw := [][]byte{{0x01, 0x00, 0x00, 0x01}, {0x02, 0x00, 0x00, 0x01}}
	if err := SavePersisted(path, raw, nil); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPersisted(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len %d", len(got))
	}
}

func TestSaveLoadPersistedFeeDeltasRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, PersistFileName)
	raw := [][]byte{minimalCoinbaseRaw(t)}
	deltas := map[string]int64{"abcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcd": 5000}
	if err := SavePersisted(path, raw, deltas); err != nil {
		t.Fatal(err)
	}
	snap, err := LoadPersistedSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Transactions) != 1 {
		t.Fatalf("txs %d", len(snap.Transactions))
	}
	if snap.FeeDeltas["abcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcd"] != 5000 {
		t.Fatalf("deltas %#v", snap.FeeDeltas)
	}
}

func TestSaveLoadPersistedEntryTimesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), PersistFileName)
	id := "abcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcdabcd"
	snap := PersistSnapshot{
		Transactions: [][]byte{minimalCoinbaseRaw(t)},
		EntryTimes:   map[string]int64{id: 1_700_000_000, "ffff": 0},
	}
	if err := SavePersistedSnapshot(path, snap); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPersistedSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.EntryTimes[id] != 1_700_000_000 {
		t.Fatalf("entry times %#v", got.EntryTimes)
	}
	if _, ok := got.EntryTimes["ffff"]; ok {
		t.Fatal("a zero entry time must not be loaded")
	}
}

// A dump written before entry times were saved still loads. Its txs get the
// current time when they are re-admitted.
func TestLoadPersistedWithoutEntryTimes(t *testing.T) {
	path := filepath.Join(t.TempDir(), PersistFileName)
	if err := os.WriteFile(path, []byte(`{"version":1,"saved_at":1,"transactions":["01000001"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPersistedSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Transactions) != 1 || got.EntryTimes != nil {
		t.Fatalf("txs %d entry times %#v", len(got.Transactions), got.EntryTimes)
	}
}

func TestRestoreEntryTimeKeepsEarliest(t *testing.T) {
	p := New(10)
	raw := minimalCoinbaseRaw(t)
	tx, err := wire.DeserializeTx(raw)
	if err != nil {
		t.Fatal(err)
	}
	id := TxIDDisplayHex(tx.TxHash())
	if p.RestoreEntryTime(id, 1_700_000_000) {
		t.Fatal("a tx that is not in the pool has no entry time to restore")
	}
	if err := p.Add(raw); err != nil {
		t.Fatal(err)
	}
	now := p.EntryTime(id)
	if now <= 0 {
		t.Fatal("Add must record an entry time")
	}
	if p.RestoreEntryTime(id, 0) || p.RestoreEntryTime(id, now+3600) {
		t.Fatal("a zero or future time must be ignored")
	}
	earlier := now - 7200
	if !p.RestoreEntryTime(id, earlier) {
		t.Fatal("an earlier saved time must be restored")
	}
	if got := p.EntryTime(id); got != earlier {
		t.Fatalf("entry time %d want %d", got, earlier)
	}
	if p.RestoreEntryTime(id, earlier+60) {
		t.Fatal("the entry time must never move later")
	}
	if got := p.ExportEntryTimes()[id]; got != earlier {
		t.Fatalf("exported entry time %d want %d", got, earlier)
	}
	if got := p.ExportPersistSnapshot(); len(got.Transactions) != 1 || got.EntryTimes[id] != earlier {
		t.Fatalf("snapshot txs %d entry times %#v", len(got.Transactions), got.EntryTimes)
	}
}

// Core LoadMempool: nTime + mempoolexpiry <= now is expired.
func TestEntryTimeExpired(t *testing.T) {
	p := New(10)
	p.SetPolicy(0, 24)
	now := time.Now().Unix()
	if p.EntryTimeExpired(0) {
		t.Fatal("an unknown entry time is not expired")
	}
	if p.EntryTimeExpired(now - 23*3600) {
		t.Fatal("23 hours is inside a 24 hour expiry")
	}
	if !p.EntryTimeExpired(now - 25*3600) {
		t.Fatal("25 hours is past a 24 hour expiry")
	}
}

// The restored time drives expiry: a tx reloaded with a time older than
// mempoolexpiry is pruned, one reloaded with the current time is kept.
func TestRestoredEntryTimeDrivesExpiry(t *testing.T) {
	p := New(10)
	p.SetPolicy(0, 24)
	raw := minimalCoinbaseRaw(t)
	tx, err := wire.DeserializeTx(raw)
	if err != nil {
		t.Fatal(err)
	}
	id := TxIDDisplayHex(tx.TxHash())
	if err := p.Add(raw); err != nil {
		t.Fatal(err)
	}
	if n := p.PruneExpired(); n != 0 {
		t.Fatalf("pruned %d fresh tx(s)", n)
	}
	if !p.RestoreEntryTime(id, time.Now().Unix()-25*3600) {
		t.Fatal("restore failed")
	}
	if n := p.PruneExpired(); n != 1 {
		t.Fatalf("pruned %d want 1 after restoring an expired entry time", n)
	}
}

// A save and reload keeps each tx's entry time, as a node restart does, and
// drops the tx that passed mempoolexpiry while the node was down.
func TestReloadPersistedKeepsEntryTimeAndDropsExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), PersistFileName)
	// Test-only fixtures: two distinct txs. Admission is not under test here.
	keepRaw := minimalCoinbaseRaw(t)
	edit, err := wire.DeserializeTx(keepRaw)
	if err != nil {
		t.Fatal(err)
	}
	edit.LockTime = 7
	oldRaw, err := edit.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	// Parse again so the txid is computed from the edited bytes.
	oldTx, err := wire.DeserializeTx(oldRaw)
	if err != nil {
		t.Fatal(err)
	}
	keepTx, err := wire.DeserializeTx(keepRaw)
	if err != nil {
		t.Fatal(err)
	}
	keepID := TxIDDisplayHex(keepTx.TxHash())
	oldID := TxIDDisplayHex(oldTx.TxHash())
	if keepID == oldID {
		t.Fatal("fixtures must have different txids")
	}

	before := New(10)
	before.SetPolicy(0, 24)
	for _, raw := range [][]byte{keepRaw, oldRaw} {
		if err := before.Add(raw); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Unix()
	twoHoursAgo := now - 2*3600
	if !before.RestoreEntryTime(keepID, twoHoursAgo) || !before.RestoreEntryTime(oldID, now-25*3600) {
		t.Fatal("could not age the fixtures")
	}
	if err := SavePersistedSnapshot(path, before.ExportPersistSnapshot()); err != nil {
		t.Fatal(err)
	}

	snap, err := LoadPersistedSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	after := New(10)
	after.SetPolicy(0, 24)
	loaded, skipped, expired := after.ReloadPersisted(snap, func(raw []byte, _ *wire.Tx) error {
		return after.Add(raw)
	})
	if loaded != 1 || skipped != 0 || expired != 1 {
		t.Fatalf("loaded %d skipped %d expired %d; want 1, 0, 1", loaded, skipped, expired)
	}
	if got := after.EntryTime(keepID); got != twoHoursAgo {
		t.Fatalf("entry time %d want %d (the time before the restart)", got, twoHoursAgo)
	}
	if after.EntryTime(oldID) != 0 || after.Count() != 1 {
		t.Fatalf("expired tx was re-admitted (count %d)", after.Count())
	}
}

func TestLoadPersistedMissing(t *testing.T) {
	got, err := LoadPersisted(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("%v", got)
	}
}

func TestSavePersistedAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), PersistFileName)
	if err := SavePersisted(path, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".new"); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}
}

func TestRestoreFeeDeltasAfterLoad(t *testing.T) {
	p := New(10)
	raw := minimalCoinbaseRaw(t)
	tx, err := wire.DeserializeTx(raw)
	if err != nil {
		t.Fatal(err)
	}
	id := TxIDDisplayHex(tx.TxHash())
	deltas := map[string]int64{id: 9000}
	if err := p.Add(raw); err != nil {
		t.Fatal(err)
	}
	p.RestoreFeeDeltas(deltas)
	if got := p.FeeDeltaKoinu(id); got != 9000 {
		t.Fatalf("delta %d", got)
	}
}
