// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Wallet is the node wallet, reached through the extension host.
// Callers may use only the allowlisted wallet RPC methods. This package asks
// for a new receive address (getnewaddress) and reads what that address has
// received (listreceivedbyaddress, plus listtransactions for mempool receives).
// It never asks for a private key.
type Wallet interface {
	CallWalletRPC(method string, params []json.RawMessage) (interface{}, error)
}

const addressAlphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func (s *Service) newReceiveAddress(orderID string) (string, error) {
	if s.wallet == nil {
		return "", fmt.Errorf("wallet is not available. Create a wallet in DogeGo, then charge again")
	}
	label, err := json.Marshal("POS " + orderID)
	if err != nil {
		return "", err
	}
	out, err := s.wallet.CallWalletRPC("getnewaddress", []json.RawMessage{label})
	if err != nil {
		return "", fmt.Errorf("could not create a payment address: %w", err)
	}
	addr, _ := out.(string)
	addr = strings.TrimSpace(addr)
	if !plausibleAddress(addr) {
		return "", fmt.Errorf("wallet returned an unusable payment address")
	}
	return addr, nil
}

func plausibleAddress(addr string) bool {
	if len(addr) < 26 || len(addr) > 40 {
		return false
	}
	for _, r := range addr {
		if !strings.ContainsRune(addressAlphabet, r) {
			return false
		}
	}
	return true
}

type received struct {
	koinu         int64
	confirmations int
	txids         []string
}

func (s *Service) receivedByAddress() (map[string]received, error) {
	if s.wallet == nil {
		return nil, fmt.Errorf("wallet is not available")
	}
	out, err := s.wallet.CallWalletRPC("listreceivedbyaddress", []json.RawMessage{
		json.RawMessage(`0`),
		json.RawMessage(`false`),
	})
	if err != nil {
		return nil, err
	}
	got := map[string]received{}
	if out == nil {
		s.mergeMempoolReceives(got)
		return got, nil
	}
	rows, ok := out.([]interface{})
	if !ok {
		return nil, fmt.Errorf("wallet payment list had an unexpected shape")
	}
	for _, row := range rows {
		m, _ := row.(map[string]interface{})
		if m == nil {
			continue
		}
		addr, _ := m["address"].(string)
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		got[addr] = received{
			koinu:         koinuFromAmount(m["amount"]),
			confirmations: asNonNegInt(m["confirmations"]),
			txids:         stringList(m["txids"]),
		}
	}
	// listreceivedbyaddress on this node counts confirmed coins. A payment that
	// the mempool page already shows is still missing there until the first block.
	// listtransactions includes those mempool receives with 0 confirmations.
	// Ask only for a short window. Unconfirmed receives are listed first, and a
	// full wallet history is too slow to open the shop panel.
	s.mergeMempoolReceives(got)
	return got, nil
}

func (s *Service) mergeMempoolReceives(got map[string]received) {
	if s.wallet == nil || got == nil {
		return
	}
	out, err := s.wallet.CallWalletRPC("listtransactions", []json.RawMessage{
		json.RawMessage(`"*"`),
		json.RawMessage(`40`),
	})
	if err != nil || out == nil {
		return
	}
	rows, ok := out.([]interface{})
	if !ok {
		return
	}
	type agg struct {
		koinu int64
		conf  int
		txids []string
		seen  bool
	}
	byAddr := map[string]*agg{}
	for _, row := range rows {
		m, _ := row.(map[string]interface{})
		if m == nil {
			continue
		}
		if cat, _ := m["category"].(string); cat != "receive" {
			continue
		}
		if abandoned, _ := m["abandoned"].(bool); abandoned {
			continue
		}
		addr, _ := m["address"].(string)
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		koinu := koinuFromAmount(m["amount"])
		if koinu <= 0 {
			continue
		}
		a := byAddr[addr]
		if a == nil {
			a = &agg{conf: asNonNegInt(m["confirmations"])}
			byAddr[addr] = a
		}
		a.koinu += koinu
		conf := asNonNegInt(m["confirmations"])
		if !a.seen || conf < a.conf {
			a.conf = conf
			a.seen = true
		}
		if txid, _ := m["txid"].(string); strings.TrimSpace(txid) != "" && len(a.txids) < 8 {
			a.txids = append(a.txids, strings.TrimSpace(txid))
		}
	}
	for addr, a := range byAddr {
		cur := got[addr]
		if a.koinu > cur.koinu {
			cur.koinu = a.koinu
			cur.confirmations = a.conf
			cur.txids = a.txids
		} else if a.koinu == cur.koinu && a.koinu > 0 && a.conf > cur.confirmations {
			cur.confirmations = a.conf
		}
		got[addr] = cur
	}
}

func koinuFromAmount(v interface{}) int64 {
	switch t := v.(type) {
	case float64:
		return int64(math.Round(t * float64(koinuPerDOGE)))
	case int:
		return int64(t) * koinuPerDOGE
	case int64:
		return t * koinuPerDOGE
	case string:
		k, err := ParseDOGE(t)
		if err != nil {
			return 0
		}
		return k
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return 0
		}
		return int64(math.Round(f * float64(koinuPerDOGE)))
	default:
		return 0
	}
}

func asNonNegInt(v interface{}) int {
	switch t := v.(type) {
	case float64:
		if t < 0 {
			return 0
		}
		return int(t)
	case int:
		if t < 0 {
			return 0
		}
		return t
	case int64:
		if t < 0 {
			return 0
		}
		return int(t)
	case json.Number:
		n, err := t.Int64()
		if err != nil || n < 0 {
			return 0
		}
		return int(n)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil || n < 0 {
			return 0
		}
		return n
	default:
		return 0
	}
}

func stringList(v interface{}) []string {
	raw, _ := v.([]interface{})
	var out []string
	for _, item := range raw {
		s, _ := item.(string)
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		out = append(out, s)
		if len(out) == 8 {
			break
		}
	}
	return out
}

// applyReceipt updates one order from what the wallet has received on its address.
// The caller saves the database afterwards.
func applyReceipt(db *fileDB, order *Order, got received) {
	if order.Status == statusPaid || order.Status == statusCancelled {
		if order.Status == statusPaid && got.confirmations > order.Confirmations {
			order.Confirmations = got.confirmations
		}
		return
	}
	order.ReceivedKoinu = got.koinu
	order.Confirmations = got.confirmations
	if len(got.txids) > 0 {
		order.TxIDs = got.txids
	}
	switch {
	case got.koinu <= 0:
		order.Status = statusOpen
	case got.koinu < order.TotalKoinu:
		order.Status = statusPartial
	case got.confirmations < db.MinConfirmations:
		order.Status = statusSeen
	default:
		order.Status = statusPaid
		if order.PaidAt.IsZero() {
			order.PaidAt = time.Now().UTC()
		}
		if !order.StockApplied {
			decrementStock(db, order)
			order.StockApplied = true
		}
	}
}

func decrementStock(db *fileDB, order *Order) {
	for _, line := range order.Lines {
		p := findProduct(db, line.ProductID)
		if p == nil || p.Stock < 0 {
			continue
		}
		p.Stock -= line.Qty
		if p.Stock < 0 {
			p.Stock = 0
		}
	}
}
