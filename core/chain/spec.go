// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain

import (
	"fmt"
	"strings"
	"sync"
)

// Kind classifies a registered chain for operator defaults and the setup wizard.
type Kind string

const (
	KindMainnet Kind = "mainnet"
	KindTestnet Kind = "testnet"
	KindRegtest Kind = "regtest"
)

// ConsensusEra is one height-triggered rule set (Core Consensus::Params tree node).
type ConsensusEra struct {
	FromHeight                            int64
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
	CSVHeight                             int
	CoinbaseMaturity                      int
}

// VersionBitsDeployment is one BIP9 deployment compiled into a chain spec.
type VersionBitsDeployment struct {
	Name      string
	Bit       int
	StartTime int64
	Timeout   int64
	GBTForce  bool
}

// Spec is the full identity of one chain: wire params, datadir, ports, and consensus eras.
// Built-in Dogecoin networks and any extra chain compiled into this binary live here.
type Spec struct {
	Net     Network
	ID      string
	Aliases []string
	Kind    Kind
	Title   string
	Summary string

	DataDir  string
	RPCChain string
	RPCPort  int

	Params Params

	Eras                       []ConsensusEra
	GenesisCoinbaseMaturity    int // 0 = use the era at height 0
	AuxpowActivationHeight     int64
	DigishieldActivationHeight int64

	SimplifiedRewards           bool
	SimplifiedRewardsFromHeight int64
	HalvingInterval             int64
	TailRewardFromHeight1       bool

	Checkpoints         []HeaderCheckpoint
	MinimumChainWorkHex string
	AssumeValidHex      string
	AssumeValidHeight   int64

	BIP9Period      int
	BIP9Threshold   int
	BIP9Deployments []VersionBitsDeployment

	RequireStandard  bool
	LocalOnly        bool
	MineOnDemand     bool
	PowNoRetargeting bool
}

// EraAt returns the consensus era in force at height.
func (s Spec) EraAt(height int64) ConsensusEra {
	if len(s.Eras) == 0 {
		return ConsensusEra{FromHeight: 0, PowTargetSpacing: 60, PowTargetTimespan: 60, AllowLegacyBlocks: true, AuxpowChainID: 0x0062}
	}
	chosen := s.Eras[0]
	for _, era := range s.Eras {
		if height >= era.FromHeight {
			chosen = era
			continue
		}
		break
	}
	if height == 0 && s.GenesisCoinbaseMaturity > 0 {
		chosen.CoinbaseMaturity = s.GenesisCoinbaseMaturity
	}
	return chosen
}

// NetworkInfo is the operator-facing summary of one registered chain.
type NetworkInfo struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Summary         string `json:"summary"`
	Kind            string `json:"kind"`
	DataDir         string `json:"datadir"`
	RPCChain        string `json:"rpc_chain"`
	RPCPort         int    `json:"rpc_port"`
	P2PPort         int    `json:"p2p_port"`
	LocalOnly       bool   `json:"local_only"`
	MineOnDemand    bool   `json:"mine_on_demand"`
	RequireStandard bool   `json:"require_standard"`
	Builtin         bool   `json:"builtin"`
}

var (
	regMu      sync.RWMutex
	specsByNet = map[Network]Spec{}
	specsByID  = map[string]Network{}
	nextCustom = Network(100)
	builtinIDs = map[string]struct{}{
		"mainnet": {},
		"testnet": {},
		"regtest": {},
	}
)

func init() {
	mustRegisterBuiltin(mainnetSpec())
	mustRegisterBuiltin(rebootTestnetSpec())
	mustRegisterBuiltin(regtestSpec())
}

func mustRegisterBuiltin(spec Spec) {
	if err := registerLocked(spec, true); err != nil {
		panic(err)
	}
}

