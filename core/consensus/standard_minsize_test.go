// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"bytes"
	"errors"
	"testing"

	"dogego/wire"
)

// Dogecoin Core 1.14.9 has no minimum transaction size. DogeGo used to refuse
// anything under 82 bytes, a rule from later Bitcoin Core versions.
func TestIsStandardTxHasNoMinimumSize(t *testing.T) {
	tx := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{Sequence: 0xffffffff}},
		Vout:    []wire.TxOut{{PkScript: []byte{0x6a, 0x00}}}, // OP_RETURN with empty push
	}
	if err := IsStandardTx(tx, DefaultStandardPolicy(), DefaultMinRelayTxFeePerKB); err != nil {
		t.Fatal(err)
	}
}

// TestClassifyScriptPubKeyMatchesCoreSolver covers script types DogeGo and Core disagreed on.
func TestClassifyScriptPubKeyMatchesCoreSolver(t *testing.T) {
	push := func(n int) []byte { return append([]byte{byte(n)}, bytes.Repeat([]byte{0x02}, n)...) }
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	checksig := []byte{0xac}
	for _, tc := range []struct {
		name   string
		script []byte
		want   ScriptTemplate
	}{
		{"p2pk compressed", join(push(33), checksig), ScriptPubKey},
		{"p2pk uncompressed", join(push(65), checksig), ScriptPubKey},
		{"p2pk key too short", join(push(32), checksig), ScriptNonStandard},
		{"p2pk trailing op", join(push(33), checksig, []byte{0x61}), ScriptNonStandard},
		{"multisig 1 of 2, keys off curve", join([]byte{0x51}, push(33), push(33), []byte{0x52, 0xae}), ScriptMultisig},
		{"multisig key count mismatch", join([]byte{0x51}, push(33), []byte{0x52, 0xae}), ScriptNonStandard},
		{"multisig 1 of 4", join([]byte{0x51}, push(33), push(33), push(33), push(33), []byte{0x54, 0xae}), ScriptNonStandard},
		{"data output", []byte{0x6a, 0x01, 0xaa}, ScriptNullData},
		{"op_return then opcode", []byte{0x6a, 0xac}, ScriptNonStandard},
	} {
		if got := ClassifyScriptPubKey(tc.script); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

// TestAreInputsStandardUsesScriptTypeOnly: a 1-of-4 bare multisig cannot be created as a
// standard output, but Core still relays a spend of one that exists.
func TestAreInputsStandardUsesScriptTypeOnly(t *testing.T) {
	key := append([]byte{33}, bytes.Repeat([]byte{0x02}, 33)...)
	multi := bytes.Join([][]byte{{0x51}, key, key, key, key, {0x54, 0xae}}, nil)
	prev := [32]byte{1}
	tx := &wire.Tx{Version: 1, Vin: []wire.TxIn{{PrevHash: prev, Sequence: 0xffffffff}}}
	view := fixedPrevOutView{rpcOutpointKey(txidDisplayFromLE(prev), 0): {Value: 1, PkScript: multi}}
	if err := AreInputsStandard(tx, view); err != nil {
		t.Fatal(err)
	}
	view[rpcOutpointKey(txidDisplayFromLE(prev), 0)] = PrevOut{Value: 1, PkScript: []byte{0x51}}
	if err := AreInputsStandard(tx, view); !errors.Is(err, ErrNonStandardTx) {
		t.Fatalf("unknown script type accepted: %v", err)
	}
}
