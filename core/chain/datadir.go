// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain

import "fmt"

// ChainDataDirName is the subdirectory under the base data directory for this network
// (similar in spirit to Dogecoin Core's mainnet vs testnet3 layout).
func ChainDataDirName(net Network) (string, error) {
	spec, ok := SpecFor(net)
	if !ok {
		return "", fmt.Errorf("unknown network %d", net)
	}
	return spec.DataDir, nil
}
