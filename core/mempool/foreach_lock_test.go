// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package mempool

import (
	"testing"
	"time"

	"dogego/wire"
)

func TestForEachTxIDCallbackCanReadPool(t *testing.T) {
	p := New(10)
	raw := testMinimalCoinbaseBytes(t)
	if err := p.Add(raw); err != nil {
		t.Fatal(err)
	}
	tx, err := wire.DeserializeTx(raw)
	if err != nil {
		t.Fatal(err)
	}
	id := TxIDDisplayHex(tx.TxHash())

	inCallback := make(chan struct{})
	writerQueued := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.ForEachTxID(func(_ [32]byte, _ []byte) {
			close(inCallback)
			<-writerQueued
			if _, err := p.GetRawByTxID(id); err != nil {
				t.Errorf("callback lookup: %v", err)
			}
			_ = p.Count()
		})
	}()
	select {
	case <-inCallback:
	case <-time.After(2 * time.Second):
		t.Fatal("ForEachTxID callback did not start")
	}
	go func() {
		p.SetPaused(false)
		close(writerQueued)
	}()
	select {
	case <-writerQueued:
	case <-time.After(2 * time.Second):
		t.Fatal("writer blocked behind ForEachTxID")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ForEachTxID deadlocked when the callback read the pool")
	}
}

func TestOnRemoveCallbackCanReadPool(t *testing.T) {
	p := New(10)
	raw := testMinimalCoinbaseBytes(t)
	if err := p.Add(raw); err != nil {
		t.Fatal(err)
	}
	tx, err := wire.DeserializeTx(raw)
	if err != nil {
		t.Fatal(err)
	}
	id := TxIDDisplayHex(tx.TxHash())
	done := make(chan struct{})
	p.SetOnRemove(func(string) {
		_ = p.Count()
		close(done)
	})
	removed := make(chan bool, 1)
	go func() { removed <- p.RemoveByTxID(id) }()
	select {
	case ok := <-removed:
		if !ok {
			t.Fatal("remove failed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RemoveByTxID deadlocked in onRemove")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("onRemove deadlocked while reading the pool")
	}
}

func TestTryLiveStatsDoesNotBlockOnWriter(t *testing.T) {
	p := New(10)
	raw := testMinimalCoinbaseBytes(t)
	if err := p.Add(raw); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		_, _ = p.TryLiveStats()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("TryLiveStats blocked on a held write lock")
	}
}
