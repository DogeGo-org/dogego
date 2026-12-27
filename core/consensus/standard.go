// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"errors"
	"fmt"

	"dogego/wire"
)

// ErrNonStandardTx is returned when a transaction fails relay standardness policy.
var ErrNonStandardTx = errors.New("consensus: non-standard transaction")

// Core policy defaults (policy.h / policy.cpp).
const (
	MaxStandardTxVersion   = 2
	MaxStandardTxWeight    = 400_000
	MaxStandardScriptSig   = 1650
	MaxP2SHSigOps          = 15
	MaxDatacarrierBytes           = 83
	HardDustLimitKoinu            = 100_000 // DEFAULT_HARD_DUST_LIMIT = RECOMMENDED_MIN_TX_FEE/10 (0.001 DOGE)
	RecommendedMinTxFee           = 1_000_000
)

// StandardPolicy configures mempool standardness (Core node policy).
type StandardPolicy struct {
	HardDustLimitKoinu  int64
	AllowBareMultisig   bool
	AcceptDataCarrier   bool
	MaxDatacarrierBytes int // 0 uses MaxDatacarrierBytes default
}

// DefaultStandardPolicy returns Dogecoin Core defaults (hard dust follows -harddustlimit).
func DefaultStandardPolicy() StandardPolicy {
	return StandardPolicy{
		HardDustLimitKoinu: ConfiguredHardDustLimitKoinu(),
		AllowBareMultisig:  true,
		AcceptDataCarrier:  true,
	}
}

// ScriptTemplate classifies standard scriptPubKey templates.
type ScriptTemplate int

const (
	ScriptNonStandard ScriptTemplate = iota
	ScriptPubKeyHash
	ScriptScriptHash
	ScriptMultisig
	ScriptNullData
	ScriptWitnessProgram
	ScriptPubKey // <pubkey> OP_CHECKSIG (Core TX_PUBKEY)
)

// ClassifyScriptPubKey reports the standard template for scriptPubKey (witness disabled).
func ClassifyScriptPubKey(script []byte) ScriptTemplate {
	if IsWitnessScriptPubKey(script) {
		return ScriptWitnessProgram
	}
	if isP2PKHScript(script) {
		return ScriptPubKeyHash
	}
	if isP2SHScript(script) {
		return ScriptScriptHash
	}
	// Core TX_NULL_DATA: everything after OP_RETURN must be data pushes.
	if isNullDataScript(script) && isPushOnly(script[1:]) {
		return ScriptNullData
	}
	if isPubKeyScript(script) {
		return ScriptPubKey
	}
	if n := solveMultisig(script); n >= 1 && n <= 3 {
		return ScriptMultisig
	}
	return ScriptNonStandard
}

// isPubKeyScript matches Core's TX_PUBKEY template: one 33 to 65 byte push and OP_CHECKSIG.
// Core does not check that the bytes are a point on the curve.
func isPubKeyScript(script []byte) bool {
	if len(script) < 35 || script[len(script)-1] != 0xac {
		return false
	}
	pk, next, err := ReadScriptPush(script, 0)
	return err == nil && len(pk) >= 33 && len(pk) <= 65 && next == len(script)-1
}

// solveMultisig returns the key count of a bare multisig script as Core's Solver matches it
// (keys are only length-checked), or 0 when the script is something else.
func solveMultisig(script []byte) int {
	if len(script) < 3 || script[len(script)-1] != 0xae || script[0] < 0x51 || script[0] > 0x60 {
		return 0
	}
	i, n := 1, 0
	for i < len(script)-2 {
		pk, next, err := ReadScriptPush(script, i)
		if err != nil || len(pk) < 33 || len(pk) > 65 {
			return 0
		}
		n++
		i = next
	}
	if i != len(script)-2 || script[i] < 0x51 || script[i] > 0x60 {
		return 0
	}
	if m := int(script[0] - 0x50); int(script[i]-0x50) != n || m > n {
		return 0
	}
	return n
}

func isNullDataScript(script []byte) bool {
	return len(script) >= 1 && script[0] == 0x6a
}

