// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package node

import (
	"net"
	"testing"

	"dogego/chain"
)

func TestSendBlockGetDataMarksDeadPeerAndSkipsWriter(t *testing.T) {
	p, err := chain.ParamsFor(chain.MainnetDogecoin)
	if err != nil {
		t.Fatal(err)
	}
	client, server := net.Pipe()
	defer server.Close()
	mw := NewMsgWriter(client, p.Magic)
	mw.PeerAddr = "203.0.113.9:22556"
	_ = client.Close()
	claim := rawBatchClaim{lo: 10, hi: 10, hashes: [][32]byte{{1}}}
	if err := sendBlockGetData(mw, claim); err == nil {
		t.Fatal("closed socket write should fail")
	}
	if !blockPeerWriteDead(mw.PeerAddr) {
		t.Fatal("failed getdata peer was not marked dead")
	}
	if got := bodyRaceWriters(nil, mw, 10); len(got) != 0 {
		t.Fatalf("dead writer still selected: %d", len(got))
	}

	liveClient, liveServer := net.Pipe()
	defer liveClient.Close()
	defer liveServer.Close()
	live := NewMsgWriter(liveClient, p.Magic)
	live.PeerAddr = "203.0.113.10:22556"
	got := bodyRaceWriters(nil, live, 10)
	if len(got) != 1 || got[0] != live {
		t.Fatalf("live writer skipped: %#v", got)
	}
	clearDeadBlockPeer(mw.PeerAddr)
	clearDeadBlockPeer(live.PeerAddr)
}
