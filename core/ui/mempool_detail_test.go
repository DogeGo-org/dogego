// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package ui

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"dogego/config"
	"dogego/consensus"
	"dogego/mempool"
	"dogego/store"
	"dogego/wire"
)

func TestMempoolDetailForAPIWithStorePeerFeeFilterDoesNotRaiseLocalMin(t *testing.T) {
	pool := mempool.New(10)
	conf := config.File{}
	peerFF := uint64(consensus.DefaultMinRelayTxFeePerKB * 3)
	out := MempoolDetailForAPIWithStore(pool, 10, conf, nil, nil, nil, nil, nil, peerFF, nil)
	got, _ := out["dogego_peer_feefilter_max_koinu"].(uint64)
	if got != peerFF {
		t.Fatalf("peer feefilter koinu: got %v want %d", out["dogego_peer_feefilter_max_koinu"], peerFF)
	}
	minfee, _ := out["mempoolminfee"].(float64)
	want := float64(consensus.DefaultMinRelayTxFeePerKB) / 1e8
	if minfee > want+1e-12 {
		t.Fatalf("mempoolminfee %v must stay at local floor %v (peer feefilter is per-link)", minfee, want)
	}
}

func TestMempoolDetailIncludesOrphanRows(t *testing.T) {
	pool := mempool.New(10)
	out := MempoolDetailForAPIWithStore(pool, 10, config.File{}, func() int { return 2 }, func() []string { return []string{"aa", "bb"} }, nil, nil, nil, 0, func() map[string]int {
		return map[string]int{"aa": 226, "bb": 192}
	})
	rows, _ := out["transactions"].([]map[string]any)
	if len(rows) != 0 {
		t.Fatalf("expected 0 accepted transactions, got %d", len(rows))
	}
	orphanRows, _ := out["orphan_transactions"].([]map[string]any)
	if len(orphanRows) != 2 {
		t.Fatalf("orphan rows %d, want 2", len(orphanRows))
	}
	if out["dogego_orphan_tx_count"] != 2 {
		t.Fatalf("orphan count %v", out["dogego_orphan_tx_count"])
	}
	if out["dogego_sync_note"] == nil || out["dogego_sync_note"] == "" {
		t.Fatal("expected sync note when only orphans are present")
	}
	var sawAA, sawBB bool
	for _, row := range orphanRows {
		id, _ := row["txid"].(string)
		switch id {
		case "aa":
			sawAA = true
			if row["vsize"] != 226 || row["size"] != 226 {
				t.Fatalf("aa size row=%v", row)
			}
		case "bb":
			sawBB = true
			if row["vsize"] != 192 || row["size"] != 192 {
				t.Fatalf("bb size row=%v", row)
			}
		}
	}
	if !sawAA || !sawBB {
		t.Fatalf("missing sized orphan rows: %+v", orphanRows)
	}
}

func TestPeerFeeFilterMaxKoinuNilSafe(t *testing.T) {
	if peerFeeFilterMaxKoinu(StartConfig{}) != 0 {
		t.Fatal("nil PeerFeeFilterMax should yield 0")
	}
	cfg := StartConfig{PeerFeeFilterMax: func() uint64 { return 42 }}
	if peerFeeFilterMaxKoinu(cfg) != 42 {
		t.Fatal("expected 42")
	}
}

