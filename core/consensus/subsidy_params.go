// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import "dogego/chain"

// SubsidyParams holds height-dependent coinbase subsidy rules (Core Consensus::Params).
type SubsidyParams struct {
	SimplifiedRewards     bool
	HalvingInterval       int64
	TailRewardFromHeight1 bool // reboot testnet: 10k DOGE/block from height 1 (mainnet tail)
}

// LookupSubsidyParams returns subsidy parameters for height on Dogecoin networks.
func LookupSubsidyParams(net chain.Network, height int64) SubsidyParams {
	const mainHalving = int64(100_000)
	spec, ok := chain.SpecFor(net)
	if !ok {
		return SubsidyParams{SimplifiedRewards: true, HalvingInterval: mainHalving}
	}
	simplified := spec.SimplifiedRewards
	if spec.SimplifiedRewardsFromHeight > 0 && height < spec.SimplifiedRewardsFromHeight {
		simplified = false
	}
	halving := spec.HalvingInterval
	if halving <= 0 {
		halving = mainHalving
	}
	return SubsidyParams{
		SimplifiedRewards:     simplified,
		HalvingInterval:       halving,
		TailRewardFromHeight1: spec.TailRewardFromHeight1,
	}
}
