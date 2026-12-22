// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import "sync/atomic"

var incrementalRelayFeePerKB atomic.Uint64

var blockMinTxFeePerKB atomic.Uint64

func init() {
	incrementalRelayFeePerKB.Store(uint64(DefaultIncrementalRelayFeePerKB))
	blockMinTxFeePerKB.Store(uint64(DefaultBlockMinTxFeePerKB))
}

// IncrementalRelayFeePerKB returns the configured incremental relay rate (koinu per kB).
func IncrementalRelayFeePerKB() uint64 {
	return incrementalRelayFeePerKB.Load()
}

// SetIncrementalRelayFeePerKB sets the incremental relay rate (Core -incrementalrelayfee).
// Values below 1 are ignored (default retained).
func SetIncrementalRelayFeePerKB(koinuPerKB uint64) {
	if koinuPerKB < 1 {
		return
	}
	incrementalRelayFeePerKB.Store(koinuPerKB)
}

// WalletIncrementalRelayFeePerKB is the rate the wallet adds when it bumps a
// fee: the larger of the node incremental rate and Core's
// WALLET_INCREMENTAL_RELAY_FEE (rpcwallet.cpp bumpfee).
func WalletIncrementalRelayFeePerKB() uint64 {
	incr := IncrementalRelayFeePerKB()
	if incr < uint64(DefaultWalletIncrementalRelayFeePerKB) {
		return uint64(DefaultWalletIncrementalRelayFeePerKB)
	}
	return incr
}

// BlockMinTxFeePerKB returns the lowest package feerate a block template
// includes, in koinu per kB (Core -blockmintxfee).
func BlockMinTxFeePerKB() uint64 {
	return blockMinTxFeePerKB.Load()
}

// SetBlockMinTxFeePerKB sets the block template feerate floor. Zero disables
// the floor, as -blockmintxfee=0 does in Core.
func SetBlockMinTxFeePerKB(koinuPerKB uint64) {
	blockMinTxFeePerKB.Store(koinuPerKB)
}