func TestMempoolDetailFeeRateRBFAndTime(t *testing.T) {
	// Test-only fixture: one confirmed coin and one mempool spend of that coin.
	var prev [32]byte
	prev[0] = 9
	u := store.NewUtxoCache()
	var op [36]byte
	copy(op[:32], prev[:])
	binary.LittleEndian.PutUint32(op[32:], 0)
	u.AddUtxoForTest(op, store.UtxoEntry{Value: 10_000_000, PkScript: []byte{0x51}, Height: 10})

	spend := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 0, Sequence: 0xfffffffd}},
		Vout:    []wire.TxOut{{Value: 9_000_000, PkScript: []byte{0x51}}},
	}
	raw, err := spend.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	pool := mempool.New(8)
	if err := pool.Add(raw); err != nil {
		t.Fatal(err)
	}
	out := MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, u, 0, nil)
	rows, _ := out["transactions"].([]map[string]any)
	if len(rows) != 1 {
		t.Fatalf("rows %d", len(rows))
	}
	row := rows[0]
	if row["fee_known"] != true {
		t.Fatalf("fee_known %v", row["fee_known"])
	}
	fee, _ := row["fee"].(float64)
	if fee != 0.01 {
		t.Fatalf("fee %v want 0.01", row["fee"])
	}
	rate, _ := row["fee_rate"].(float64)
	if rate <= 0 {
		t.Fatalf("fee_rate %v", row["fee_rate"])
	}
	vs, _ := row["vsize"].(int)
	if vs <= 0 {
		t.Fatalf("vsize %v", row["vsize"])
	}
	wantRate := float64(1_000_000*1000/int64(vs)) / 1e8
	if rate != wantRate {
		t.Fatalf("fee_rate %v want %v", rate, wantRate)
	}
	if row["bip125-replaceable"] != true {
		t.Fatalf("bip125 %v", row["bip125-replaceable"])
	}
	at, _ := row["time"].(int64)
	if at <= 0 {
		t.Fatalf("time %v", row["time"])
	}
	if out["total_fee"].(float64) != 0.01 {
		t.Fatalf("total_fee %v", out["total_fee"])
	}
	pct, _ := out["feerate_percentiles"].([]float64)
	if len(pct) != 5 || pct[2] <= 0 {
		t.Fatalf("percentiles %v", out["feerate_percentiles"])
	}
}

func TestMempoolDetailUnknownFeeIsNotAZeroRate(t *testing.T) {
	// Test-only fixture: mempool tx whose prevout is not in the UTXO cache.
	var prev [32]byte
	prev[0] = 3
	spend := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 0, Sequence: wire.SequenceFinal}},
		Vout:    []wire.TxOut{{Value: 1, PkScript: []byte{0x51}}},
	}
	raw, err := spend.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	pool := mempool.New(8)
	if err := pool.Add(raw); err != nil {
		t.Fatal(err)
	}
	out := MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, store.NewUtxoCache(), 0, nil)
	rows, _ := out["transactions"].([]map[string]any)
	if len(rows) != 1 {
		t.Fatalf("rows %d", len(rows))
	}
	if rows[0]["fee_known"] != false {
		t.Fatalf("fee_known %v", rows[0]["fee_known"])
	}
	if _, ok := rows[0]["fee_rate"]; ok {
		t.Fatalf("unknown fee must omit fee_rate, got %v", rows[0]["fee_rate"])
	}
}

func TestMempoolDetailLimitKeepsRowsAboveOldCap(t *testing.T) {
	pool := mempool.New(200)
	for i := 0; i < 130; i++ {
		// Test-only fixture: unique coinbase-shaped txs so the pool can hold 130 rows.
		tx := &wire.Tx{
			Version: 1,
			Vin:     []wire.TxIn{{PrevIdx: 0xffffffff, Sequence: wire.SequenceFinal, Script: []byte{byte(i), byte(i >> 8)}}},
			Vout:    []wire.TxOut{{Value: 1, PkScript: []byte{0x51}}},
		}
		raw, err := tx.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Add(raw); err != nil {
			t.Fatal(err)
		}
	}
	out := MempoolDetailForAPIWithStore(pool, 600, config.File{}, nil, nil, nil, nil, nil, 0, nil)
	rows, _ := out["transactions"].([]map[string]any)
	if len(rows) != 130 {
		t.Fatalf("returned %d want 130 (limit above 500 must not fall back to 120)", len(rows))
	}
	if out["transactions_total"] != 130 {
		t.Fatalf("total %v", out["transactions_total"])
	}
}

