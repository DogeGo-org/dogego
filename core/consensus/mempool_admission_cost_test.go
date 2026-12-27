// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package consensus

import (
	"encoding/binary"
	"testing"

	"dogego/chain"
	"dogego/mempool"
	"dogego/secp256k1"
	"dogego/secp256k1/ecdsa"
	"dogego/wire"
)

// countingPrevOuts is a test-only confirmed-coin view that counts lookups.
type countingPrevOuts struct {
	outs    map[[36]byte]PrevOut
	lookups int
}

func (v *countingPrevOuts) Lookup(prevHash [32]byte, idx uint32) (PrevOut, bool) {
	v.lookups++
	o, ok := v.outs[outpointKey(prevHash, idx)]
	return o, ok
}

type admissionCostFixture struct {
	pool  *mempool.Pool
	coins *countingPrevOuts
	adm   MempoolAdmission
	priv  *secp256k1.PrivateKey
	pubC  []byte
	pk    []byte
}

// newAdmissionCostFixture builds a test-only pool. The coins it spends exist
// only in this test.
func newAdmissionCostFixture(tb testing.TB) *admissionCostFixture {
	tb.Helper()
	sec := make([]byte, 32)
	sec[0] = 0x55
	priv, pub := secp256k1.PrivKeyFromBytes(sec)
	pubC := pub.SerializeCompressed()
	h160 := hash160(pubC)
	f := &admissionCostFixture{
		pool:  mempool.New(0),
		coins: &countingPrevOuts{outs: map[[36]byte]PrevOut{}},
		priv:  priv,
		pubC:  pubC,
		pk:    standardP2PKHScript(h160[:]),
	}
	f.adm = MempoolAdmission{
		View:    MultiPrevOutView{&MempoolPrevOutView{Pool: f.pool}, f.coins},
		Pool:    f.pool,
		RBFPool: f.pool,
		Net:     chain.MainnetDogecoin,
	}
	return f
}

func (f *admissionCostFixture) coin(n uint32) [32]byte {
	var h [32]byte
	binary.LittleEndian.PutUint32(h[:], n+1)
	h[31] = 0x77
	f.coins.outs[outpointKey(h, 0)] = PrevOut{Value: 10 * KoinuPerCoin, PkScript: f.pk}
	return h
}

func (f *admissionCostFixture) spend(tb testing.TB, prev [32]byte, outVal int64, seq uint32) (*wire.Tx, []byte) {
	tb.Helper()
	tx := &wire.Tx{
		Version: 1,
		Vin:     []wire.TxIn{{PrevHash: prev, Sequence: seq}},
		Vout:    []wire.TxOut{{Value: outVal, PkScript: f.pk}},
	}
	digest, err := wire.CalcSignatureHashLegacy(f.pk, wire.SigHashAll, tx, 0)
	if err != nil {
		tb.Fatal(err)
	}
	sig := ecdsa.Sign(f.priv, digest[:])
	tx.Vin[0].Script = buildP2PKHScriptSig(append(sig.Serialize(), byte(wire.SigHashAll)), f.pubC)
	raw, err := tx.Serialize()
	if err != nil {
		tb.Fatal(err)
	}
	return tx, raw
}

func (f *admissionCostFixture) fill(tb testing.TB, n int) {
	tb.Helper()
	for i := 0; i < n; i++ {
		_, raw := f.spend(tb, f.coin(uint32(i)), 9*KoinuPerCoin, 0xffffffff)
		if err := f.pool.Add(raw); err != nil {
			tb.Fatal(err)
		}
	}
}

func BenchmarkMempoolAdmission2000(b *testing.B) {
	f := newAdmissionCostFixture(b)
	f.fill(b, 2000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		tx, raw := f.spend(b, f.coin(uint32(10_000+i)), 9*KoinuPerCoin, 0xffffffff)
		f.coins.lookups = 0
		b.StartTimer()
		if err := AcceptMempoolTxWithOrphans(raw, tx, f.pool, nil, f.adm, ""); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(f.coins.lookups), "coinlookups/op")
}