// Register adds a chain compiled into this binary. Call it from init() in the
// file that defines the new network. Registration fails when the id, magic,
// datadir, default ports, genesis hash, or P2PKH prefix collides with a chain
// that is already registered, including Dogecoin mainnet, reboot testnet, and
// regtest.
func Register(spec Spec) error {
	regMu.Lock()
	defer regMu.Unlock()
	if spec.Net == 0 {
		spec.Net = nextCustom
	}
	if spec.Net < 100 {
		return fmt.Errorf("custom chain %q must leave Network unset or use an id >= 100", spec.ID)
	}
	if err := registerLocked(spec, false); err != nil {
		return err
	}
	if spec.Net >= nextCustom {
		nextCustom = spec.Net + 1
	}
	return nil
}

func registerLocked(spec Spec, builtin bool) error {
	spec.ID = strings.ToLower(strings.TrimSpace(spec.ID))
	spec.DataDir = strings.ToLower(strings.TrimSpace(spec.DataDir))
	spec.RPCChain = strings.ToLower(strings.TrimSpace(spec.RPCChain))
	if spec.ID == "" {
		return fmt.Errorf("chain id is required")
	}
	if spec.DataDir == "" {
		return fmt.Errorf("chain %q: datadir is required", spec.ID)
	}
	if spec.RPCChain == "" {
		return fmt.Errorf("chain %q: rpc chain name is required", spec.ID)
	}
	if spec.RPCPort <= 0 || spec.RPCPort > 65535 {
		return fmt.Errorf("chain %q: rpc port is required", spec.ID)
	}
	if spec.Params.Port <= 0 || spec.Params.Port > 65535 {
		return fmt.Errorf("chain %q: p2p port is required", spec.ID)
	}
	if spec.Params.GenesisBlockHashHex == "" || spec.Params.GenesisMerkleRootHex == "" {
		return fmt.Errorf("chain %q: genesis hash and merkle root are required", spec.ID)
	}
	if spec.Params.PowLimitHex == "" {
		return fmt.Errorf("chain %q: pow limit is required", spec.ID)
	}
	if len(spec.Eras) == 0 {
		return fmt.Errorf("chain %q: at least one consensus era is required", spec.ID)
	}
	if spec.HalvingInterval <= 0 {
		return fmt.Errorf("chain %q: halving interval is required", spec.ID)
	}
	if !builtin {
		if _, reserved := builtinIDs[spec.ID]; reserved {
			return fmt.Errorf("chain id %q is reserved", spec.ID)
		}
	}
	if _, exists := specsByNet[spec.Net]; exists {
		return fmt.Errorf("network id %d is already registered", spec.Net)
	}
	names := append([]string{spec.ID, spec.RPCChain}, spec.Aliases...)
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		if _, taken := specsByID[name]; taken {
			return fmt.Errorf("chain name %q is already registered", name)
		}
	}
	for _, other := range specsByNet {
		if other.Params.Magic == spec.Params.Magic {
			return fmt.Errorf("chain %q: P2P magic collides with %q", spec.ID, other.ID)
		}
		if other.DataDir == spec.DataDir {
			return fmt.Errorf("chain %q: datadir %q collides with %q", spec.ID, spec.DataDir, other.ID)
		}
		if other.Params.Port == spec.Params.Port {
			return fmt.Errorf("chain %q: P2P port %d collides with %q", spec.ID, spec.Params.Port, other.ID)
		}
		if other.RPCPort == spec.RPCPort {
			return fmt.Errorf("chain %q: RPC port %d collides with %q", spec.ID, spec.RPCPort, other.ID)
		}
		if strings.EqualFold(other.Params.GenesisBlockHashHex, spec.Params.GenesisBlockHashHex) {
			return fmt.Errorf("chain %q: genesis hash collides with %q", spec.ID, other.ID)
		}
		if other.Params.PubkeyHashAddrID == spec.Params.PubkeyHashAddrID {
			return fmt.Errorf("chain %q: P2PKH prefix 0x%02x collides with %q", spec.ID, spec.Params.PubkeyHashAddrID, other.ID)
		}
	}
	spec.Params.Net = spec.Net
	spec.Params.DNSSeeds = append([]string(nil), spec.Params.DNSSeeds...)
	spec.Params.FixedPeers = append([]string(nil), spec.Params.FixedPeers...)
	spec.Aliases = append([]string(nil), spec.Aliases...)
	spec.Eras = append([]ConsensusEra(nil), spec.Eras...)
	spec.Checkpoints = append([]HeaderCheckpoint(nil), spec.Checkpoints...)
	spec.BIP9Deployments = append([]VersionBitsDeployment(nil), spec.BIP9Deployments...)
	specsByNet[spec.Net] = spec
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		specsByID[name] = spec.Net
	}
	return nil
}