func TestAttachMempoolWalletFlagsSentAndReceived(t *testing.T) {
	cfg, _, spk := testWalletFastSetup(t)
	var prev [32]byte
	prev[0] = 9
	if err := cfg.ActiveWallet().SeedOwnedCoinsFromUtxoRows([]store.UtxoDumpRow{{
		TxID: mempool.TxIDDisplayHex(prev), Vout: 1, Value: 20_000_000, Height: 100, PkScript: spk,
	}}); err != nil {
		t.Fatal(err)
	}
	send := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 1, Sequence: wire.SequenceFinal}},
		Vout:    []wire.TxOut{{Value: 12_000_000, PkScript: []byte{0x51}}, {Value: 7_000_000, PkScript: spk}},
	}
	sendRaw, err := send.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var foreign [32]byte
	foreign[0] = 0x55
	recv := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: foreign, PrevIdx: 0, Sequence: wire.SequenceFinal}},
		Vout:    []wire.TxOut{{Value: 3_000_000, PkScript: spk}},
	}
	recvRaw, err := recv.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	pool := mempool.New(8)
	if err := pool.Add(sendRaw); err != nil {
		t.Fatal(err)
	}
	if err := pool.Add(recvRaw); err != nil {
		t.Fatal(err)
	}
	cfg.Pool = pool
	out := MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, nil, 0, nil)
	attachMempoolWalletFlags(cfg, out)
	rows, _ := out["transactions"].([]map[string]any)
	got := map[string]string{}
	for _, row := range rows {
		id, _ := row["txid"].(string)
		role, _ := row["wallet"].(string)
		got[id] = role
	}
	if got[mempool.TxIDDisplayHex(send.TxHash())] != "sent" {
		t.Fatalf("send flag %v", got)
	}
	if got[mempool.TxIDDisplayHex(recv.TxHash())] != "received" {
		t.Fatalf("receive flag %v", got)
	}
}

func TestMempoolDashboardScriptShowsMonitorColumns(t *testing.T) {
	app, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(app)
	for _, want := range []string{
		"fee_rate",
		"bip125-replaceable",
		"mp-badge-rbf",
		"formatMempoolWait",
		"wallet === \"sent\"",
		"wallet === \"received\"",
		"/api/mempool?summary=1",
		"size_histogram",
		"loadMempoolTablePage",
		"data-mp-sort",
		"setMempoolTotalFeeStat",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	index, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(index)
	for _, want := range []string{"Fee rate", "In mempool", "mp-fullrbf", "mp-expiry", "mp-total-fee", "mp-miner-floor", "mp-nonstandard", "app.js?v=regtest2", "mp-kpi-row", "data-mp-sort=\"feerate\""} {
		if !strings.Contains(html, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
	for _, want := range []string{"dogego_rbf_inherited", "mempoolWaitReasonText", "mp-badge-slow", "refresh_sections", "extensionLiveRefreshBlocked"} {
		if !strings.Contains(src, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	// The page must not decide Stuck from the fee spread again: a quarter of
	// any mempool sits below its own 25th percentile.
	if strings.Contains(src, "mpPolicyP25") {
		t.Error("app.js still flags transactions from the 25th percentile feerate")
	}
}

// testMempoolCoin adds a test-only confirmed coin at output 0 and returns its txid bytes.
func testMempoolCoin(u *store.UtxoCache, tag byte, value int64) [32]byte {
	var prev [32]byte
	prev[0] = tag
	var op [36]byte
	copy(op[:32], prev[:])
	binary.LittleEndian.PutUint32(op[32:], 0)
	u.AddUtxoForTest(op, store.UtxoEntry{Value: value, PkScript: []byte{0x51}, Height: 10})
	return prev
}

// testMempoolSpend builds a test-only 60 byte tx that spends prev:0 and adds it to pool.
func testMempoolSpend(t *testing.T, pool *mempool.Pool, prev [32]byte, sequence uint32, outValue int64) *wire.Tx {
	t.Helper()
	tx := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, PrevIdx: 0, Sequence: sequence}},
		Vout:    []wire.TxOut{{Value: outValue, PkScript: []byte{0x51}}},
	}
	raw, err := tx.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Add(raw); err != nil {
		t.Fatal(err)
	}
	return tx
}

func mempoolRowsByTxID(t *testing.T, out map[string]any) map[string]map[string]any {
	t.Helper()
	rows, _ := out["transactions"].([]map[string]any)
	byID := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		id, _ := row["txid"].(string)
		byID[id] = row
	}
	return byID
}

// Core IsRBFOptIn: a tx is replaceable when an unconfirmed ancestor signals,
// even if its own inputs are final.
func TestMempoolRBFInheritedFromUnconfirmedParent(t *testing.T) {
	u := store.NewUtxoCache()
	pool := mempool.New(8)
	parent := testMempoolSpend(t, pool, testMempoolCoin(u, 1, 10_000_000), 0xfffffffd, 9_000_000)
	child := testMempoolSpend(t, pool, parent.TxHash(), wire.SequenceFinal, 8_000_000)
	final := testMempoolSpend(t, pool, testMempoolCoin(u, 2, 10_000_000), wire.SequenceFinal, 9_000_000)
	// 0xfffffffe enables locktime only. It is not a BIP125 signal.
	locktimeOnly := testMempoolSpend(t, pool, testMempoolCoin(u, 3, 10_000_000), 0xfffffffe, 9_000_000)

	rows := mempoolRowsByTxID(t, MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, u, 0, nil))
	p := rows[mempool.TxIDDisplayHex(parent.TxHash())]
	c := rows[mempool.TxIDDisplayHex(child.TxHash())]
	f := rows[mempool.TxIDDisplayHex(final.TxHash())]
	l := rows[mempool.TxIDDisplayHex(locktimeOnly.TxHash())]
	if p["bip125-replaceable"] != true || p["dogego_rbf_inherited"] != nil {
		t.Fatalf("signaling parent: %v inherited=%v", p["bip125-replaceable"], p["dogego_rbf_inherited"])
	}
	if c["bip125-replaceable"] != true || c["dogego_rbf_inherited"] != true {
		t.Fatalf("child of a signaling parent: %v inherited=%v", c["bip125-replaceable"], c["dogego_rbf_inherited"])
	}
	if f["bip125-replaceable"] != false {
		t.Fatalf("final tx flagged replaceable: %v", f["bip125-replaceable"])
	}
	if l["bip125-replaceable"] != false {
		t.Fatalf("nSequence 0xfffffffe flagged replaceable: %v", l["bip125-replaceable"])
	}
}

