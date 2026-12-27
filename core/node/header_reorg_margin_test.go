// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package node

import (
	"math/big"
	"testing"
)

func TestShouldDeferMarginalReorg(t *testing.T) {
	cur := big.NewInt(1000)
	inc := big.NewInt(1030) // Core switches on any greater work
	if shouldDeferMarginalReorg(inc, cur, false) {
		t.Fatal("greater chain work must not be deferred")
	}
	inc2 := big.NewInt(1100)
	if shouldDeferMarginalReorg(inc2, cur, false) {
		t.Fatal("should accept clear advantage")
	}
	if shouldDeferMarginalReorg(inc, cur, true) {
		t.Fatal("precious should not defer")
	}
}
