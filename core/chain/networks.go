// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain

const (
	regtestPowLimitHex = "7fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	dogeHalving        = int64(100_000)
	regtestHalving     = int64(150)
)

func dogeDeploymentsMainnet() []VersionBitsDeployment {
	return []VersionBitsDeployment{
		{Name: "csv", Bit: 0, StartTime: 1462060800, Timeout: 1493596800, GBTForce: true},
		{Name: "segwit", Bit: 1, StartTime: 1479168000, Timeout: 0, GBTForce: true},
	}
}

func dogeDeploymentsTestnet() []VersionBitsDeployment {
	return []VersionBitsDeployment{
		{Name: "csv", Bit: 0, StartTime: 1456790400, Timeout: 1493596800, GBTForce: true},
		{Name: "segwit", Bit: 1, StartTime: 1462060800, Timeout: 0, GBTForce: true},
	}
}

func dogeDeploymentsRegtest() []VersionBitsDeployment {
	return []VersionBitsDeployment{
		{Name: "csv", Bit: 0, StartTime: 0, Timeout: 999999999999, GBTForce: true},
		{Name: "segwit", Bit: 1, StartTime: 0, Timeout: 999999999999, GBTForce: true},
	}
}

func mainnetSpec() Spec {
	mfp := append([]string(nil), MainnetFixedSeedAddrs...)
	return Spec{
		Net:      MainnetDogecoin,
		ID:       "mainnet",
		Aliases:  []string{"main"},
		Kind:     KindMainnet,
		Title:    "Mainnet",
		Summary:  "Real Dogecoin chain",
		DataDir:  "mainnet",
		RPCChain: "main",
		RPCPort:  22555,
		Params: Params{
			Net:                  MainnetDogecoin,
			Magic:                [4]byte{0xc0, 0xc0, 0xc0, 0xc0},
			Port:                 22556,
			DNSSeeds:             []string{"seed.dogego.org", "seed.thedogego.org", "seed.multidoge.org", "seed2.multidoge.org", "seed.dogecoin.org"},
			FixedPeers:           mfp,
			ProtocolVersion:      ProtocolVersion,
			NodeNetwork:          NodeNetwork,
			PubkeyHashAddrID:     30,
			ScriptHashAddrID:     22,
			PrivKeyWIFVersion:    158,
			GenesisMerkleRootHex: "5b2a3f53f605d62c53e62932dac6925e3d74afa5a4b459745c36d42d0ed26a69",
			GenesisBlockHashHex:  "1a91e3dace36e2be3bf030a65679fe821aa1d6ef92e7c9902eb318182c355691",
			GenesisVer:           1,
			GenesisTime:          1386325540,
			GenesisNonce:         99943,
			GenesisBits:          0x1e0ffff0,
			RelaxedPoW:           false,
			PowLimitHex:          DogePowLimitHex,
		},
		Eras: []ConsensusEra{
			{
				FromHeight: 0, PowTargetSpacing: 60, PowTargetTimespan: 4 * 60 * 60,
				AllowLegacyBlocks: true, AuxpowChainID: 0x0062, StrictChainID: true,
				BIP34Height: 1034383, BIP65Height: 3464751, BIP66Height: 1034383, CSVHeight: 419328,
				CoinbaseMaturity: 30,
			},
			{
				FromHeight: 145000, PowTargetSpacing: 60, PowTargetTimespan: 60,
				Digishield: true, AllowLegacyBlocks: true, AuxpowChainID: 0x0062, StrictChainID: true,
				BIP34Height: 1034383, BIP65Height: 3464751, BIP66Height: 1034383, CSVHeight: 419328,
				CoinbaseMaturity: 240,
			},
			{
				FromHeight: 371337, PowTargetSpacing: 60, PowTargetTimespan: 60,
				Digishield: true, AllowLegacyBlocks: false, AuxpowChainID: 0x0062, StrictChainID: true,
				BIP34Height: 1034383, BIP65Height: 3464751, BIP66Height: 1034383, CSVHeight: 419328,
				CoinbaseMaturity: 240,
			},
		},
		GenesisCoinbaseMaturity:     240,
		AuxpowActivationHeight:      371337,
		DigishieldActivationHeight:  145000,
		SimplifiedRewards:           true,
		SimplifiedRewardsFromHeight: 145000,
		HalvingInterval:             dogeHalving,
		Checkpoints:                 MainnetHeaderCheckpoints,
		MinimumChainWorkHex:         mainnetMinimumChainWorkHex,
		AssumeValidHex:              "7e14298a8eb27f7ab35b5c2855efe329a4e11f5b5b5f07b27fda656781b26537",
		AssumeValidHeight:           6_205_500,
		BIP9Period:                  10080,
		BIP9Threshold:               9576,
		BIP9Deployments:             dogeDeploymentsMainnet(),
		RequireStandard:             true,
	}
}

