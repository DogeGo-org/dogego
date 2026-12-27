// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package wallet

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"dogego/chain"
)

// ValidateWalletBackupJSON checks that data is a DogeGo wallet.json backup
// (encrypted secrets or a spend key / HD seed). Family, check, and multisig
// records are optional extra sections in the same file.
func ValidateWalletBackupJSON(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("wallet backup is empty")
	}
	var df diskFile
	if err := json.Unmarshal(data, &df); err != nil {
		return fmt.Errorf("not a DogeGo wallet backup")
	}
	if df.Encrypted {
		if strings.TrimSpace(df.SecretsCipherHex) == "" || strings.TrimSpace(df.EncryptSaltHex) == "" || strings.TrimSpace(df.EncryptNonceHex) == "" {
			return fmt.Errorf("encrypted wallet backup is missing sealed keys")
		}
		return nil
	}
	if err := plaintextBackupSpendKeys(&df); err != nil {
		return err
	}
	return plaintextBackupSeedMatchesAddress(&df)
}

func backupHex(s string, minLen, maxLen int) bool {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "0x")
	if s == "" || len(s)%2 != 0 {
		return false
	}
	raw, err := hex.DecodeString(s)
	return err == nil && len(raw) >= minLen && len(raw) <= maxLen
}

func plaintextBackupSpendKeys(df *diskFile) error {
	have := false
	if strings.TrimSpace(df.PrivKeyHex) != "" {
		if !backupHex(df.PrivKeyHex, 32, 32) {
			return fmt.Errorf("wallet backup has a bad private key")
		}
		have = true
	}
	if strings.TrimSpace(df.HDSeedHex) != "" {
		if !backupHex(df.HDSeedHex, 16, 64) {
			return fmt.Errorf("wallet backup has a bad HD seed")
		}
		have = true
	} else if df.WalletFormat == "hd" || df.HDExternalNext > 0 || df.HDChangeNext > 0 || len(df.HDKeypool) > 0 || len(df.HDChangeKeypool) > 0 {
		return fmt.Errorf("wallet backup is missing the HD seed")
	}
	for _, k := range df.ExtraPrivkeysHex {
		if strings.TrimSpace(k) == "" {
			continue
		}
		if !backupHex(k, 32, 32) {
			return fmt.Errorf("wallet backup has a bad imported key")
		}
		have = true
	}
	for _, row := range df.ImportedHD {
		if strings.TrimSpace(row.SeedHex) == "" {
			continue
		}
		if !backupHex(row.SeedHex, 16, 64) {
			return fmt.Errorf("wallet backup has a bad imported seed")
		}
		have = true
	}
	if !have {
		return fmt.Errorf("wallet backup has no spend keys")
	}
	return nil
}

func plaintextBackupSeedMatchesAddress(df *diskFile) error {
	if df == nil {
		return nil
	}
	seedHex := strings.TrimSpace(df.HDSeedHex)
	addr := strings.TrimSpace(df.Address)
	if seedHex == "" || addr == "" {
		return nil
	}
	seed, err := hex.DecodeString(strings.TrimPrefix(strings.ToLower(seedHex), "0x"))
	if err != nil || len(seed) < 16 || len(seed) > 64 {
		return fmt.Errorf("wallet backup has a bad HD seed")
	}
	ver, _, err := chain.Base58CheckDecode(addr)
	if err != nil {
		return fmt.Errorf("wallet backup address does not match the HD seed")
	}
	standard, err := deriveHDAtMode(seed, ver, bip44ReceivePath(0, 0), false)
	if err != nil {
		return err
	}
	legacy, err := deriveHDAtMode(seed, ver, bip44ReceivePath(0, 0), true)
	if err != nil {
		return err
	}
	if standard.Addr != addr && legacy.Addr != addr {
		return fmt.Errorf("wallet backup address does not match the HD seed")
	}
	return nil
}

