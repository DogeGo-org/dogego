// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package wallet

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dogego/secp256k1"
)

type rotationPending struct {
	newSeed []byte
	newAddr string
}

type rotationSnapshot struct {
	seed         []byte
	priv         *secp256k1.PrivateKey
	addr         string
	legacyBIP32  bool
	bip32Decided bool
	externalNext uint32
	recvPool     []uint32
	coreIdx      map[uint32]int64
	changeNext   uint32
	recvUsed     bool
	changePool   []uint32
	pubScripts   [][]byte
	scriptsScan  bool
	extra        []string
	imported     []ImportedDescriptor
	used         map[string]struct{}
	scanned      []ScannedTx
	pruned       []PrunedImport
	repl         map[string]string
	abandoned    []AbandonedTx
	owned        map[[36]byte]OwnedCoin
	seeded       bool
	verified     bool
}

// RotationStatus reports in-progress key rotation for the web UI.
type RotationStatus struct {
	Active     bool   `json:"active"`
	NewAddress string `json:"new_address,omitempty"`
}

// BeginKeyRotation reserves a fresh HD seed and returns its first receive address.
// The new seed is saved before the address is returned, so a restart cannot lose it.
// Funds must be swept to that address before FinalizeKeyRotation; signing still uses the current keys until then.
func (w *Disk) BeginKeyRotation() (newAddr string, err error) {
	if err := w.requireUnlocked(); err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.hdEnabled() {
		return "", fmt.Errorf("key rotation requires an HD wallet")
	}
	if w.rotatePending != nil && w.rotatePending.newAddr != "" && len(w.rotatePending.newSeed) > 0 {
		return w.rotatePending.newAddr, nil
	}
	seed, err := newHDSeed()
	if err != nil {
		return "", err
	}
	d0, err := deriveHDAt(seed, w.addrVer, bip44ReceivePath(0, 0))
	if err != nil {
		return "", err
	}
	w.rotatePending = &rotationPending{newSeed: append([]byte(nil), seed...), newAddr: d0.Addr}
	if err := w.saveLocked(); err != nil {
		w.rotatePending = nil
		return "", err
	}
	return d0.Addr, nil
}

// RotationState returns whether a rotation is pending and the sweep destination address.
func (w *Disk) RotationState() RotationStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.rotatePending == nil || w.rotatePending.newAddr == "" {
		return RotationStatus{}
	}
	return RotationStatus{Active: true, NewAddress: w.rotatePending.newAddr}
}

// PendingRotationAddress returns the sweep destination when rotation is active.
func (w *Disk) PendingRotationAddress() (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.rotatePending == nil || w.rotatePending.newAddr == "" {
		return "", false
	}
	return w.rotatePending.newAddr, true
}

// CancelKeyRotation keeps the pending seed. Coins may already have been sent to
// the new address, so the seed stays until Finalize succeeds.
func (w *Disk) CancelKeyRotation() {
	// Intentionally keep rotatePending. Dropping it would lose any coins already
	// sent to the pending address.
}

// FinalizeKeyRotation applies the pending HD seed after funds were swept to PendingRotationAddress.
// A timestamped copy of wallet.json is written beside the live file before the new seed is saved.
func (w *Disk) FinalizeKeyRotation() (archivePath string, err error) {
	if err := w.requireUnlocked(); err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.rotatePending == nil || len(w.rotatePending.newSeed) == 0 {
		return "", fmt.Errorf("no key rotation in progress")
	}
	pending := w.rotatePending

	ap, err := w.archiveWalletLocked()
	if err != nil {
		return "", err
	}
	archivePath = ap
	snap := w.snapshotRotationLocked()

	w.hdSeed = append([]byte(nil), pending.newSeed...)
	// The pending address was derived with the standard BIP32 step.
	w.hdLegacyBIP32 = false
	w.hdBIP32Decided = true
	w.hdChangeNext = 0
	w.hdDefaultReceiveUsed = false
	w.hdChangeKeypool = w.hdChangeKeypool[:0]
	w.hdKeypoolCoreIdx = nil
	w.hdPubCache = nil
	w.extraPrivHex = nil
	w.importedDesc = nil
	w.usedRecvScripts = make(map[string]struct{})
	w.scannedTx = nil
	w.prunedImports = nil
	w.replacements = make(map[string]string)
	w.abandoned = nil
	w.ownedCoins = nil
	w.ownedSeeded = false
	w.historyScanVerified = false

	d0, err := w.deriveReceive(0)
	if err != nil {
		w.restoreRotationSnapshotLocked(snap)
		return "", err
	}
	w.priv = d0.Priv
	w.addr = d0.Addr
	w.seedInitialReceiveKeypoolLocked()
	if err := w.topUpChangeKeypoolLocked(defaultKeypoolSize); err != nil {
		w.restoreRotationSnapshotLocked(snap)
		return "", err
	}
	w.rotatePending = nil
	if err := w.saveLocked(); err != nil {
		w.rotatePending = pending
		w.restoreRotationSnapshotLocked(snap)
		return "", err
	}
	return archivePath, nil
}