// Two txs that both pay more than the miner floor are both fine, whatever the
// gap between their feerates.
func TestMempoolStuckIgnoresFeeSpread(t *testing.T) {
	u := store.NewUtxoCache()
	pool := mempool.New(8)
	cheap := testMempoolSpend(t, pool, testMempoolCoin(u, 1, 10_000_000), wire.SequenceFinal, 9_900_000)  // 0.001 DOGE fee
	rich := testMempoolSpend(t, pool, testMempoolCoin(u, 2, 100_000_000), wire.SequenceFinal, 50_000_000) // 0.5 DOGE fee
	rows := mempoolRowsByTxID(t, MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, u, 0, nil))
	for name, tx := range map[string]*wire.Tx{"cheap": cheap, "rich": rich} {
		row := rows[mempool.TxIDDisplayHex(tx.TxHash())]
		if row["fee_known"] != true {
			t.Fatalf("%s: fee not resolved", name)
		}
		if w, ok := row["dogego_wait"]; ok {
			t.Fatalf("%s pays above the miner floor but is flagged %v", name, w)
		}
	}
}

// Core mines the best package first. A high-fee parent goes in alone, so it
// cannot carry a zero-fee sibling and the child that spends both.
func TestMempoolBelowMinerFloorFollowsCoreOrder(t *testing.T) {
	// Test-only fixtures: names stand in for txids.
	entries := []mempool.MemPoolVerboseEntry{
		{TxID: "rich"},
		{TxID: "poor"},
		{TxID: "child", Depends: []string{"rich", "poor"}},
		{TxID: "unknown"},
	}
	fees := map[string]mempoolDashFee{
		"rich":  {feeKoinu: 1_000_000, vsize: 100, known: true},
		"poor":  {feeKoinu: 0, vsize: 100, known: true},
		"child": {feeKoinu: 0, vsize: 100, known: true},
	}
	below := mempoolBelowMinerFloor(entries, fees, uint64(consensus.DefaultBlockMinTxFeePerKB))
	if below["rich"] {
		t.Fatal("a tx paying ten times the floor is not below it")
	}
	if !below["poor"] || !below["child"] {
		t.Fatalf("below=%v; the zero-fee parent and child must be flagged", below)
	}
	if below["unknown"] {
		t.Fatal("a tx with an unknown fee must never be flagged")
	}
}

