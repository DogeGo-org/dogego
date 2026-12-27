// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package ui

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dogego/config"
	"dogego/consensus"
	"dogego/mempool"
	"dogego/store"
	"dogego/wire"
)

const mempoolDetailMaxRows = 10000

// mempoolBlockMinTxFeePerKB is the block template floor (Dogecoin Core
// DEFAULT_BLOCK_MIN_TX_FEE, 0.01 DOGE/kB). A miner on Core defaults, and this
// node's own template, leave a package out of a block when the package pays
// less than this, even though the relay minimum that admits it to the mempool
// is ten times lower.
func mempoolBlockMinTxFeePerKB() uint64 {
	return consensus.BlockMinTxFeePerKB()
}

// mempoolSlowAfterSec marks a tx that has waited far longer than Dogecoin's
// one minute block target while paying enough for a default miner.
const mempoolSlowAfterSec = int64(3600)

// mempoolFeeRetrySec spaces out prevout lookups for a tx whose inputs did not
// resolve, so a refresh does not hit chainstate again for the same rows.
const mempoolFeeRetrySec = int64(15)

func koinuPerKBToDOGE(k uint64) float64 {
	if k == 0 {
		return 0
	}
	return float64(k) / 1e8
}

func mempoolDetailView(pool *mempool.Pool, utxo *store.UtxoCache, txIndex *store.TxIndex, blocks *store.RawBlockStore) consensus.PrevOutView {
	if utxo != nil {
		return consensus.AdmissionPrevOutViewWithUtxo(pool, utxo, txIndex, blocks)
	}
	return consensus.AdmissionPrevOutView(pool, txIndex, blocks)
}

// mempoolDashboardPrevOutView resolves fees from in-mempool parents and the UTXO
// cache. Raw block reads stay off the dashboard poll so a table refresh cannot
// stall chainstate the way a full prevout walk did for getmempoolinfo.
func mempoolDashboardPrevOutView(pool *mempool.Pool, utxo *store.UtxoCache) consensus.PrevOutView {
	if pool == nil && utxo == nil {
		return nil
	}
	if utxo == nil {
		return consensus.AdmissionPrevOutView(pool, nil, nil)
	}
	return consensus.AdmissionPrevOutViewWithUtxo(pool, utxo, nil, nil)
}

func mempoolDetailFeeratePercentiles(pool *mempool.Pool, view consensus.PrevOutView) []float64 {
	out := []float64{0, 0, 0, 0, 0}
	if pool == nil || view == nil {
		return out
	}
	rates, weights := consensus.CollectMempoolFeerateSamples(pool.RawBlobs(), view)
	p := consensus.FeeratePercentilesKoinuPerKB(rates, weights)
	for i, k := range p {
		out[i] = float64(k) / 1e8
	}
	return out
}

func mempoolDetailFeesForTxID(pool *mempool.Pool, view consensus.PrevOutView, txid string) map[string]any {
	fees := map[string]any{
		"base":       0.0,
		"modified":   0.0,
		"ancestor":   0.0,
		"descendant": 0.0,
	}
	if pool == nil || view == nil || txid == "" {
		return fees
	}
	raw, err := pool.GetRawByTxID(txid)
	if err != nil {
		return fees
	}
	tx, err := wire.DeserializeTx(raw)
	if err != nil || tx == nil {
		return fees
	}
	report, err := consensus.PackageFeeReportForTx(tx, pool, view)
	if err != nil {
		return fees
	}
	base := float64(report.BaseFeeKoinu) / 1e8
	fees["base"] = base
	fees["modified"] = base
	fees["ancestor"] = float64(report.AncestorFeeKoinu) / 1e8
	fees["descendant"] = float64(report.DescendantFeeKoinu) / 1e8
	return fees
}

// mempoolDashFee is what the dashboard knows about one pooled tx. A tx's fee
// and its own BIP125 signal never change for a given txid, so a resolved entry
// is kept until the tx leaves the pool.
type mempoolDashFee struct {
	feeKoinu       int64
	rateKoinuPerKB uint64
	vsize          int
	known          bool
	signals        bool  // an input of this tx signals BIP125 (nSequence <= 0xfffffffd)
	parsed         bool  // the raw tx was decoded, so signals is final
	triedAt        int64 // unix seconds of the last chainstate lookup that left the fee unknown
}

