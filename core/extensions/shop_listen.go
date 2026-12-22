// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import "sync"

// ShopListener opens or closes the customer-screen port in the DogeGo process.
// The UI server registers it. The extension never accepts the browser itself.
type ShopListener func(id string, port int, on bool) (string, error)

var (
	shopListenMu sync.RWMutex
	shopListener ShopListener
)

// SetShopListener registers the process that can accept the customer screen.
func SetShopListener(fn ShopListener) {
	shopListenMu.Lock()
	shopListener = fn
	shopListenMu.Unlock()
}

func currentShopListener() ShopListener {
	shopListenMu.RLock()
	defer shopListenMu.RUnlock()
	return shopListener
}