func TestAttachMempoolNetworkPolicy(t *testing.T) {
	for network, want := range map[string]bool{"mainnet": true, "testnet": false} {
		out := map[string]any{}
		attachMempoolNetworkPolicy(StartConfig{Network: network}, out)
		if got, ok := out["dogego_requirestandard"].(bool); !ok || got != want {
			t.Fatalf("%s: dogego_requirestandard=%v want %v", network, out["dogego_requirestandard"], want)
		}
	}
}

// Core's miner skips a package below -blockmintxfee (0.01 DOGE/kB) and takes a
// low-fee parent when a child pays enough for both.
func TestMempoolStuckBelowMinerFloorAndCPFP(t *testing.T) {
	u := store.NewUtxoCache()
	pool := mempool.New(8)
	// 10,000 koinu over 60 bytes: above the 0.001 DOGE/kB relay minimum, below the miner floor.
	low := testMempoolSpend(t, pool, testMempoolCoin(u, 1, 10_000_000), wire.SequenceFinal, 9_990_000)
	lowID := mempool.TxIDDisplayHex(low.TxHash())

	out := MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, u, 0, nil)
	if got := mempoolRowsByTxID(t, out)[lowID]["dogego_wait"]; got != "low_fee" {
		t.Fatalf("tx below the miner floor: dogego_wait=%v want low_fee", got)
	}
	if out["dogego_blockmintxfee"] != 0.01 {
		t.Fatalf("miner floor %v want 0.01 DOGE/kB", out["dogego_blockmintxfee"])
	}

	child := testMempoolSpend(t, pool, low.TxHash(), wire.SequenceFinal, 9_490_000) // 0.005 DOGE fee
	rows := mempoolRowsByTxID(t, MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, u, 0, nil))
	if w, ok := rows[lowID]["dogego_wait"]; ok {
		t.Fatalf("parent paid for by its child is still flagged %v", w)
	}
	if w, ok := rows[mempool.TxIDDisplayHex(child.TxHash())]["dogego_wait"]; ok {
		t.Fatalf("paying child flagged %v", w)
	}
}

func TestMempoolWaitFlagReasons(t *testing.T) {
	const now = int64(1_000_000)
	const expiry = int64(24 * 3600)
	cases := []struct {
		name            string
		belowFloor      bool
		belowNodeMin    bool
		addedSecondsAgo int64
		want            string
	}{
		{"fresh paying tx", false, false, 30, ""},
		{"just under an hour", false, false, 3599, ""},
		{"an hour with a good fee", false, false, 3600, "slow"},
		{"below miner floor", true, false, 30, "low_fee"},
		{"below node minimum only", false, true, 30, "below_min"},
		{"miner floor outranks node minimum", true, true, 30, "low_fee"},
		{"just under 75% of expiry", true, false, 18*3600 - 1, "low_fee"},
		{"75% of expiry outranks the rest", true, true, 18 * 3600, "expiring"},
	}
	for _, c := range cases {
		if got := mempoolWaitFlag(c.belowFloor, c.belowNodeMin, now-c.addedSecondsAgo, now, expiry); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	if got := mempoolWaitFlag(false, false, 0, now, expiry); got != "" {
		t.Errorf("unknown entry time must not be flagged, got %q", got)
	}
}

// The bootstrap snapshot runs without chainstate. A fee left unknown there must
// resolve on the next request that has the UTXO cache.
func TestMempoolFeeResolvesAfterSnapshotWithoutUtxo(t *testing.T) {
	u := store.NewUtxoCache()
	pool := mempool.New(8)
	tx := testMempoolSpend(t, pool, testMempoolCoin(u, 1, 10_000_000), wire.SequenceFinal, 9_000_000)
	id := mempool.TxIDDisplayHex(tx.TxHash())

	first := mempoolRowsByTxID(t, MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, nil, 0, nil))
	if first[id]["fee_known"] != false {
		t.Fatalf("without chainstate the fee must be unknown, got %v", first[id]["fee_known"])
	}
	second := mempoolRowsByTxID(t, MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, u, 0, nil))
	if second[id]["fee_known"] != true || second[id]["fee"] != 0.01 {
		t.Fatalf("fee not resolved once chainstate is available: known=%v fee=%v", second[id]["fee_known"], second[id]["fee"])
	}
}