var mempoolDashFees struct {
	mu   sync.Mutex
	pool *mempool.Pool
	byTx map[string]mempoolDashFee
}

// mempoolDashFeeSnapshot returns fee data for every pooled tx. Only txs not yet
// resolved are looked up, and a tx whose inputs did not resolve is retried at
// most every mempoolFeeRetrySec. With a nil utxo only in-mempool parents are
// consulted, which keeps callers that hold the live feed lock off chainstate.
func mempoolDashFeeSnapshot(pool *mempool.Pool, utxo *store.UtxoCache, entries []mempool.MemPoolVerboseEntry) map[string]mempoolDashFee {
	out := make(map[string]mempoolDashFee, len(entries))
	if pool == nil {
		return out
	}
	now := time.Now().Unix()
	var todo []mempool.MemPoolVerboseEntry
	mempoolDashFees.mu.Lock()
	if mempoolDashFees.pool == pool {
		for _, e := range entries {
			got, ok := mempoolDashFees.byTx[e.TxID]
			if !ok {
				todo = append(todo, e)
				continue
			}
			out[e.TxID] = got
			if got.known && got.parsed {
				continue
			}
			if utxo != nil && now-got.triedAt >= mempoolFeeRetrySec {
				todo = append(todo, e)
			}
		}
	} else {
		todo = entries
	}
	mempoolDashFees.mu.Unlock()

	// Lookups run outside the cache lock so a slow chainstate read holds up
	// this request only.
	if len(todo) > 0 {
		view := mempoolDashboardPrevOutView(pool, utxo)
		for _, e := range todo {
			snap := out[e.TxID]
			raw, err := pool.GetRawByTxID(e.TxID)
			if err != nil {
				out[e.TxID] = snap
				continue
			}
			tx, err := wire.DeserializeTx(raw)
			if err != nil || tx == nil {
				out[e.TxID] = snap
				continue
			}
			snap.signals = wire.IsBIP125Replaceable(tx)
			snap.parsed = true
			snap.vsize = e.VSize
			if snap.vsize <= 0 {
				snap.vsize = e.Size
			}
			if snap.vsize <= 0 {
				snap.vsize = len(raw)
			}
			if view != nil {
				if fee, err := consensus.TxFee(tx, view); err == nil && fee >= 0 {
					snap.feeKoinu = fee
					snap.known = true
					if snap.vsize > 0 {
						snap.rateKoinuPerKB = uint64(fee * 1000 / int64(snap.vsize))
					}
				}
			}
			if !snap.known && utxo != nil {
				snap.triedAt = now
			}
			out[e.TxID] = snap
		}
	}

	// Storing only the current entries drops txs that left the pool.
	mempoolDashFees.mu.Lock()
	mempoolDashFees.pool = pool
	mempoolDashFees.byTx = out
	mempoolDashFees.mu.Unlock()
	return out
}

// mempoolFeeTotals returns the weighted feerate percentiles (p10, p25, p50,
// p75, p90 in DOGE/kB) and the fee sum in DOGE over txs whose fee is known.
func mempoolFeeTotals(entries []mempool.MemPoolVerboseEntry, fees map[string]mempoolDashFee) ([]float64, float64) {
	pct := []float64{0, 0, 0, 0, 0}
	var rates []uint64
	var weights []int
	var totalKoinu int64
	for _, e := range entries {
		snap := fees[e.TxID]
		if !snap.known {
			continue
		}
		totalKoinu += snap.feeKoinu
		if snap.rateKoinuPerKB > 0 && snap.vsize > 0 {
			rates = append(rates, snap.rateKoinuPerKB)
			weights = append(weights, snap.vsize)
		}
	}
	if len(rates) > 0 {
		p := consensus.FeeratePercentilesKoinuPerKB(rates, weights)
		for i, k := range p {
			pct[i] = float64(k) / 1e8
		}
	}
	return pct, float64(totalKoinu) / 1e8
}

