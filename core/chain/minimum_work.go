// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain

import (
	"math/big"
)

// minimumChainWorkHex is Core consensus.nMinimumChainWork (display hex, big-endian uint256).
const (
	mainnetMinimumChainWorkHex = "000000000000000000000000000000000000000000000e993d2aa86cf246a49b"
)

var (
	mainnetMinimumChainWork *big.Int
)

func init() {
	mainnetMinimumChainWork, _ = new(big.Int).SetString(mainnetMinimumChainWorkHex, 16)
}

// MinimumChainWork returns Core nMinimumChainWork for the network (nil if none / zero).
func MinimumChainWork(net Network) *big.Int {
	hex := MinimumChainWorkHex(net)
	if hex == "" {
		return nil
	}
	if net == MainnetDogecoin && mainnetMinimumChainWork != nil {
		return new(big.Int).Set(mainnetMinimumChainWork)
	}
	w, ok := new(big.Int).SetString(hex, 16)
	if !ok {
		return nil
	}
	return w
}

// MinimumChainWorkHex returns the Core minimum chain work as lowercase hex (empty if none).
func MinimumChainWorkHex(net Network) string {
	spec, ok := SpecFor(net)
	if !ok {
		return ""
	}
	return spec.MinimumChainWorkHex
}

// MinimumChainWorkForRPCChain maps RPC chain name (main / test / regtest) to minimum work.
func MinimumChainWorkForRPCChain(chainName string) (*big.Int, bool) {
	spec, ok := SpecByName(chainName)
	if !ok {
		return nil, false
	}
	w := MinimumChainWork(spec.Net)
	return w, w != nil
}
