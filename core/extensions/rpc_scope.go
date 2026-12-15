// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"fmt"
	"strings"
)

// AllowedScopedRPC reports whether a managed extension may call method through the host bridge.
// User-configured rpc_url credentials are a separate path and are not granted by this list.
func AllowedScopedRPC(m Manifest, method string) bool {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "getblockcount", "getblockhash", "getblock", "getrawtransaction", "getblockchaininfo", "getbestblockhash":
		return m.HasPermission("rpc:read")
	case "sendrawtransaction":
		return m.HasPermission("rpc:broadcast")
	default:
		return false
	}
}

func callScopedRPC(host Host, method string, params []interface{}) (interface{}, error) {
	if host == nil {
		return nil, fmt.Errorf("host unavailable")
	}
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "getblockcount", "getbestblockhash":
		height, err := host.TipHeight()
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(method, "getbestblockhash") {
			return host.BlockHashAtHeight(height)
		}
		return height, nil
	case "getblockhash":
		height, err := scopedHeight(params, 0)
		if err != nil {
			return nil, err
		}
		return host.BlockHashAtHeight(height)
	case "getblock":
		height, err := scopedHeight(params, 0)
		if err != nil {
			return nil, fmt.Errorf("host bridge getblock takes a height; use DOGEGO_RPC_URL for a hash lookup")
		}
		raw, err := host.GetRawBlockByHeight(height)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"height": height, "hex": fmt.Sprintf("%x", raw)}, nil
	case "getrawtransaction":
		if len(params) < 1 {
			return nil, fmt.Errorf("getrawtransaction: want txid")
		}
		txid, _ := params[0].(string)
		hexStr, height, ok := host.LookupTxHex(txid)
		return map[string]interface{}{"hex": hexStr, "height": height, "ok": ok}, nil
	case "getblockchaininfo":
		height, err := host.TipHeight()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"chain": host.Network(), "blocks": height}, nil
	case "sendrawtransaction":
		return nil, fmt.Errorf("sendrawtransaction uses the extension rpc_url from config.json")
	default:
		return nil, fmt.Errorf("rpc method %q is not on the host bridge", method)
	}
}

func scopedHeight(params []interface{}, i int) (int64, error) {
	if len(params) <= i {
		return 0, fmt.Errorf("missing height")
	}
	switch v := params[i].(type) {
	case float64:
		return int64(v), nil
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	default:
		return 0, fmt.Errorf("height must be a number")
	}
}
