// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package pools

import (
	"testing"

	"dogego/chain"
	"dogego/wire"
)

// Test-only fixtures: hand-built coinbase transactions exercising the
// attribution rules. They are never used as chain data.

func TestPrintableTextKeepsTagsDropsNoise(t *testing.T) {
	script := append([]byte{0x03, 0x12, 0x34, 0x56}, []byte("/ViaBTC/Mined by doge")...)
	script = append(script, 0x00, 0x01, 0xff, 0xfe)
	got := PrintableText(script)
	if got != "/ViaBTC/Mined by doge" {
		t.Fatalf("got %q", got)
	}
	emoji := append([]byte{0x04, 0xaa, 0xbb, 0xcc, 0xdd}, []byte("\xf0\x9f\x90\x9f f2pool")...)
	if n, _ := PoolForTag(PrintableText(emoji)); n != "F2Pool" {
		t.Fatalf("emoji tag → %q", n)
	}
	long := append([]byte{0x03, 0x12, 0x34, 0x56}, []byte(" 9GoodLuckyBoom")...)
	if n, tag := PoolForTag(PrintableText(long)); n != "LongPool" || tag != "9goodluckyboom" {
		t.Fatalf("longpool tag → %q %q", n, tag)
	}
}

func TestIdentifyCoinbaseByAddressAndTag(t *testing.T) {
	ver, h160, err := chain.Base58CheckDecode("DTZSTXecLmSXpRGSfht4tAMyqra1wsL7xb")
	if err != nil {
		t.Fatal(err)
	}
	if ver != 0x1e {
		t.Fatalf("version %x", ver)
	}
	cb := &wire.Tx{
		Vin:  []wire.TxIn{{Script: []byte{0x03, 0x01, 0x02, 0x03}}},
		Vout: []wire.TxOut{{Value: 10000 * 1e8, PkScript: chain.P2PKHScriptFromPubKeyHash(h160)}},
	}
	a := IdentifyCoinbase(cb, 0x1e, 0x16)
	if a.Name != "AntPool" || a.Method != "address" || a.Address != "DTZSTXecLmSXpRGSfht4tAMyqra1wsL7xb" {
		t.Fatalf("address attribution: %+v", a)
	}

	// P2SH payout (KuPool) decodes with the script-hash version.
	ver2, h2, err := chain.Base58CheckDecode("A8x177ySgB3BMr3LXYHWp7dLKNAjxo4hGJ")
	if err != nil {
		t.Fatal(err)
	}
	cb2 := &wire.Tx{
		Vin:  []wire.TxIn{{Script: []byte("\x03abc")}},
		Vout: []wire.TxOut{{Value: 1, PkScript: chain.P2SHScriptFromScriptHash(h2)}},
	}
	a2 := IdentifyCoinbase(cb2, 0x1e, ver2)
	if a2.Name != "KuPool" || a2.Method != "address" {
		t.Fatalf("p2sh attribution: %+v", a2)
	}

	// Unknown address, tag in scriptSig.
	cb3 := &wire.Tx{
		Vin:  []wire.TxIn{{Script: append([]byte{0x03, 0x9, 0x9, 0x9}, []byte("/litecoinpool.org/")...)}},
		Vout: []wire.TxOut{{Value: 1, PkScript: chain.P2PKHScriptFromPubKeyHash([20]byte{1, 2, 3})}},
	}
	a3 := IdentifyCoinbase(cb3, 0x1e, 0x16)
	if a3.Name != "LitecoinPool.org" || a3.Method != "tag" || a3.Address == "" {
		t.Fatalf("tag attribution: %+v", a3)
	}

	// Nothing known → unidentified, but payout address still reported.
	cb4 := &wire.Tx{
		Vin:  []wire.TxIn{{Script: []byte{0x03, 0x9, 0x9, 0x9}}},
		Vout: []wire.TxOut{{Value: 1, PkScript: chain.P2PKHScriptFromPubKeyHash([20]byte{7})}},
	}
	a4 := IdentifyCoinbase(cb4, 0x1e, 0x16)
	if a4.Identified() || a4.Label() != Unidentified || a4.Address == "" {
		t.Fatalf("unidentified: %+v", a4)
	}
}

func TestKnownPayoutAddressesSoloPoolAndLitecoinPool(t *testing.T) {
	cases := []struct {
		addr string
		name string
	}{
		{"DEpg8iNpocZvN8qAa6f5viHvTELsD6Xvdw", "SoloPool.eu"},
		{"DMr31kgb3rWbgT9h7d7iPaqFjVPxheWM38", "LitecoinPool.org"},
		{"DQyfNhuqN9mseL9YmgW8Sh7GNDjUn6oC1R", "MARA Pool"},
		{"D6ky4yKHHtovSQ56JwkiYbHcdbuf94Mko6", "LuxxPool"},
		{"DEFnXEd7mkqi6Pn81ytshqupbX2JF9xiqx", "Hash700"},
		{"DA8T57DUuUjrMTQUG6Ax9BuKNxeo6HXkbk", "LSoftware DMCC"},
		{"DAzPR5eUwghPZPo6Ut8LSdgXsYiPvcjksn", "LongPool"},
	}
	for _, c := range cases {
		ver, h160, err := chain.Base58CheckDecode(c.addr)
		if err != nil {
			t.Fatalf("%s: %v", c.addr, err)
		}
		if ver != 0x1e {
			t.Fatalf("%s version %x", c.addr, ver)
		}
		if got := PoolForAddress(c.addr); got != c.name {
			t.Fatalf("%s pool %q want %q", c.addr, got, c.name)
		}
		cb := &wire.Tx{
			Vin:  []wire.TxIn{{Script: []byte{0x03, 0x01, 0x02, 0x03}}},
			Vout: []wire.TxOut{{Value: 1, PkScript: chain.P2PKHScriptFromPubKeyHash(h160)}},
		}
		a := IdentifyCoinbase(cb, 0x1e, 0x16)
		if a.Name != c.name || a.Method != "address" || a.Address != c.addr {
			t.Fatalf("%s attribution: %+v", c.addr, a)
		}
	}
}