// mempoolReplaceable mirrors Core IsRBFOptIn: a pooled tx is BIP125 replaceable
// when one of its own inputs signals, or when any unconfirmed ancestor signals.
// Replacing that ancestor evicts its descendants too. The second return value
// lists txs that are replaceable only through an ancestor.
func mempoolReplaceable(entries []mempool.MemPoolVerboseEntry, fees map[string]mempoolDashFee) (replaceable, inherited map[string]bool) {
	parents := make(map[string][]string, len(entries))
	for _, e := range entries {
		parents[e.TxID] = e.Depends
	}
	replaceable = make(map[string]bool, len(entries))
	inherited = make(map[string]bool)
	state := make(map[string]int8, len(entries)) // 0 unvisited, 1 in progress, 2 done
	var visit func(id string) bool
	visit = func(id string) bool {
		if state[id] == 2 {
			return replaceable[id]
		}
		if state[id] == 1 {
			return false
		}
		state[id] = 1
		own := fees[id].signals
		viaParent := false
		for _, pid := range parents[id] {
			if visit(pid) {
				viaParent = true
			}
		}
		state[id] = 2
		if own || viaParent {
			replaceable[id] = true
			if !own {
				inherited[id] = true
			}
		}
		return replaceable[id]
	}
	for _, e := range entries {
		visit(e.TxID)
	}
	return replaceable, inherited
}

// mempoolBelowMinerFloor returns txs a miner on Dogecoin Core defaults would
// leave out. Core's BlockAssembler picks packages by ancestor feerate and stops
// at floorPerKB, so a low-fee parent still gets mined when a child pays enough
// for both (CPFP). What is left after that selection is below the floor. A tx
// with an unknown fee is never reported.
func mempoolBelowMinerFloor(entries []mempool.MemPoolVerboseEntry, fees map[string]mempoolDashFee, floorPerKB uint64) map[string]bool {
	below := make(map[string]bool)
	if floorPerKB == 0 || len(entries) == 0 {
		return below
	}
	// The same selection the block template runs, with no block size limit.
	// A tx with an unknown fee is left out of the graph, so its children are
	// judged on their own fees.
	graph := consensus.MinerPackageGraph{
		Parents: make(map[string][]string, len(entries)),
		Fees:    make(map[string]int64, len(entries)),
		Sizes:   make(map[string]int, len(entries)),
	}
	for _, e := range entries {
		snap := fees[e.TxID]
		if !snap.known || snap.vsize <= 0 {
			continue
		}
		graph.Parents[e.TxID] = e.Depends
		graph.Fees[e.TxID] = snap.feeKoinu
		graph.Sizes[e.TxID] = snap.vsize
	}
	taken := make(map[string]bool, len(graph.Sizes))
	consensus.SelectMinerPackages(graph, floorPerKB, func(pkg []string) bool {
		for _, id := range pkg {
			taken[id] = true
		}
		return true
	})
	for id := range graph.Sizes {
		if !taken[id] {
			below[id] = true
		}
	}
	return below
}

func mempoolFeeMaps(snap mempoolDashFee) (fees map[string]any, feeDOGE, rateDOGE float64, known bool) {
	if !snap.known {
		return map[string]any{"base": 0.0, "modified": 0.0, "ancestor": 0.0, "descendant": 0.0}, 0, 0, false
	}
	feeDOGE = float64(snap.feeKoinu) / 1e8
	rateDOGE = float64(snap.rateKoinuPerKB) / 1e8
	fees = map[string]any{
		"base":              feeDOGE,
		"modified":          feeDOGE,
		"ancestor":          feeDOGE,
		"descendant":        feeDOGE,
		"effective-feerate": rateDOGE,
	}
	return fees, feeDOGE, rateDOGE, true
}

func clampMempoolDetailLimit(limit int) int {
	if limit <= 0 {
		return 120
	}
	if limit > mempoolDetailMaxRows {
		return mempoolDetailMaxRows
	}
	return limit
}

// mempoolDetailQuery is the dashboard table window. SummaryOnly skips row
// payloads so the size chart can load from a histogram of the whole pool.
type mempoolDetailQuery struct {
	Limit       int
	Offset      int
	Sort        string
	Order       string
	Query       string
	SummaryOnly bool
	Paged       bool
	WalletRoles map[string]string
}

var mempoolSizeEdges = []int{0, 200, 300, 400, 600, 1000, 2000, 5000, 10000}