// SpecFor returns the registered spec for net.
func SpecFor(net Network) (Spec, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	spec, ok := specsByNet[net]
	return cloneSpec(spec), ok
}

// SpecByName looks up a config, CLI, or RPC chain name.
func SpecByName(name string) (Spec, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	net, ok := specsByID[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Spec{}, false
	}
	return cloneSpec(specsByNet[net]), true
}

// ListSpecs returns every registered chain, built-in first.
func ListSpecs() []Spec {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]Spec, 0, len(specsByNet))
	for _, id := range []string{"mainnet", "testnet", "regtest"} {
		if net, ok := specsByID[id]; ok {
			out = append(out, cloneSpec(specsByNet[net]))
		}
	}
	for net, spec := range specsByNet {
		if _, builtin := builtinIDs[spec.ID]; builtin {
			continue
		}
		_ = net
		out = append(out, cloneSpec(spec))
	}
	return out
}

// ListNetworkInfo returns wizard and Settings summaries for every registered chain.
func ListNetworkInfo() []NetworkInfo {
	specs := ListSpecs()
	out := make([]NetworkInfo, 0, len(specs))
	for _, spec := range specs {
		_, builtin := builtinIDs[spec.ID]
		title := spec.Title
		if title == "" {
			title = spec.ID
		}
		out = append(out, NetworkInfo{
			ID:              spec.ID,
			Title:           title,
			Summary:         spec.Summary,
			Kind:            string(spec.Kind),
			DataDir:         spec.DataDir,
			RPCChain:        spec.RPCChain,
			RPCPort:         spec.RPCPort,
			P2PPort:         spec.Params.Port,
			LocalOnly:       spec.LocalOnly,
			MineOnDemand:    spec.MineOnDemand,
			RequireStandard: spec.RequireStandard,
			Builtin:         builtin,
		})
	}
	return out
}

// RPCChainName is the JSON-RPC chain id for net ("main", "testnet", "regtest", or a custom id).
func RPCChainName(net Network) string {
	if spec, ok := SpecFor(net); ok {
		return spec.RPCChain
	}
	return "testnet"
}

// NetworkID is the config / CLI name for net.
func NetworkID(net Network) string {
	if spec, ok := SpecFor(net); ok {
		return spec.ID
	}
	return ""
}

// LocalOnly reports whether this chain should stay on loopback (regtest and similar).
func LocalOnly(net Network) bool {
	spec, ok := SpecFor(net)
	return ok && spec.LocalOnly
}

// PowLimitHexFor returns the compact-target ceiling for net.
func PowLimitHexFor(net Network) string {
	if spec, ok := SpecFor(net); ok && spec.Params.PowLimitHex != "" {
		return spec.Params.PowLimitHex
	}
	return DogePowLimitHex
}

// DogePowLimitHex is the Dogecoin mainnet / reboot testnet proof-of-work limit.
const DogePowLimitHex = "00000fffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"

func cloneSpec(spec Spec) Spec {
	spec.Params.DNSSeeds = append([]string(nil), spec.Params.DNSSeeds...)
	spec.Params.FixedPeers = append([]string(nil), spec.Params.FixedPeers...)
	spec.Aliases = append([]string(nil), spec.Aliases...)
	spec.Eras = append([]ConsensusEra(nil), spec.Eras...)
	spec.Checkpoints = append([]HeaderCheckpoint(nil), spec.Checkpoints...)
	spec.BIP9Deployments = append([]VersionBitsDeployment(nil), spec.BIP9Deployments...)
	return spec
}