func rebootTestnetSpec() Spec {
	fp := append([]string(nil), TestnetFixedSeedAddrs...)
	return Spec{
		Net:      RebootTestnet,
		ID:       "testnet",
		Aliases:  []string{"reboottestnet", "test"},
		Kind:     KindTestnet,
		Title:    "Testnet",
		Summary:  "Reboot testnet. Practice coins with no value.",
		DataDir:  "testnet",
		RPCChain: "testnet",
		RPCPort:  44555,
		Params: Params{
			Net:                  RebootTestnet,
			Magic:                Magic,
			Port:                 Port,
			DNSSeeds:             []string{"tseed.dogego.org", "tseed.thedogego.org"},
			FixedPeers:           fp,
			GenesisVer:           GenesisVer,
			GenesisTime:          GenesisTime,
			GenesisNonce:         GenesisNonce,
			GenesisBits:          GenesisBits,
			GenesisMerkleRootHex: GenesisMerkleRootHex,
			GenesisBlockHashHex:  GenesisBlockHashHex,
			ProtocolVersion:      ProtocolVersion,
			NodeNetwork:          NodeNetwork,
			PubkeyHashAddrID:     0x41,
			ScriptHashAddrID:     0x42,
			PrivKeyWIFVersion:    193,
			RelaxedPoW:           false,
			PowLimitHex:          DogePowLimitHex,
		},
		Eras: []ConsensusEra{
			{
				FromHeight: 0, PowTargetSpacing: 60, PowTargetTimespan: 4 * 60 * 60,
				PowAllowMinDifficultyBlocks: true, AllowLegacyBlocks: true,
				AuxpowChainID: 0x0062, StrictChainID: false,
				BIP34Height: 708658, BIP65Height: 1854705, BIP66Height: 708658, CSVHeight: 708658,
				CoinbaseMaturity: 30,
			},
			{
				FromHeight: 1, PowTargetSpacing: 60, PowTargetTimespan: 60,
				Digishield: true, PowAllowDigishieldMinDifficultyBlocks: true, EnforceStrictMinDifficulty: true,
				AllowLegacyBlocks: true, AuxpowChainID: 0x0062, StrictChainID: false,
				BIP34Height: 708658, BIP65Height: 1854705, BIP66Height: 708658, CSVHeight: 708658,
				CoinbaseMaturity: 240,
			},
			{
				FromHeight: 158100, PowTargetSpacing: 60, PowTargetTimespan: 60,
				Digishield: true, PowAllowDigishieldMinDifficultyBlocks: true, EnforceStrictMinDifficulty: true,
				AllowLegacyBlocks: false, AuxpowChainID: 0x0062, StrictChainID: false,
				BIP34Height: 708658, BIP65Height: 1854705, BIP66Height: 708658, CSVHeight: 708658,
				CoinbaseMaturity: 240,
			},
		},
		AuxpowActivationHeight:     158100,
		DigishieldActivationHeight: 1,
		SimplifiedRewards:          true,
		HalvingInterval:            dogeHalving,
		TailRewardFromHeight1:      true,
		Checkpoints:                RebootTestnetHeaderCheckpoints,
		BIP9Period:                 10080,
		BIP9Threshold:              2880,
		BIP9Deployments:            dogeDeploymentsTestnet(),
		RequireStandard:            false,
	}
}

func regtestSpec() Spec {
	return Spec{
		Net:      Regtest,
		ID:       "regtest",
		Kind:     KindRegtest,
		Title:    "Regtest",
		Summary:  "Local development chain. Instant blocks. Coins have no value.",
		DataDir:  "regtest",
		RPCChain: "regtest",
		RPCPort:  18332,
		Params: Params{
			Net:                  Regtest,
			Magic:                [4]byte{0xfa, 0xbf, 0xb5, 0xda},
			Port:                 18444,
			GenesisVer:           1,
			GenesisTime:          1296688602,
			GenesisNonce:         2,
			GenesisBits:          0x207fffff,
			GenesisMerkleRootHex: "5b2a3f53f605d62c53e62932dac6925e3d74afa5a4b459745c36d42d0ed26a69",
			GenesisBlockHashHex:  "3d2160a3b5dc4a9d62e7e66a295f70313ac808440ef7400d6c0772171ce973a5",
			ProtocolVersion:      ProtocolVersion,
			NodeNetwork:          NodeNetwork,
			PubkeyHashAddrID:     111,
			ScriptHashAddrID:     196,
			PrivKeyWIFVersion:    239,
			RelaxedPoW:           false,
			PowLimitHex:          regtestPowLimitHex,
		},
		Eras: []ConsensusEra{
			{
				FromHeight: 0, PowTargetSpacing: 1, PowTargetTimespan: 4 * 60 * 60,
				PowAllowMinDifficultyBlocks: true, AllowLegacyBlocks: true,
				AuxpowChainID: 0x0062, StrictChainID: true,
				BIP34Height: 100000000, BIP65Height: 1351, BIP66Height: 1251, CSVHeight: 100000000,
				CoinbaseMaturity: 60,
			},
			{
				FromHeight: 10, PowTargetSpacing: 1, PowTargetTimespan: 1,
				Digishield: true, PowAllowMinDifficultyBlocks: true, AllowLegacyBlocks: true,
				AuxpowChainID: 0x0062, StrictChainID: true,
				BIP34Height: 100000000, BIP65Height: 1351, BIP66Height: 1251, CSVHeight: 100000000,
				CoinbaseMaturity: 60,
			},
			{
				FromHeight: 20, PowTargetSpacing: 1, PowTargetTimespan: 1,
				Digishield: true, PowAllowMinDifficultyBlocks: true, AllowLegacyBlocks: false,
				AuxpowChainID: 0x0062, StrictChainID: true,
				BIP34Height: 100000000, BIP65Height: 1351, BIP66Height: 1251, CSVHeight: 100000000,
				CoinbaseMaturity: 60,
			},
		},
		AuxpowActivationHeight:     20,
		DigishieldActivationHeight: 10,
		SimplifiedRewards:          true,
		HalvingInterval:            regtestHalving,
		Checkpoints: []HeaderCheckpoint{
			{0, "3d2160a3b5dc4a9d62e7e66a295f70313ac808440ef7400d6c0772171ce973a5"},
		},
		BIP9Period:       720,
		BIP9Threshold:    540,
		BIP9Deployments:  dogeDeploymentsRegtest(),
		RequireStandard:  false,
		LocalOnly:        true,
		MineOnDemand:     true,
		PowNoRetargeting: true,
	}
}