func mempoolSizeHistogram(entries []mempool.MemPoolVerboseEntry, orphanRows []map[string]any) []map[string]any {
	counts := make([]int, len(mempoolSizeEdges))
	add := func(n int) {
		if n <= 0 {
			return
		}
		for i := 0; i < len(mempoolSizeEdges)-1; i++ {
			if n < mempoolSizeEdges[i+1] {
				counts[i]++
				return
			}
		}
		counts[len(counts)-1]++
	}
	for _, e := range entries {
		n := e.VSize
		if n <= 0 {
			n = e.Size
		}
		add(n)
	}
	for _, row := range orphanRows {
		n, _ := row["vsize"].(int)
		if n <= 0 {
			n, _ = row["size"].(int)
		}
		add(n)
	}
	out := make([]map[string]any, 0, len(counts))
	for i, c := range counts {
		lo := mempoolSizeEdges[i]
		label := ""
		hi := 0
		if i+1 < len(mempoolSizeEdges) {
			hi = mempoolSizeEdges[i+1]
			label = strconv.Itoa(lo) + "-" + strconv.Itoa(hi) + " vB"
		} else {
			label = "≥" + strconv.Itoa(lo) + " vB"
		}
		item := map[string]any{"label": label, "count": c, "lo": lo}
		if hi > 0 {
			item["hi"] = hi
		}
		out = append(out, item)
	}
	return out
}

// MempoolDetailForAPI returns a Core getmempoolinfo-shaped subset plus a capped list of txs (verbose rows).
func MempoolDetailForAPI(pool *mempool.Pool, limit int, conf config.File, orphanCount func() int) map[string]any {
	return MempoolDetailForAPIWithStore(pool, limit, conf, orphanCount, nil, nil, nil, nil, 0, nil)
}

// MempoolDetailForAPIWithStore fills fees and feerate_percentiles when prevouts resolve.
// peerFeeFilterKoinuPerKB is the max BIP133 feefilter from connected peers (0 if none).
func MempoolDetailForAPIWithStore(pool *mempool.Pool, limit int, conf config.File, orphanCount func() int, orphanTxIDs func() []string, txIndex *store.TxIndex, blocks *store.RawBlockStore, utxo *store.UtxoCache, peerFeeFilterKoinuPerKB uint64, orphanSizes func() map[string]int) map[string]any {
	return mempoolDetailForAPIQuery(pool, conf, orphanCount, orphanTxIDs, txIndex, blocks, utxo, peerFeeFilterKoinuPerKB, orphanSizes, mempoolDetailQuery{Limit: limit})
}