func (w *Disk) snapshotRotationLocked() rotationSnapshot {
	coreIdx := make(map[uint32]int64, len(w.hdKeypoolCoreIdx))
	for recv, core := range w.hdKeypoolCoreIdx {
		coreIdx[recv] = core
	}
	pubs := make([][]byte, len(w.hdPubScripts))
	for i, pk := range w.hdPubScripts {
		pubs[i] = append([]byte(nil), pk...)
	}
	return rotationSnapshot{
		seed:         append([]byte(nil), w.hdSeed...),
		priv:         w.priv,
		addr:         w.addr,
		legacyBIP32:  w.hdLegacyBIP32,
		bip32Decided: w.hdBIP32Decided,
		externalNext: w.hdExternalNext,
		recvPool:     append([]uint32(nil), w.hdKeypool...),
		coreIdx:      coreIdx,
		changeNext:   w.hdChangeNext,
		recvUsed:     w.hdDefaultReceiveUsed,
		changePool:   append([]uint32(nil), w.hdChangeKeypool...),
		pubScripts:   pubs,
		scriptsScan:  w.hdScriptsScanned,
		extra:        append([]string(nil), w.extraPrivHex...),
		imported:     w.importedDesc,
		used:         w.usedRecvScripts,
		scanned:      w.scannedTx,
		pruned:       w.prunedImports,
		repl:         w.replacements,
		abandoned:    w.abandoned,
		owned:        w.ownedCoins,
		seeded:       w.ownedSeeded,
		verified:     w.historyScanVerified,
	}
}

func (w *Disk) restoreRotationSnapshotLocked(s rotationSnapshot) {
	w.hdSeed = s.seed
	w.priv = s.priv
	w.addr = s.addr
	w.hdLegacyBIP32 = s.legacyBIP32
	w.hdBIP32Decided = s.bip32Decided
	w.hdExternalNext = s.externalNext
	w.hdKeypool = append([]uint32(nil), s.recvPool...)
	w.hdKeypoolCoreIdx = s.coreIdx
	w.hdChangeNext = s.changeNext
	w.hdDefaultReceiveUsed = s.recvUsed
	w.hdChangeKeypool = s.changePool
	w.hdPubScripts = s.pubScripts
	w.hdScriptsScanned = s.scriptsScan
	w.hdPubCache = nil
	w.extraPrivHex = s.extra
	w.importedDesc = s.imported
	w.usedRecvScripts = s.used
	w.scannedTx = s.scanned
	w.prunedImports = s.pruned
	w.replacements = s.repl
	w.abandoned = s.abandoned
	w.ownedCoins = s.owned
	w.ownedSeeded = s.seeded
	w.historyScanVerified = s.verified
}

func (w *Disk) loadRotationLocked(df diskFile, seedHex string) error {
	addr := strings.TrimSpace(df.RotatePendingAddr)
	if seedHex == "" {
		seedHex = strings.TrimSpace(df.RotatePendingSeedHex)
	}
	if seedHex == "" && addr == "" {
		w.rotatePending = nil
		return nil
	}
	if seedHex == "" {
		// Encrypted wallet is locked. Keep the public pending address so the UI
		// can still show the sweep destination after unlock restores the seed.
		w.rotatePending = &rotationPending{newAddr: addr}
		return nil
	}
	seed, err := hex.DecodeString(stringsTrimHex(seedHex))
	if err != nil || len(seed) < 16 || len(seed) > 64 {
		return fmt.Errorf("wallet.json: bad rotation seed")
	}
	d0, err := deriveHDAt(seed, w.addrVer, bip44ReceivePath(0, 0))
	if err != nil {
		return err
	}
	if addr != "" && addr != d0.Addr {
		return fmt.Errorf("wallet.json: rotation address does not match seed")
	}
	w.rotatePending = &rotationPending{newSeed: seed, newAddr: d0.Addr}
	return nil
}

func (w *Disk) writeRotationLocked(df *diskFile) {
	if w.rotatePending == nil || w.rotatePending.newAddr == "" {
		return
	}
	df.RotatePendingAddr = w.rotatePending.newAddr
	if !w.encrypted && len(w.rotatePending.newSeed) > 0 {
		df.RotatePendingSeedHex = hex.EncodeToString(w.rotatePending.newSeed)
	}
}

func (w *Disk) archiveWalletLocked() (string, error) {
	if w.path == "" {
		return "", fmt.Errorf("wallet path not set")
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	archive := w.path + ".pre-rotate-" + stamp
	data, err := os.ReadFile(w.path)
	if err != nil {
		return "", fmt.Errorf("read wallet for archive: %w", err)
	}
	if err := writeFileSync(archive, data, 0o600); err != nil {
		return "", fmt.Errorf("archive wallet: %w", err)
	}
	return archive, nil
}

// RemoveRotationArchive deletes a pre-rotate wallet.json backup after the operator confirms migration.
func RemoveRotationArchive(path string) error {
	path = filepath.Clean(path)
	if path == "" {
		return fmt.Errorf("empty archive path")
	}
	base := filepath.Base(path)
	if len(base) < 12 || base[:12] != "wallet.json." {
		return fmt.Errorf("refusing to delete non-wallet archive")
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func writeFileSync(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