// IsStandardScript reports whether scriptPubKey is a standard output type (Core IsStandard; witness disabled on Dogecoin).
func IsStandardScript(script []byte, pol StandardPolicy) bool {
	typ := ClassifyScriptPubKey(script)
	if typ == ScriptWitnessProgram {
		return false
	}
	switch typ {
	case ScriptPubKey, ScriptPubKeyHash, ScriptScriptHash, ScriptMultisig:
		return true
	case ScriptNullData:
		if !pol.AcceptDataCarrier {
			return false
		}
		maxCarrier := pol.MaxDatacarrierBytes
		if maxCarrier <= 0 {
			maxCarrier = MaxDatacarrierBytes
		}
		return len(script) <= maxCarrier
	default:
		if IsUnspendableScript(script) {
			return false
		}
		return false
	}
}

// TransactionWeight returns BIP141 weight (witness discount when stacks present).
func TransactionWeight(tx *wire.Tx) (int, error) {
	return wire.TransactionWeight(tx)
}

// IsOutputDust reports value below the hard dust relay limit (non-OP_RETURN outputs only).
func IsOutputDust(out wire.TxOut, limit int64) bool {
	if isNullDataScript(out.PkScript) {
		return false
	}
	return out.Value < limit
}

// IsUnspendableScript reports provably unspendable scriptPubKeys (Core CScript::IsUnspendable).
func IsUnspendableScript(script []byte) bool {
	if len(script) == 0 {
		return false
	}
	if script[0] == 0x6a {
		return true
	}
	return len(script) > MaxBlockBaseSize
}

// IsStandardTx applies Core IsStandardTx policy (mempool relay only).
// dustRelayPerKB is used for fee-sized dust (0 = DefaultMinRelayTxFeePerKB).
func IsStandardTx(tx *wire.Tx, pol StandardPolicy, dustRelayPerKB uint64) error {
	if tx == nil {
		return fmt.Errorf("consensus: nil transaction")
	}
	if tx.Version > MaxStandardTxVersion || tx.Version < 1 {
		return fmt.Errorf("%w: version", ErrNonStandardTx)
	}
	wt, err := TransactionWeight(tx)
	if err != nil {
		return err
	}
	if wt >= MaxStandardTxWeight {
		return fmt.Errorf("%w: tx-size", ErrNonStandardTx)
	}
	for i := range tx.Vin {
		if len(tx.Vin[i].Script) > MaxStandardScriptSig {
			return fmt.Errorf("%w: scriptsig-size", ErrNonStandardTx)
		}
		if !isPushOnly(tx.Vin[i].Script) {
			return fmt.Errorf("%w: scriptsig-not-pushonly", ErrNonStandardTx)
		}
	}
	var dataOuts int
	for _, out := range tx.Vout {
		if !IsStandardScript(out.PkScript, pol) {
			return fmt.Errorf("%w: scriptpubkey", ErrNonStandardTx)
		}
		typ := ClassifyScriptPubKey(out.PkScript)
		if typ == ScriptNullData {
			dataOuts++
		} else if typ == ScriptMultisig && !pol.AllowBareMultisig {
			return fmt.Errorf("%w: bare-multisig", ErrNonStandardTx)
		} else if IsOutputDustEffective(out, pol, dustRelayPerKB) {
			return fmt.Errorf("%w: dust", ErrNonStandardTx)
		}
	}
	if dataOuts > 1 {
		return fmt.Errorf("%w: multi-op-return", ErrNonStandardTx)
	}
	return nil
}

// AreInputsStandard rejects inputs whose script type is unknown and expensive P2SH redeem
// scripts (Core AreInputsStandard). Output policy such as -datacarrier or the 3-key bare
// multisig limit does not apply to coins that already exist.
func AreInputsStandard(tx *wire.Tx, view PrevOutView) error {
	if tx == nil || IsCoinbaseTx(tx) {
		return nil
	}
	if view == nil {
		return nil
	}
	for i := range tx.Vin {
		prev, ok := view.Lookup(tx.Vin[i].PrevHash, tx.Vin[i].PrevIdx)
		if !ok {
			continue
		}
		typ := ClassifyScriptPubKey(prev.PkScript)
		if typ == ScriptWitnessProgram || (typ == ScriptNonStandard && solveMultisig(prev.PkScript) == 0) {
			return fmt.Errorf("%w: non-standard-input", ErrNonStandardTx)
		}
		if typ != ScriptScriptHash {
			continue
		}
		redeem, err := lastScriptPush(tx.Vin[i].Script)
		if err != nil || len(redeem) == 0 {
			return fmt.Errorf("%w: p2sh-redeem", ErrNonStandardTx)
		}
		if CountSigOps(redeem, true) > MaxP2SHSigOps {
			return fmt.Errorf("%w: p2sh-sigops", ErrNonStandardTx)
		}
	}
	return nil
}
