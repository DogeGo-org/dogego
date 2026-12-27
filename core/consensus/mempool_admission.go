// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"errors"
	"fmt"

	"dogego/chain"
	"dogego/wire"
)

// ErrSpendInMempool is returned when an input spends an outpoint already used by a pooled tx.
var ErrSpendInMempool = errors.New("consensus: outpoint already spent in mempool")

// ErrSpendOnChain is returned when an input spends an outpoint already spent in a stored block.
var ErrSpendOnChain = errors.New("consensus: outpoint already spent on chain")

// ErrTxAlreadyInBlock is returned when the txid is already in the confirmed chain.
// Core treats that as "already have" and does not keep it in the mempool.
var ErrTxAlreadyInBlock = errors.New("consensus: transaction already in block")

// ErrTxInMempool is returned when the same txid is already pooled (Core txn-already-in-mempool).
// Most connected peers offer each tx, so this is routine and not a peer fault.
var ErrTxInMempool = errors.New("consensus: transaction already in mempool")

// mempoolContainsPool is the optional txid lookup used for ErrTxInMempool.
type mempoolContainsPool interface {
	ContainsTxID(rpcTxid string) bool
}

// mayHavePooledParent is false only when the pool can tell that tx spends no pooled output.
func mayHavePooledParent(pool interface{}, tx *wire.Tx) bool {
	p, ok := pool.(interface{ HasPooledParent(*wire.Tx) bool })
	return !ok || p.HasPooledParent(tx)
}

// MempoolConflictPool reports in-mempool double spends (BIP133-style pool conflict).
type MempoolConflictPool interface {
	SpendsOutpoint(rpcTxid string, vout uint32) bool
}

// chainSpendChecker detects whether a prevout is already spent on the confirmed chain.
type chainSpendChecker interface {
	OutpointSpent(prevHash [32]byte, vout uint32) (bool, error)
}

// MempoolAdmission groups prevout resolution and spend-conflict checks for AcceptMempoolTx.
type MempoolAdmission struct {
	View             PrevOutView
	Chain            chainSpendChecker
	Journal          HeaderChain
	Index            TxIndexer
	Pool             MempoolConflictPool
	RBFPool          MempoolRBFPool // optional; enables BIP125 replacement before conflict rejection
	FullRBF          bool           // when true, allow replacement of non-BIP125-signaling conflicts (mempoolfullrbf)
	MinRelayFeePerKB uint64         // koinu per kB; 0 uses EffectiveMinRelayFeePerKB(0)
	SkipMinRelayFee  bool           // when true, skip per-tx min relay (caller validated package feerate)
	Net              chain.Network  // chain for maturity and script flags
	Standard         StandardPolicy // relay standardness; zero value uses DefaultStandardPolicy()
	// AcceptNonStandard skips IsStandardTx and AreInputsStandard (Core
	// fRequireStandard = false, the testnet default). The zero value enforces
	// standardness, so an admission built without a network stays strict.
	AcceptNonStandard bool
	MaxAbsurdFeeKoinu int64 // 0 uses DefaultMaxAbsurdTxFeeKoinu; negative disables absurd-fee check
	// Package limits (0 = Core defaults).
	MaxMempoolAncestors         int
	MaxMempoolDescendants       int
	MaxMempoolAncestorSizeKB    int
	MaxMempoolDescendantSizeKB  int
}

// NewMempoolAdmission builds full-node admission policy: mempool + chain prevouts and conflict checks.
func NewMempoolAdmission(pool MempoolPool, conflict MempoolConflictPool, index TxIndexer, raw RawBlockGetter, journal HeaderChain, net chain.Network) MempoolAdmission {
	return NewMempoolAdmissionWithUtxo(pool, conflict, nil, index, raw, journal, net)
}

// NewMempoolAdmissionWithUtxo is like NewMempoolAdmission but uses the UTXO cache for prevouts and spend checks when set.
func NewMempoolAdmissionWithUtxo(pool MempoolPool, conflict MempoolConflictPool, utxo UtxoOutpointSource, index TxIndexer, raw RawBlockGetter, journal HeaderChain, net chain.Network) MempoolAdmission {
	adm := MempoolAdmission{
		View:    AdmissionPrevOutViewWithUtxo(pool, utxo, index, raw),
		Chain:   NewUtxoChainSpendView(utxo, journal, raw, index),
		Journal: journal,
		Index:   index,
		Pool:    conflict,
		Net:     net,
		// Core chainparams: mainnet requires standard transactions, testnet
		// relays and mines non-standard ones.
		AcceptNonStandard: !net.RequireStandard(),
	}
	if rbf, ok := conflict.(MempoolRBFPool); ok {
		adm.RBFPool = rbf
	}
	return adm
}

// CheckSpendConflicts rejects inputs that double-spend in the mempool or on stored chain blocks.
// With RBFPool set, conflicts that tx is allowed to replace pass. The pool is not changed here.
func (a MempoolAdmission) CheckSpendConflicts(tx *wire.Tx) error {
	if tx == nil {
		return fmt.Errorf("consensus: nil transaction")
	}
	pooled := -1
	for i := range tx.Vin {
		in := &tx.Vin[i]
		if IsNullOutpoint(in) {
			continue
		}
		if pooled < 0 && a.Pool != nil && a.Pool.SpendsOutpoint(txidDisplayFromLE(in.PrevHash), in.PrevIdx) {
			pooled = i
		}
		if a.Chain != nil {
			spent, err := a.Chain.OutpointSpent(in.PrevHash, in.PrevIdx)
			if err != nil {
				return fmt.Errorf("input %d: %w", i, err)
			}
			if spent {
				return fmt.Errorf("%w (input %d)", ErrSpendOnChain, i)
			}
		}
	}
	if pooled < 0 {
		return nil
	}
	if a.RBFPool == nil {
		return fmt.Errorf("%w (input %d)", ErrSpendInMempool, pooled)
	}
	_, err := planMempoolRBF(tx, a.RBFPool, a.View, a.FullRBF)
	return err
}

func (a MempoolAdmission) standardPolicy() StandardPolicy {
	if a.Standard == (StandardPolicy{}) {
		return DefaultStandardPolicy()
	}
	pol := a.Standard
	if pol.HardDustLimitKoinu == 0 {
		pol.HardDustLimitKoinu = ConfiguredHardDustLimitKoinu()
	}
	return pol
}

// CheckStandard applies Core IsStandardTx and AreInputsStandard mempool policy.
// Both checks are skipped when AcceptNonStandard is set (Core fRequireStandard
// = false). Consensus checks, fees, sigop limits and script verification are
// separate and always run.
func (a MempoolAdmission) CheckStandard(tx *wire.Tx) error {
	if a.AcceptNonStandard {
		return nil
	}
	pol := a.standardPolicy()
	// Dust uses the static relay rate (Core ::dustRelayFee). a.MinRelayFeePerKB folds in
	// the rolling mempool minimum and peer feefilters; a busy mempool must not turn a
	// 0.1 DOGE payment output into dust.
	if err := IsStandardTx(tx, pol, DustRelayFeePerKB); err != nil {
		return err
	}
	if a.View == nil {
		return nil
	}
	return AreInputsStandard(tx, a.View)
}
