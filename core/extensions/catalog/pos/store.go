// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const storeFile = "pos.json"

// Category is one product group on the till.
type Category struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ImageFile string `json:"image_file,omitempty"`
}

// Product is one thing the shop sells. Stock below zero means unlimited.
type Product struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CategoryID string `json:"category_id,omitempty"`
	PriceKoinu int64  `json:"price_koinu"`
	SKU        string `json:"sku,omitempty"`
	Stock      int    `json:"stock"`
	Active     bool   `json:"active"`
	ImageFile  string `json:"image_file,omitempty"`
}

// TicketLine is one row on the open ticket, before it becomes an order.
type TicketLine struct {
	ProductID string `json:"product_id"`
	Qty       int    `json:"qty"`
}

// OrderLine is a priced copy of a product at the moment of the sale.
type OrderLine struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Qty       int    `json:"qty"`
	UnitKoinu int64  `json:"unit_koinu"`
	LineKoinu int64  `json:"line_koinu"`
}

// Order is one sale and the address that was issued for it.
type Order struct {
	ID            string      `json:"id"`
	Created       time.Time   `json:"created"`
	Status        string      `json:"status"`
	Lines         []OrderLine `json:"lines"`
	TotalKoinu    int64       `json:"total_koinu"`
	ReceivedKoinu int64       `json:"received_koinu"`
	Confirmations int         `json:"confirmations"`
	Address       string      `json:"address,omitempty"`
	TxIDs         []string    `json:"txids,omitempty"`
	Note          string      `json:"note,omitempty"`
	PaidAt        time.Time   `json:"paid_at,omitempty"`
	StockApplied  bool        `json:"stock_applied,omitempty"`
}

const (
	statusOpen      = "open"
	statusPartial   = "partial"
	statusSeen      = "seen"
	statusPaid      = "paid"
	statusCancelled = "cancelled"
)

type fileDB struct {
	Version          int          `json:"version"`
	ShopName         string       `json:"shop_name"`
	MinConfirmations int          `json:"min_confirmations"`
	ScreenOn         bool         `json:"screen_on"`
	ScreenPort       int          `json:"screen_port"`
	PayButton        bool         `json:"pay_button"`
	ScreenTheme      string       `json:"screen_theme,omitempty"`
	ScreenHue        int          `json:"screen_hue"`
	ShowResults      bool         `json:"show_results"`
	NextCategory     int          `json:"next_category"`
	NextProduct      int          `json:"next_product"`
	NextOrder        int          `json:"next_order"`
	Categories       []Category   `json:"categories"`
	Products         []Product    `json:"products"`
	Ticket           []TicketLine `json:"ticket"`
	Orders           []Order      `json:"orders"`
}

func newDB() *fileDB {
	return &fileDB{
		Version:          5,
		ShopName:         "Point of sale",
		MinConfirmations: 4,
		ScreenPort:       defaultScreenPort,
		PayButton:        true,
		ScreenTheme:      "light",
		ScreenHue:        45,
	}
}

func loadDB(dir string) (*fileDB, error) {
	raw, err := os.ReadFile(filepath.Join(dir, storeFile))
	if err != nil {
		if os.IsNotExist(err) {
			return newDB(), nil
		}
		return nil, err
	}
	db := newDB()
	if err := json.Unmarshal(raw, db); err != nil {
		return nil, fmt.Errorf("pos data: %w", err)
	}
	if db.Version < 1 {
		db.Version = 1
	}
	if strings.TrimSpace(db.ShopName) == "" {
		db.ShopName = "Point of sale"
	}
	if db.MinConfirmations < 0 {
		db.MinConfirmations = 0
	}
	// Version 1 shops predate the customer screen. The wallet button starts on.
	if db.Version < 2 {
		db.PayButton = true
		if db.ScreenPort == 0 {
			db.ScreenPort = defaultScreenPort
		}
		db.Version = 2
	}
	if db.ScreenPort < 1 || db.ScreenPort > 65535 {
		db.ScreenPort = defaultScreenPort
	}
	if db.Version < 3 {
		db.ScreenTheme = "light"
		db.ScreenHue = 45
		db.Version = 3
	}
	if db.Version < 4 {
		db.ShowResults = false
		db.Version = 4
	}
	// Version 5: the back office marks Paid after 4 confirmations, matching the orders pie.
	// Shops still on the old default of 1 move to 4. Any other saved count is kept.
	if db.Version < 5 {
		if db.MinConfirmations == 1 {
			db.MinConfirmations = 4
		}
		db.Version = 5
	}
	db.ScreenTheme = normalizeScreenTheme(db.ScreenTheme)
	db.ScreenHue = normalizeHue(db.ScreenHue)
	return db, nil
}

func saveDB(dir string, db *fileDB) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	path := filepath.Join(dir, storeFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