// CheckBackupUnlock proves an encrypted backup opens with passphrase before it replaces wallet.json.
// A plaintext backup does not use passphrase.
func CheckBackupUnlock(data []byte, passphrase string) error {
	var df diskFile
	if err := json.Unmarshal(data, &df); err != nil {
		return fmt.Errorf("not a DogeGo wallet backup")
	}
	if !df.Encrypted {
		return nil
	}
	if strings.TrimSpace(passphrase) == "" {
		return fmt.Errorf("encrypted backup requires the wallet passphrase")
	}
	salt, err := hex.DecodeString(strings.TrimSpace(df.EncryptSaltHex))
	if err != nil || len(salt) == 0 {
		return fmt.Errorf("encrypted wallet backup has a bad salt")
	}
	nonce, err := hex.DecodeString(strings.TrimSpace(df.EncryptNonceHex))
	if err != nil || len(nonce) == 0 {
		return fmt.Errorf("encrypted wallet backup has a bad nonce")
	}
	ciphertext, err := hex.DecodeString(strings.TrimSpace(df.SecretsCipherHex))
	if err != nil || len(ciphertext) == 0 {
		return fmt.Errorf("encrypted wallet backup has a bad ciphertext")
	}
	key, err := deriveKey(passphrase, salt)
	if err != nil {
		return err
	}
	defer wipeBytes(key)
	sec, err := openSecrets(key, nonce, ciphertext)
	if err != nil {
		return fmt.Errorf("encrypted backup did not open: %w", err)
	}
	if err := validateOpenedSecrets(sec); err != nil {
		return err
	}
	addr := strings.TrimSpace(df.Address)
	if addr != "" && strings.TrimSpace(sec.HDSeedHex) != "" {
		seed, err := hex.DecodeString(stringsTrimHex(sec.HDSeedHex))
		if err != nil || len(seed) < 16 {
			return fmt.Errorf("encrypted backup did not open: bad HD seed")
		}
		ver, _, err := chain.Base58CheckDecode(addr)
		if err != nil {
			return fmt.Errorf("encrypted backup address does not match the HD seed")
		}
		standard, err := deriveHDAtMode(seed, ver, bip44ReceivePath(0, 0), false)
		if err != nil {
			return err
		}
		legacy, err := deriveHDAtMode(seed, ver, bip44ReceivePath(0, 0), true)
		if err != nil {
			return err
		}
		if standard.Addr != addr && legacy.Addr != addr {
			return fmt.Errorf("encrypted backup address does not match the HD seed")
		}
	}
	return nil
}

// validateOpenedSecrets checks the sealed spend material the same way unlock does,
// without writing a wallet file. A blob that decrypts but holds a bad key must
// not replace wallet.json.
func validateOpenedSecrets(sec walletSecrets) error {
	raw, err := hex.DecodeString(strings.TrimSpace(sec.PrivKeyHex))
	if err != nil || len(raw) != 32 {
		return fmt.Errorf("encrypted backup has a bad private key")
	}
	if strings.TrimSpace(sec.HDSeedHex) != "" {
		seed, err := hex.DecodeString(stringsTrimHex(sec.HDSeedHex))
		if err != nil || len(seed) < 16 || len(seed) > 64 {
			return fmt.Errorf("encrypted backup has a bad HD seed")
		}
	}
	for _, k := range sec.ExtraPrivkeysHex {
		if strings.TrimSpace(k) == "" {
			continue
		}
		ek, err := hex.DecodeString(stringsTrimHex(k))
		if err != nil || len(ek) != 32 {
			return fmt.Errorf("encrypted backup has a bad imported key")
		}
	}
	for _, row := range sec.ImportedHD {
		if strings.TrimSpace(row.SeedHex) == "" {
			continue
		}
		seed, err := hex.DecodeString(stringsTrimHex(row.SeedHex))
		if err != nil || len(seed) < 16 || len(seed) > 64 {
			return fmt.Errorf("encrypted backup has a bad imported seed")
		}
	}
	return nil
}
