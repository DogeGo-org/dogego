// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"testing"

	"dogego/chain"
)

func TestRegtestConsensusMatchesCore1149(t *testing.T) {
	dc0 := LookupConsensus(chain.Regtest, 0)
	if dc0.CoinbaseMaturity != 60 || dc0.PowTargetSpacing != 1 || !dc0.PowNoRetargeting {
		t.Fatalf("height 0: %+v", dc0)
	}
	if dc0.BIP34Height != 100000000 || dc0.BIP65Height != 1351 || dc0.BIP66Height != 1251 {
		t.Fatalf("bip heights: %+v", dc0)
	}
	if dc0.PowLimit() != "7fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff" {
		t.Fatalf("pow limit %s", dc0.PowLimit())
	}
	if AuxpowActivationHeight(chain.Regtest) != 20 {
		t.Fatalf("auxpow height %d", AuxpowActivationHeight(chain.Regtest))
	}
	if DigishieldActivationHeight(chain.Regtest) != 10 {
		t.Fatalf("digishield height %d", DigishieldActivationHeight(chain.Regtest))
	}
	if LookupConsensus(chain.Regtest, 19).AllowLegacyBlocks != true {
		t.Fatal("legacy blocks allowed before height 20")
	}
	if LookupConsensus(chain.Regtest, 20).AllowLegacyBlocks {
		t.Fatal("auxpow required from height 20")
	}
	sp := LookupSubsidyParams(chain.Regtest, 1)
	if !sp.SimplifiedRewards || sp.HalvingInterval != 150 {
		t.Fatalf("subsidy %+v", sp)
	}
	if LookupConsensus(chain.MainnetDogecoin, 0).CoinbaseMaturity != 240 {
		t.Fatal("mainnet genesis maturity must stay 240")
	}
	if LookupConsensus(chain.MainnetDogecoin, 1).CoinbaseMaturity != 30 {
		t.Fatal("mainnet early maturity must stay 30")
	}
	if LookupConsensus(chain.RebootTestnet, 1).CoinbaseMaturity != 240 {
		t.Fatal("reboot testnet maturity from height 1 must stay 240")
	}
}