func mempoolDetailForAPIQuery(pool *mempool.Pool, conf config.File, orphanCount func() int, orphanTxIDs func() []string, txIndex *store.TxIndex, blocks *store.RawBlockStore, utxo *store.UtxoCache, peerFeeFilterKoinuPerKB uint64, orphanSizes func() map[string]int, q mempoolDetailQuery) map[string]any {
	if pool == nil {
		return map[string]any{
			"loaded":      false,
			"dogego_note": "Mempool not available in this process",
		}
	}
	limit := q.Limit
	if q.SummaryOnly {
		limit = 0
	} else if q.Paged {
		if limit <= 0 {
			limit = 60
		}
		if limit > 200 {
			limit = 200
		}
	} else {
		limit = clampMempoolDetailLimit(limit)
	}
	entries, err := pool.SortedMemPoolVerbose()
	if err != nil {
		return map[string]any{"loaded": true, "error": err.Error()}
	}
	n := len(entries)
	feeByTx := mempoolDashFeeSnapshot(pool, utxo, entries)
	pct, totalFee := mempoolFeeTotals(entries, feeByTx)
	replaceable, rbfInherited := mempoolReplaceable(entries, feeByTx)
	minerFloor := mempoolBlockMinTxFeePerKB()
	belowFloor := mempoolBelowMinerFloor(entries, feeByTx, minerFloor)
	shown := entries
	if !q.Paged && !q.SummaryOnly && n > limit {
		shown = entries[:limit]
	}
	// txIndex/blocks stay unused here: dashboard fees use the UTXO cache only.
	_ = txIndex
	_ = blocks
	minCfg := conf.MinRelayTxFeeKoinuPerKB
	if minCfg == 0 {
		minCfg = uint64(consensus.DefaultMinRelayTxFeePerKB)
	}
	rolling := pool.MinRelayFeePerKB()
	configuredMin := uint64(consensus.MinRelayTxFeePerKB())
	effectiveMin := consensus.EffectiveMinRelayFeePerKB(0, rolling)
	if effectiveMin < configuredMin {
		effectiveMin = configuredMin
	}
	expiryHours := pool.ExpiryHours()
	expirySec := int64(expiryHours) * 3600
	if expirySec <= 0 {
		expirySec = 24 * 3600
	}
	now := time.Now().Unix()
	buildAccepted := func(e mempool.MemPoolVerboseEntry) map[string]any {
		snap := feeByTx[e.TxID]
		fees, feeDOGE, rateDOGE, known := mempoolFeeMaps(snap)
		row := map[string]any{
			"txid":               e.TxID,
			"size":               e.Size,
			"vsize":              e.VSize,
			"depends":            e.Depends,
			"fees":               fees,
			"time":               e.Time,
			"height":             e.Height,
			"bip125-replaceable": replaceable[e.TxID],
			"fee_known":          known,
		}
		if rbfInherited[e.TxID] {
			row["dogego_rbf_inherited"] = true
		}
		if known {
			row["fee"] = feeDOGE
			row["fee_rate"] = rateDOGE
		}
		belowNodeMin := known && snap.rateKoinuPerKB < effectiveMin
		if wait := mempoolWaitFlag(belowFloor[e.TxID], belowNodeMin, e.Time, now, expirySec); wait != "" {
			row["dogego_wait"] = wait
		}
		if role := q.WalletRoles[strings.ToLower(e.TxID)]; role != "" {
			row["wallet"] = role
		}
		return row
	}
	allOrphans := collectMempoolOrphanRows(entries, orphanTxIDs, orphanSizes, 0)
	var rows []map[string]any
	var orphanRows []map[string]any
	matched := n
	offset := 0
	if q.SummaryOnly {
		rows = []map[string]any{}
		orphanRows = []map[string]any{}
	} else if q.Paged {
		page, pageMatched := pageMempoolDetailRows(entries, allOrphans, q, buildAccepted)
		rows = page
		matched = pageMatched
		offset = q.Offset
		if offset < 0 {
			offset = 0
		}
		orphanRows = []map[string]any{}
	} else {
		rows = make([]map[string]any, 0, len(shown))
		for _, e := range shown {
			rows = append(rows, buildAccepted(e))
		}
		orphanRows = collectMempoolOrphanRows(entries, orphanTxIDs, orphanSizes, limit)
	}
	incrCfg := conf.IncrementalRelayFeeKoinuPerKB
	if incrCfg == 0 {
		incrCfg = pool.IncrementalRelayFeePerKB()
	}
	maxMem := pool.MaxMempoolLimitBytes()
	maxOrphan := conf.MaxOrphanTx
	if maxOrphan <= 0 {
		maxOrphan = 100
	}
	oc := 0
	if orphanCount != nil {
		oc = orphanCount()
	}
	if oc == 0 && orphanTxIDs != nil {
		if ids := orphanTxIDs(); len(ids) > 0 {
			oc = len(ids)
		}
	}
	out := map[string]any{
		"loaded":                              true,
		"paused":                              pool.Paused(),
		"size":                                pool.Count(),
		"bytes":                               pool.TotalBytes(),
		"usage":                               pool.TotalBytes(),
		"maxmempool":                          maxMem,
		"dogego_max_transactions":             pool.MaxEntries(),
		"dogego_max_orphan_tx":                maxOrphan,
		"dogego_orphan_tx_count":              oc,
		"mempoolminfee":                       koinuPerKBToDOGE(effectiveMin),
		"minrelaytxfee":                       koinuPerKBToDOGE(configuredMin),
		"mempoolexpiry":                       expiryHours,
		"incrementalrelayfee":                 koinuPerKBToDOGE(incrCfg),
		"fullrbf":                             conf.MempoolFullRBF,
		"mempool_sequence":                    int64(pool.ChangeSequence()),
		"total_fee":                           totalFee,
		"transactions":                        rows,
		"transactions_total":                  n,
		"transactions_returned":               len(rows),
		"transactions_matched":                matched,
		"transactions_offset":                 offset,
		"orphan_transactions":                 orphanRows,
		"orphan_transactions_total":           oc,
		"size_histogram":                      mempoolSizeHistogram(entries, allOrphans),
		"dogego_config_minrelay_koinu":        minCfg,
		"dogego_config_incremental_koinu":     incrCfg,
		"dogego_mempool_rolling_minfee_koinu": rolling,
		"dogego_mempool_rolling_minfee":       koinuPerKBToDOGE(rolling),
		"dogego_peer_feefilter_max_koinu":     peerFeeFilterKoinuPerKB,
		"dogego_peer_feefilter_max":           koinuPerKBToDOGE(peerFeeFilterKoinuPerKB),
		"dogego_blockmintxfee_koinu":          minerFloor,
		"dogego_blockmintxfee":                koinuPerKBToDOGE(minerFloor),
		"dogego_slow_after_seconds":           mempoolSlowAfterSec,
		"feerate_percentiles":                 pct,
	}
	if oc > 0 && pool.Count() == 0 {
		out["dogego_sync_note"] = "Local mempool has no accepted transactions yet; peers have relayed transactions whose parents are not yet known to this node."
	}
	limits := consensus.MempoolRelayLimitsFromConfig(
		conf.MaxTxFeeKoinu,
		conf.LimitAncestorCount,
		conf.LimitDescendantCount,
		conf.LimitAncestorSizeKB,
		conf.LimitDescendantSizeKB,
	)
	out["package_policy"] = consensus.MempoolPackagePolicyMap(limits)
	sp := standardPolicyFromFile(conf)
	out["standard_policy"] = consensus.StandardPolicyMap(sp)
	out["permitbaremultisig"] = sp.AllowBareMultisig
	maxCarrier := sp.MaxDatacarrierBytes
	if maxCarrier <= 0 {
		maxCarrier = consensus.MaxDatacarrierBytes
	}
	out["maxdatacarriersize"] = maxCarrier
	switch {
	case rolling > 0 && rolling > minCfg:
		out["dogego_note"] = "mempoolminfee uses max(configured min, mempool rolling floor after eviction). Peer feefilter only affects what we announce to that peer."
	default:
		out["dogego_note"] = "Relay fees from dogecoinconf.json. Peer BIP133 feefilter is per-link (shown separately) and does not raise this node's admission floor."
	}
	if totalFee == 0 && pool.Count() > 0 {
		out["dogego_total_fee_note"] = "total_fee sums per-tx fees when prevouts resolve; may be 0 if prevouts are missing"
	}
	return out
}

