// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package chain

import (
	"fmt"
	"strings"
)

// ParseNetwork maps CLI, config, and RPC strings to a Network id.
func ParseNetwork(s string) (Network, error) {
	spec, ok := SpecByName(s)
	if !ok {
		return 0, fmt.Errorf("unknown network %q (use %s)", s, strings.Join(knownNetworkNames(), "|"))
	}
	return spec.Net, nil
}

func knownNetworkNames() []string {
	specs := ListSpecs()
	out := make([]string, 0, len(specs))
	for _, spec := range specs {
		out = append(out, spec.ID)
	}
	return out
}
