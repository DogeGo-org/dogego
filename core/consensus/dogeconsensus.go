// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"dogego/chain"
)

// PowLimitHex is Dogecoin main/test pow limit (same ~uint256(0)>>20).
const PowLimitHex = chain.DogePowLimitHex

// DogeConsensus is the effective consensus rule set at a given height.
type DogeConsensus struct {
	Height                                int64
	PowTargetSpacing                      int64
	PowTargetTimespan                     int64
	Digishield                            bool
	PowAllowMinDifficultyBlocks           bool
	PowAllowDigishieldMinDifficultyBlocks bool
	EnforceStrictMinDifficulty            bool
	AllowLegacyBlocks                     bool
	AuxpowChainID                         int32
	StrictChainID                         bool
	BIP34Height                           int
	BIP65Height                           int
	BIP66Height                           int
	// CSVHeight is when BIP68/112/113 activate (version bits CSV; mainnet block 419328).
	CSVHeight int
	// CoinbaseMaturity is blocks before coinbase outputs may be spent (Core nCoinbaseMaturity).
	CoinbaseMaturity int
	// PowLimitHex is the proof-of-work ceiling for this chain (MSB-first hex).
	PowLimitHex string
	// PowNoRetargeting keeps the previous block nBits (Core fPowNoRetargeting).
	PowNoRetargeting bool
}

// DifficultyAdjustmentBlocks returns nPowTargetTimespan / nPowTargetSpacing (Core retarget interval).
func (dc DogeConsensus) DifficultyAdjustmentBlocks() int64 {
	if dc.PowTargetSpacing <= 0 {
		return 1
	}
	n := dc.PowTargetTimespan / dc.PowTargetSpacing
	if n < 1 {
		return 1
	}
	return n
}

// PowLimit returns the chain ceiling, falling back to the Dogecoin main/test limit.
func (dc DogeConsensus) PowLimit() string {
	if dc.PowLimitHex != "" {
		return dc.PowLimitHex
	}
	return PowLimitHex
}

// AuxpowActivationHeight is the first block height that must be merge-mined (auxpow), not legacy scrypt.
func AuxpowActivationHeight(net chain.Network) int64 {
	if spec, ok := chain.SpecFor(net); ok {
		return spec.AuxpowActivationHeight
	}
	return 0
}

// LookupConsensus returns Dogecoin Core-equivalent parameters for height.
func LookupConsensus(net chain.Network, height int64) DogeConsensus {
	spec, ok := chain.SpecFor(net)
	if !ok {
		return DogeConsensus{Height: height, PowTargetSpacing: 60, PowTargetTimespan: 60, AllowLegacyBlocks: true, AuxpowChainID: 0x0062, PowLimitHex: PowLimitHex}
	}
	era := spec.EraAt(height)
	return DogeConsensus{
		Height:                                height,
		PowTargetSpacing:                      era.PowTargetSpacing,
		PowTargetTimespan:                     era.PowTargetTimespan,
		Digishield:                            era.Digishield,
		PowAllowMinDifficultyBlocks:           era.PowAllowMinDifficultyBlocks,
		PowAllowDigishieldMinDifficultyBlocks: era.PowAllowDigishieldMinDifficultyBlocks,
		EnforceStrictMinDifficulty:            era.EnforceStrictMinDifficulty,
		AllowLegacyBlocks:                     era.AllowLegacyBlocks,
		AuxpowChainID:                         era.AuxpowChainID,
		StrictChainID:                         era.StrictChainID,
		BIP34Height:                           era.BIP34Height,
		BIP65Height:                           era.BIP65Height,
		BIP66Height:                           era.BIP66Height,
		CSVHeight:                             era.CSVHeight,
		CoinbaseMaturity:                      era.CoinbaseMaturity,
		PowLimitHex:                           spec.Params.PowLimitHex,
		PowNoRetargeting:                      spec.PowNoRetargeting,
	}
}

// PowLimitHexForNet returns the proof-of-work ceiling for net.
func PowLimitHexForNet(net chain.Network) string {
	return chain.PowLimitHexFor(net)
}

// PowLimitHexForParams returns the proof-of-work ceiling for bundled params.
func PowLimitHexForParams(p chain.Params) string {
	if p.PowLimitHex != "" {
		return p.PowLimitHex
	}
	return PowLimitHexForNet(p.Net)
}