// A resolved fee is kept for the life of the tx: a later request must not look
// its inputs up again.
func TestMempoolFeeCacheKeepsResolvedRows(t *testing.T) {
	u := store.NewUtxoCache()
	pool := mempool.New(8)
	tx := testMempoolSpend(t, pool, testMempoolCoin(u, 1, 10_000_000), wire.SequenceFinal, 9_000_000)
	id := mempool.TxIDDisplayHex(tx.TxHash())
	if rows := mempoolRowsByTxID(t, MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, u, 0, nil)); rows[id]["fee_known"] != true {
		t.Fatal("fee not resolved on the first request")
	}
	// An empty cache cannot answer the lookup, so a known fee proves it was reused.
	rows := mempoolRowsByTxID(t, MempoolDetailForAPIWithStore(pool, 10, config.File{}, nil, nil, nil, nil, store.NewUtxoCache(), 0, nil))
	if rows[id]["fee_known"] != true || rows[id]["fee"] != 0.01 {
		t.Fatalf("resolved fee was looked up again: known=%v fee=%v", rows[id]["fee_known"], rows[id]["fee"])
	}
}

func TestMempoolDetailSummaryHistogramAndPagedSort(t *testing.T) {
	pool := mempool.New(20)
	for i := 0; i < 5; i++ {
		// Test-only fixture: unique coinbase-shaped txs with different sizes.
		tx := &wire.Tx{
			Version: 1,
			Vin:     []wire.TxIn{{PrevIdx: 0xffffffff, Sequence: wire.SequenceFinal, Script: []byte{byte(i + 1), 0x51, 0x52, byte(i)}}},
			Vout:    []wire.TxOut{{Value: 1, PkScript: []byte{0x51}}},
		}
		raw, err := tx.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if err := pool.Add(raw); err != nil {
			t.Fatal(err)
		}
	}
	sum := mempoolDetailForAPIQuery(pool, config.File{}, nil, nil, nil, nil, nil, 0, nil, mempoolDetailQuery{SummaryOnly: true})
	rows, _ := sum["transactions"].([]map[string]any)
	if len(rows) != 0 {
		t.Fatalf("summary returned %d rows", len(rows))
	}
	hist, _ := sum["size_histogram"].([]map[string]any)
	if len(hist) == 0 {
		t.Fatal("summary missing size histogram")
	}
	total := 0
	for _, b := range hist {
		n, _ := b["count"].(int)
		total += n
	}
	if total != 5 {
		t.Fatalf("histogram count %d want 5", total)
	}
	page := mempoolDetailForAPIQuery(pool, config.File{}, nil, nil, nil, nil, nil, 0, nil, mempoolDetailQuery{
		Limit: 2, Offset: 0, Sort: "vsize", Order: "desc", Paged: true,
	})
	got, _ := page["transactions"].([]map[string]any)
	if len(got) != 2 {
		t.Fatalf("page rows %d want 2", len(got))
	}
	if page["transactions_matched"] != 5 {
		t.Fatalf("matched %v", page["transactions_matched"])
	}
	v0, _ := got[0]["vsize"].(int)
	v1, _ := got[1]["vsize"].(int)
	if v0 < v1 {
		t.Fatalf("vsize desc page %d then %d", v0, v1)
	}
	filtered := mempoolDetailForAPIQuery(pool, config.File{}, nil, nil, nil, nil, nil, 0, nil, mempoolDetailQuery{
		Limit: 10, Sort: "txid", Order: "asc", Query: got[0]["txid"].(string)[:8], Paged: true,
	})
	match, _ := filtered["transactions"].([]map[string]any)
	if len(match) == 0 {
		t.Fatal("txid filter returned no rows")
	}
}