// mempoolWaitFlag names the reason a pooled tx may not confirm, or "" when
// nothing stands out. The most urgent reason wins:
//
//	expiring   - past 75% of mempoolexpiry, this node drops it soon
//	low_fee    - below the default miner floor even counting paying children
//	below_min  - below this node's current admission floor, first to be evicted
//	slow       - has waited mempoolSlowAfterSec or longer
func mempoolWaitFlag(belowMinerFloor, belowNodeMin bool, addedAt, now, expirySec int64) string {
	age := int64(0)
	if addedAt > 0 && now > addedAt {
		age = now - addedAt
	}
	if expirySec > 0 && age >= (expirySec*3)/4 {
		return "expiring"
	}
	if belowMinerFloor {
		return "low_fee"
	}
	if belowNodeMin {
		return "below_min"
	}
	if age >= mempoolSlowAfterSec {
		return "slow"
	}
	return ""
}

// attachMempoolNetworkPolicy reports whether this network's mempool enforces
// the standard transaction rules (Core RequireStandard: mainnet yes, testnet no).
func attachMempoolNetworkPolicy(cfg StartConfig, out map[string]any) {
	if out == nil {
		return
	}
	if net, err := networkFromUISlug(cfg.Network); err == nil {
		out["dogego_requirestandard"] = net.RequireStandard()
	}
}

func peerFeeFilterMaxKoinu(cfg StartConfig) uint64 {
	if cfg.PeerFeeFilterMax == nil {
		return 0
	}
	return cfg.PeerFeeFilterMax()
}

