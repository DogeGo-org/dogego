// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package wallet

import (
	"os"
	"path/filepath"
	"testing"

	"dogego/chain"
)

func testWallet(t *testing.T) (*Disk, string) {
	t.Helper()
	p, err := chain.ParamsFor(chain.MainnetDogecoin)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "wallet.json")
	w, err := LoadOrCreate(path, p.PubkeyHashAddrID)
	if err != nil {
		t.Fatal(err)
	}
	return w, path
}

func TestKeyRotationPrepareAndCancel(t *testing.T) {
	w, path := testWallet(t)
	t.Cleanup(w.Close)
	oldAddr := w.DefaultAddress()
	addr, err := w.BeginKeyRotation()
	if err != nil {
		t.Fatal(err)
	}
	if addr == oldAddr {
		t.Fatal("new rotation address should differ from current default")
	}
	st := w.RotationState()
	if !st.Active || st.NewAddress != addr {
		t.Fatalf("rotation state=%+v", st)
	}
	w.CancelKeyRotation()
	if !w.RotationState().Active || w.RotationState().NewAddress != addr {
		t.Fatal("cancel must keep the pending rotation seed")
	}
	w.Close()
	reloaded, err := LoadOrCreate(path, w.addrVer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reloaded.Close)
	st = reloaded.RotationState()
	if !st.Active || st.NewAddress != addr {
		t.Fatalf("rotation did not survive reload: %+v", st)
	}
}

func TestKeyRotationFinalizeArchives(t *testing.T) {
	w, _ := testWallet(t)
	t.Cleanup(w.Close)
	newAddr, err := w.BeginKeyRotation()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := w.FinalizeKeyRotation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatalf("archive missing: %v", err)
	}
	if w.DefaultAddress() != newAddr {
		t.Fatalf("default=%s want %s", w.DefaultAddress(), newAddr)
	}
	if err := RemoveRotationArchive(archive); err != nil {
		t.Fatal(err)
	}
}

func TestKeyRotationFinalizeMatchesPendingAddressOnLegacyWallet(t *testing.T) {
	w, _ := testWallet(t)
	t.Cleanup(w.Close)
	d, err := deriveHDAtMode(w.hdSeed, w.addrVer, bip44ReceivePath(0, 0), true)
	if err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	w.priv = d.Priv
	w.addr = d.Addr
	w.hdLegacyBIP32 = true
	w.hdBIP32Decided = true
	w.mu.Unlock()
	pending, err := w.BeginKeyRotation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.FinalizeKeyRotation(); err != nil {
		t.Fatal(err)
	}
	if w.DefaultAddress() != pending {
		t.Fatalf("default=%s want pending %s", w.DefaultAddress(), pending)
	}
	if w.hdLegacyBIP32 {
		t.Fatal("rotated seed must use the standard BIP32 step")
	}
}

func TestKeyRotationSnapshotRestoresKeypool(t *testing.T) {
	w, _ := testWallet(t)
	t.Cleanup(w.Close)
	if _, err := w.NewReceiveAddress(); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	beforePool := append([]uint32(nil), w.hdKeypool...)
	beforeNext := w.hdExternalNext
	beforeScripts := len(w.hdPubScripts)
	snap := w.snapshotRotationLocked()
	w.seedInitialReceiveKeypoolLocked()
	w.hdLegacyBIP32 = true
	w.restoreRotationSnapshotLocked(snap)
	if w.hdExternalNext != beforeNext || len(w.hdKeypool) != len(beforePool) {
		t.Fatalf("keypool next=%d len=%d want next=%d len=%d", w.hdExternalNext, len(w.hdKeypool), beforeNext, len(beforePool))
	}
	for i := range beforePool {
		if w.hdKeypool[i] != beforePool[i] {
			t.Fatalf("keypool[%d]=%d want %d", i, w.hdKeypool[i], beforePool[i])
		}
	}
	if w.hdLegacyBIP32 {
		t.Fatal("legacy flag was not restored")
	}
	if len(w.hdPubScripts) != beforeScripts {
		t.Fatalf("pub scripts %d want %d", len(w.hdPubScripts), beforeScripts)
	}
}
