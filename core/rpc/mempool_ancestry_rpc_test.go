// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package rpc

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dogego/mempool"
	"dogego/wire"
)

func TestExecGetMempoolEntryAndAncestors(t *testing.T) {
	pool := mempool.New(10)
	parentRaw := testMinimalCoinbase(t)
	if err := pool.Add(parentRaw); err != nil {
		t.Fatal(err)
	}
	parentTx, err := wire.DeserializeTx(parentRaw)
	if err != nil {
		t.Fatal(err)
	}
	child := &wire.Tx{
		Version: 2,
		Vin: []wire.TxIn{{
			PrevHash: parentTx.TxHash(),
			PrevIdx:  0,
			Script:   []byte{0x51},
			Sequence: 0xffffffff,
		}},
		Vout: []wire.TxOut{{Value: 1000, PkScript: []byte{0x51}}},
	}
	childRaw, err := child.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Add(childRaw); err != nil {
		t.Fatal(err)
	}
	childTx, err := wire.DeserializeTx(childRaw)
	if err != nil {
		t.Fatal(err)
	}
	childID := mempool.TxIDDisplayHex(childTx.TxHash())

	p0, _ := json.Marshal(childID)
	res, code, msg := execGetMempoolEntry(pool, nil, nil, []json.RawMessage{p0})
	if code != 0 || msg != "" {
		t.Fatalf("entry code=%d msg=%q", code, msg)
	}
	m, ok := res.(map[string]interface{})
	if !ok || m["txid"].(string) != childID {
		t.Fatalf("entry %#v", res)
	}
	depArr, ok := m["depends"].([]interface{})
	if !ok || len(depArr) != 1 || depArr[0].(string) != mempool.TxIDDisplayHex(parentTx.TxHash()) {
		t.Fatalf("depends %#v", m["depends"])
	}
	if _, ok := m["height"]; !ok {
		t.Fatal("missing height field")
	}

	anc, code, msg := execGetMempoolAncestors(pool, nil, nil, []json.RawMessage{p0, json.RawMessage(`false`)})
	if code != 0 {
		t.Fatalf("ancestors code=%d msg=%q", code, msg)
	}
	arr := anc.([]interface{})
	if len(arr) != 1 {
		t.Fatalf("ancestors %#v", anc)
	}

	desc, code, msg := execGetMempoolDescendants(pool, nil, nil, []json.RawMessage{p0, json.RawMessage(`false`)})
	if code != 0 {
		t.Fatalf("descendants code=%d msg=%q", code, msg)
	}
	if len(desc.([]interface{})) != 0 {
		t.Fatalf("leaf descendants %#v", desc)
	}

	parentID := mempool.TxIDDisplayHex(parentTx.TxHash())
	p1, _ := json.Marshal(parentID)
	desc2, code, msg := execGetMempoolDescendants(pool, nil, nil, []json.RawMessage{p1, json.RawMessage(`true`)})
	if code != 0 {
		t.Fatalf("desc2 code=%d msg=%q", code, msg)
	}
	dm, ok := desc2.(map[string]interface{})
	if !ok || len(dm) != 1 {
		t.Fatalf("verbose descendants %#v", desc2)
	}
}

// Core IsRBFOptIn: a tx is replaceable when one of its own inputs signals
// BIP125, or when an unconfirmed ancestor signals, however far up the chain.
func TestGetMempoolEntryBIP125InheritedFromAncestor(t *testing.T) {
	pool := mempool.New(10)
	// Test-only fixtures: a three tx chain where only the first tx signals.
	add := func(prev [32]byte, seq uint32, value int64) *wire.Tx {
		t.Helper()
		tx := &wire.Tx{
			Version: 2,
			Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 0, Script: []byte{0x51}, Sequence: seq}},
			Vout:    []wire.TxOut{{Value: value, PkScript: []byte{0x51}}},
		}
		raw, err := tx.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Add(raw); err != nil {
			t.Fatal(err)
		}
		parsed, err := wire.DeserializeTx(raw)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	replaceable := func(tx *wire.Tx) bool {
		t.Helper()
		id, _ := json.Marshal(mempool.TxIDDisplayHex(tx.TxHash()))
		res, code, msg := execGetMempoolEntry(pool, nil, nil, []json.RawMessage{id})
		if code != 0 {
			t.Fatalf("getmempoolentry code=%d msg=%q", code, msg)
		}
		got, ok := res.(map[string]interface{})["bip125-replaceable"].(bool)
		if !ok {
			t.Fatalf("bip125-replaceable %#v", res.(map[string]interface{})["bip125-replaceable"])
		}
		return got
	}

	var confirmedA, confirmedB [32]byte
	confirmedA[0], confirmedB[0] = 0xa1, 0xb2
	signals := add(confirmedA, wire.MaxBIP125RBFSequence, 3000)
	child := add(signals.TxHash(), 0xffffffff, 2000)
	grandchild := add(child.TxHash(), 0xffffffff, 1000)
	final := add(confirmedB, 0xffffffff, 3000)
	finalChild := add(final.TxHash(), 0xffffffff, 2000)

	if !replaceable(signals) {
		t.Fatal("a tx that signals is replaceable")
	}
	if !replaceable(child) || !replaceable(grandchild) {
		t.Fatal("descendants of a signaling tx are replaceable too")
	}
	if replaceable(final) || replaceable(finalChild) {
		t.Fatal("a chain with no signaling tx is not replaceable")
	}
	for _, tx := range []*wire.Tx{child, grandchild} {
		if got := walletBIP125Replaceable(pool, mempool.TxIDDisplayHex(tx.TxHash()), -1); got != "yes" {
			t.Fatalf("wallet bip125-replaceable %q want yes", got)
		}
	}
	if got := walletBIP125Replaceable(pool, mempool.TxIDDisplayHex(finalChild.TxHash()), -1); got != "no" {
		t.Fatalf("wallet bip125-replaceable %q want no", got)
	}
}

func TestHandlerGetMempoolEntry404(t *testing.T) {
	pool := mempool.New(10)
	j := &memJournal{tip: 0, best: "a", gen: "b", count: 1, hdrs: [][]byte{make([]byte, 80)}}
	srv := httptest.NewServer(Handler("test", j, pool, nil, nil, nil, nil, true, nil))
	defer srv.Close()
	body := `{"jsonrpc":"1.0","id":1,"method":"getmempoolentry","params":["0000000000000000000000000000000000000000000000000000000000000001"]}`
	res, err := http.Post(srv.URL, "application/json", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		Error *struct {
			Code float64 `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Error == nil || int(out.Error.Code) != -5 {
		t.Fatalf("error %#v", out.Error)
	}
}