func collectMempoolOrphanRows(entries []mempool.MemPoolVerboseEntry, orphanTxIDs func() []string, orphanSizes func() map[string]int, max int) []map[string]any {
	if orphanTxIDs == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		seen[strings.ToLower(e.TxID)] = struct{}{}
	}
	var sizes map[string]int
	if orphanSizes != nil {
		sizes = orphanSizes()
	}
	var rows []map[string]any
	for _, id := range orphanTxIDs() {
		if id == "" {
			continue
		}
		if _, ok := seen[strings.ToLower(id)]; ok {
			continue
		}
		row := map[string]any{
			"txid":        id,
			"orphan":      true,
			"dogego_wait": "orphan",
		}
		if sz := sizes[id]; sz > 0 {
			row["size"] = sz
			row["vsize"] = sz
		}
		rows = append(rows, row)
		if max > 0 && len(rows) >= max {
			break
		}
	}
	return rows
}

type mempoolPageItem struct {
	txid   string
	index  int
	vsize  int
	rate   float64
	known  bool
	time   int64
	flags  int
	orphan bool
	entry  *mempool.MemPoolVerboseEntry
	row    map[string]any
}

func mempoolFlagRank(orphan bool, wait string, rbf bool, wallet string) int {
	switch {
	case orphan:
		return 50
	case wait == "expiring" || wait == "low_fee" || wait == "below_min":
		return 40
	case wait == "slow":
		return 30
	case rbf:
		return 20
	case wallet == "sent":
		return 12
	case wallet == "received":
		return 11
	default:
		return 0
	}
}

func pageMempoolDetailRows(entries []mempool.MemPoolVerboseEntry, orphans []map[string]any, q mempoolDetailQuery, build func(mempool.MemPoolVerboseEntry) map[string]any) ([]map[string]any, int) {
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	items := make([]mempoolPageItem, 0, len(entries)+len(orphans))
	for i := range entries {
		e := entries[i]
		if needle != "" && !strings.Contains(strings.ToLower(e.TxID), needle) {
			continue
		}
		row := build(e)
		rate, _ := row["fee_rate"].(float64)
		known, _ := row["fee_known"].(bool)
		wait, _ := row["dogego_wait"].(string)
		rbf, _ := row["bip125-replaceable"].(bool)
		wallet, _ := row["wallet"].(string)
		vs := e.VSize
		if vs <= 0 {
			vs = e.Size
		}
		items = append(items, mempoolPageItem{
			txid: e.TxID, index: i, vsize: vs, rate: rate, known: known, time: e.Time,
			flags: mempoolFlagRank(false, wait, rbf, wallet), entry: &entries[i], row: row,
		})
	}
	for i, row := range orphans {
		id, _ := row["txid"].(string)
		if needle != "" && !strings.Contains(strings.ToLower(id), needle) {
			continue
		}
		vs, _ := row["vsize"].(int)
		items = append(items, mempoolPageItem{
			txid: id, index: len(entries) + i, vsize: vs, flags: mempoolFlagRank(true, "orphan", false, ""),
			orphan: true, row: row,
		})
	}
	sortKey := strings.ToLower(strings.TrimSpace(q.Sort))
	desc := strings.EqualFold(strings.TrimSpace(q.Order), "desc")
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		cmp := 0
		switch sortKey {
		case "txid":
			cmp = strings.Compare(strings.ToLower(a.txid), strings.ToLower(b.txid))
		case "flags":
			cmp = a.flags - b.flags
		case "vsize":
			cmp = a.vsize - b.vsize
		case "feerate", "fee_rate":
			switch {
			case a.known != b.known:
				if a.known {
					cmp = 1
				} else {
					cmp = -1
				}
			default:
				switch {
				case a.rate < b.rate:
					cmp = -1
				case a.rate > b.rate:
					cmp = 1
				}
			}
		case "time", "age", "in_mempool":
			switch {
			case a.time < b.time:
				cmp = -1
			case a.time > b.time:
				cmp = 1
			}
		default:
			cmp = a.index - b.index
		}
		if cmp == 0 {
			cmp = strings.Compare(strings.ToLower(a.txid), strings.ToLower(b.txid))
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
	matched := len(items)
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > matched {
		offset = matched
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 60
	}
	if limit > 200 {
		limit = 200
	}
	end := offset + limit
	if end > matched {
		end = matched
	}
	out := make([]map[string]any, 0, end-offset)
	for _, item := range items[offset:end] {
		out = append(out, item.row)
	}
	return out, matched
}
