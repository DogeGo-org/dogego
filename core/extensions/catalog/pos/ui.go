// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"fmt"
	"strings"
)

func (s *Service) snapshotLocked() map[string]interface{} {
	db := s.db
	openN, paidN := 0, 0
	var paidKoinu int64
	for _, order := range db.Orders {
		switch order.Status {
		case statusPaid:
			paidN++
			paidKoinu += order.TotalKoinu
		case statusCancelled:
		default:
			openN++
		}
	}
	chips := []map[string]interface{}{
		{"id": "open", "label": "Open orders", "value": fmt.Sprintf("%d", openN), "tone": toneForOpen(openN), "icon": "receipt_long"},
		{"id": "paid", "label": "Paid", "value": fmt.Sprintf("%d", paidN), "tone": "ok", "icon": "account_balance_wallet"},
	}
	return map[string]interface{}{
		"extension": "dogego.pos",
		"status":    "ready",
		"shop":      db.ShopName,
		"ui": map[string]interface{}{
			"panel_title":          db.ShopName,
			"subtitle":             "Products, a till, and a customer screen. Each sale gets a new wallet address.",
			"layout":               "workspace",
			"hide_results_console": !db.ShowResults,
			"refresh_seconds":      2,
			"refresh_sections":     []string{"till", "orders"},
			"status_chips":         chips,
			"nav": []map[string]interface{}{
				{"id": "till", "label": "Till", "icon": "point_of_sale"},
				{"id": "products", "label": "Products", "icon": "inventory_2"},
				{"id": "categories", "label": "Categories", "icon": "category"},
				{"id": "orders", "label": "Orders", "icon": "receipt_long"},
				{"id": "settings", "label": "Settings", "icon": "tune"},
			},
			"sections": map[string]interface{}{
				"till":       s.tillSection(),
				"products":   s.productsSection(),
				"categories": s.categoriesSection(),
				"orders":     s.ordersSection(paidKoinu),
				"settings":   s.settingsSection(),
			},
		},
	}
}

func toneForOpen(n int) string {
	if n > 0 {
		return "warn"
	}
	return "neutral"
}

func (s *Service) tillSection() map[string]interface{} {
	lead := "Add products, then charge. Or start the customer screen under Settings so a terminal can take the sale. Each sale gets a new receive address. The key never leaves the wallet."
	widgets := []map[string]interface{}{}
	if s.payNote != "" {
		widgets = append(widgets, callout("warn", "payments", "Wallet", s.payNote))
	}
	if latest := s.latestPayable(); latest != nil {
		widgets = append(widgets, map[string]interface{}{
			"type":    "payment",
			"title":   "Current payment",
			"order":   latest.ID,
			"amount":  FormatDOGE(latest.TotalKoinu) + " DOGE",
			"status":  statusLabel(latest.Status),
			"address": latest.Address,
		})
	}
	widgets = append(widgets, map[string]interface{}{
		"type":        "table",
		"display":     "modern",
		"title":       "Ticket",
		"search":      false,
		"empty_label": "Nothing on the ticket yet.",
		"columns": []map[string]interface{}{
			{"key": "name", "label": "Product"},
			{"key": "qty", "label": "Qty"},
			{"key": "price", "label": "Each"},
			{"key": "line", "label": "Line"},
		},
		"rows": s.ticketRows(),
	})
	return map[string]interface{}{
		"title":   "Till",
		"lead":    lead,
		"widgets": widgets,
		"tools": []map[string]interface{}{
			{
				"id": "add", "label": "Add to ticket", "method": "addtoticket", "icon": "add_shopping_cart",
				"params_as": "object", "refresh_ui": true, "run_label": "Add",
				"fields": []map[string]interface{}{
					{"name": "product_id", "label": "Product", "type": "dropdown", "options": s.saleOptions()},
					{"name": "qty", "label": "Quantity", "type": "number", "integer": true, "default": "1"},
				},
			},
		},
		"quick_actions": []map[string]interface{}{
			{"id": "charge", "label": "Charge", "method": "charge", "icon": "payments", "refresh_ui": true},
			{"id": "clear", "label": "Clear ticket", "method": "clearticket", "icon": "backspace", "refresh_ui": true},
			{"id": "check", "label": "Check payment", "method": "checkpayments", "icon": "refresh", "refresh_ui": true},
		},
	}
}

func (s *Service) productsSection() map[string]interface{} {
	return map[string]interface{}{
		"title": "Products",
		"lead":  "Each card has one Edit button. The form shows the picture, then Save, Remove, or Cancel. A picture is optional.",
		"widgets": []map[string]interface{}{
			{
				"type": "table", "display": "cards", "title": "Catalog", "search": true, "page_size": 80,
				"empty_label": "No products yet.",
				"columns": []map[string]interface{}{
					{"key": "name", "label": "Name"},
					{"key": "category", "label": "Category"},
					{"key": "price", "label": "Price"},
					{"key": "stock", "label": "Stock"},
					{"key": "picture", "label": "Picture"},
					{"key": "state", "label": "State"},
				},
				"rows": s.productRows(),
				"row_form": map[string]interface{}{
					"label":         "Edit",
					"save_method":   "editproduct",
					"save_label":    "Save",
					"remove_method": "removeproduct",
					"remove_label":  "Remove",
					"cancel_label":  "Cancel",
					"confirm_title": "Remove this product?",
					"confirm":       "The product leaves the till and the customer screen.",
					"confirm_ok":    "Remove",
					"fields":        s.productFields(true),
				},
			},
		},
		"tools": []map[string]interface{}{
			{
				"id": "add", "label": "Add product", "method": "addproduct", "icon": "add",
				"params_as": "object", "refresh_ui": true, "run_label": "Add",
				"fields": s.productFields(false),
			},
			{
				"id": "edit", "label": "Edit product", "method": "editproduct", "icon": "edit",
				"params_as": "object", "refresh_ui": true, "run_label": "Save",
				"fields": append([]map[string]interface{}{
					{"name": "id", "label": "Product", "type": "dropdown", "options": s.productPickOptions()},
				}, s.productFields(true)...),
			},
			{
				"id": "remove", "label": "Remove product", "method": "removeproduct", "icon": "delete",
				"params_as": "object", "refresh_ui": true, "run_label": "Remove",
				"confirm_title": "Remove this product?",
				"confirm": "The product leaves the till and the customer screen.",
				"confirm_ok": "Remove",
				"fields": []map[string]interface{}{
					{"name": "id", "label": "Product", "type": "dropdown", "options": s.productPickOptions()},
				},
			},
		},
	}
}

func (s *Service) productFields(editing bool) []map[string]interface{} {
	imageHint := "Optional. PNG, JPEG, GIF, or WebP, up to 1.5 MiB."
	if editing {
		imageHint = "Optional. Choose a new file to replace the current picture."
	}
	fields := []map[string]interface{}{
		{"name": "name", "label": "Name", "type": "text"},
		{"name": "category_id", "label": "Category", "type": "dropdown", "options": s.categoryOptions(true)},
		{"name": "price", "label": "Price (DOGE)", "type": "number", "placeholder": "0.00"},
		{"name": "sku", "label": "SKU (optional)", "type": "text"},
		{"name": "unlimited", "label": "Unlimited stock", "type": "switch", "default": "true"},
		{"name": "stock", "label": "Stock count", "type": "number", "integer": true, "default": "0"},
		{"name": "hidden", "label": "Hide from the till and the customer screen", "type": "switch", "default": "false"},
		{"name": "image", "label": "Picture", "type": "file", "accept": "image/png,image/jpeg,image/gif,image/webp", "hint": imageHint},
	}
	if editing {
		fields = append(fields, map[string]interface{}{
			"name": "clear_image", "label": "Remove picture", "type": "switch", "default": "false",
		})
	}
	return fields
}

func (s *Service) categoriesSection() map[string]interface{} {
	return map[string]interface{}{
		"title": "Categories",
		"lead":  "Each card has one Edit button. The form shows the picture, then Save, Remove, or Cancel. Removing a category keeps its products.",
		"widgets": []map[string]interface{}{
			{
				"type": "table", "display": "cards", "title": "Categories", "search": true, "page_size": 80,
				"empty_label": "No categories yet.",
				"columns": []map[string]interface{}{
					{"key": "name", "label": "Name"},
					{"key": "products", "label": "Products"},
					{"key": "picture", "label": "Picture"},
				},
				"rows": s.categoryRows(),
				"row_form": map[string]interface{}{
					"label":         "Edit",
					"save_method":   "editcategory",
					"save_label":    "Save",
					"remove_method": "removecategory",
					"remove_label":  "Remove",
					"cancel_label":  "Cancel",
					"confirm_title": "Remove this category?",
					"confirm":       "Products stay, with no category.",
					"confirm_ok":    "Remove",
					"fields":        s.categoryFields(true),
				},
			},
		},
		"tools": []map[string]interface{}{
			{
				"id": "add", "label": "Add category", "method": "addcategory", "icon": "add",
				"params_as": "object", "refresh_ui": true, "run_label": "Add",
				"fields": s.categoryFields(false),
			},
			{
				"id": "edit", "label": "Edit category", "method": "editcategory", "icon": "edit",
				"params_as": "object", "refresh_ui": true, "run_label": "Save",
				"fields": append([]map[string]interface{}{
					{"name": "id", "label": "Category", "type": "dropdown", "options": s.categoryPickOptions()},
				}, s.categoryFields(true)...),
			},
			{
				"id": "remove", "label": "Remove category", "method": "removecategory", "icon": "delete",
				"params_as": "object", "refresh_ui": true, "run_label": "Remove",
				"confirm_title": "Remove this category?",
				"confirm": "Products stay, with no category.",
				"confirm_ok": "Remove",
				"fields": []map[string]interface{}{
					{"name": "id", "label": "Category", "type": "dropdown", "options": s.categoryPickOptions()},
				},
			},
		},
	}
}

func (s *Service) categoryFields(editing bool) []map[string]interface{} {
	hint := "Optional. PNG, JPEG, GIF, or WebP, up to 1.5 MiB."
	if editing {
		hint = "Optional. Choose a new file to replace the current picture."
	}
	fields := []map[string]interface{}{
		{"name": "name", "label": "Name", "type": "text"},
		{"name": "image", "label": "Picture", "type": "file", "accept": "image/png,image/jpeg,image/gif,image/webp", "hint": hint},
	}
	if editing {
		fields = append(fields, map[string]interface{}{
			"name": "clear_image", "label": "Remove picture", "type": "switch", "default": "false",
		})
	}
	return fields
}

func (s *Service) ordersSection(paidKoinu int64) map[string]interface{} {
	widgets := []map[string]interface{}{
		{"type": "stats", "items": []map[string]interface{}{
			{"label": "Paid total", "value": FormatDOGE(paidKoinu) + " DOGE", "icon": "account_balance_wallet"},
			{"label": "Orders", "value": fmt.Sprintf("%d", len(s.db.Orders)), "icon": "receipt_long"},
		}},
	}
	if s.payNote != "" {
		widgets = append(widgets, callout("warn", "payments", "Wallet", s.payNote))
	}
	widgets = append(widgets, map[string]interface{}{
		"type": "table", "display": "modern", "title": "Orders", "search": true, "page_size": 20,
		"empty_label": "No orders yet. Charge a ticket, or let a customer pay on the screen.",
		"columns": []map[string]interface{}{
			{"key": "id", "label": "Order"},
			{"key": "when", "label": "When"},
			{"key": "total", "label": "Total"},
			{"key": "status", "label": "Status"},
			{"key": "conf", "label": "Confirmations", "display": "confirm_pie"},
			{"key": "address", "label": "Address", "mono": true, "display": "short_copy"},
		},
		"rows": s.orderRows(),
		"row_form": map[string]interface{}{
			"label":         "Cancel",
			"remove_method": "cancelorder",
			"remove_label":  "Cancel order",
			"confirm_title": "Cancel this order?",
			"confirm":       "Cancelling does not move coins.",
			"confirm_ok":    "Cancel order",
		},
	})
	return map[string]interface{}{
		"title":   "Orders",
		"lead":    "Every charge is listed here, including sales from the customer screen. The address shows the beginning and the end, with a copy button. Status becomes Paid when the wallet has the full amount and enough confirmations. The pie fills as confirmations arrive and is complete at 4. Unpaid rows have one Cancel button, and Cancel asks before it runs.",
		"widgets": widgets,
		"quick_actions": []map[string]interface{}{
			{"id": "check", "label": "Check payments", "method": "checkpayments", "icon": "refresh", "refresh_ui": true},
		},
		"tools": []map[string]interface{}{
			{
				"id": "cancel", "label": "Cancel order", "method": "cancelorder", "icon": "cancel",
				"params_as": "object", "refresh_ui": true, "run_label": "Cancel order",
				"confirm_title": "Cancel this order?",
				"confirm": "Cancelling does not move coins.",
				"confirm_ok": "Cancel order",
				"fields": []map[string]interface{}{
					{"name": "id", "label": "Order", "type": "dropdown", "options": s.cancellableOptions()},
				},
			},
		},
	}
}

func (s *Service) settingsSection() map[string]interface{} {
	return map[string]interface{}{
		"title": "Settings",
		"lead":  "Payment addresses come from getnewaddress on this node. Each order gets the next BIP44 receive address. The extension cannot see the key.",
		"widgets": []map[string]interface{}{
			callout("neutral", "lock", "Keys stay in the wallet",
				"Charging does not export a private key and does not reuse a change address. The customer screen says paid as soon as the wallet sees the full amount, including in the mempool. This panel marks the order Paid after the confirmation count below. The pie fills at 4."),
			s.screenCallout(),
		},
		"tools": []map[string]interface{}{
			{
				"id": "cfg", "label": "Shop", "method": "setconfig", "icon": "tune",
				"params_as": "object", "refresh_ui": true, "autosave": true,
				"fields": []map[string]interface{}{
					{"name": "shop_name", "label": "Shop name", "type": "text", "default": s.db.ShopName},
					{"name": "min_confirmations", "label": "Confirmations before Paid", "type": "number", "integer": true, "default": fmt.Sprintf("%d", s.db.MinConfirmations)},
					{"name": "screen_on", "label": "Customer screen", "type": "switch", "default": s.db.ScreenOn, "hint": "Starts a shop page on this computer's network. A terminal browser can open it. The page is separate from the DogeGo dashboard."},
					{"name": "screen_port", "label": "Screen port", "type": "number", "integer": true, "default": fmt.Sprintf("%d", s.db.ScreenPort), "hint": "4200 matches the usual point-of-sale port. The change saves on its own."},
					{"name": "pay_button", "label": "Wallet pay button", "type": "switch", "default": s.db.PayButton, "hint": "On shows a QR code and a button that opens a Dogecoin wallet. Off shows the QR code only."},
					{"name": "screen_theme", "label": "Screen colours", "type": "dropdown", "default": s.db.ScreenTheme, "options": []map[string]string{{"value": "light", "label": "Light"}, {"value": "dark", "label": "Dark"}}},
					{"name": "screen_hue", "label": "Main colour", "type": "range", "min": 0, "max": 360, "preview": "hue", "default": fmt.Sprintf("%d", s.db.ScreenHue), "hint": "The circle shows the colour while you move the hue bar."},
					{"name": "show_results", "label": "Show results", "type": "switch", "default": s.db.ShowResults, "hint": "Off hides the Results panel and the JSON reply under each form."},
				},
			},
		},
	}
}

func (s *Service) screenCallout() map[string]interface{} {
	running, port, errText := s.screenStatus()
	hosted := s.hostedURLList()
	var c map[string]interface{}
	if s.db.ScreenOn && len(hosted) > 0 {
		body := "Open this on the terminal browser: " + strings.Join(hosted, "  ")
		body += s.payButtonSentence()
		body += " The same page is also available on this computer from the button below."
		c = callout("ok", "tv", "Customer screen is on", body)
	} else if s.db.ScreenOn && running {
		body := "Open this on the terminal browser: " + strings.Join(screenURLs(port), "  ")
		body += s.payButtonSentence()
		body += " Windows can block the extension from accepting a browser. Use the button below on this computer."
		c = callout("ok", "tv", "Customer screen is on", body)
	} else if s.db.ScreenOn && errText != "" {
		c = callout("warn", "tv", "Customer screen did not start", errText+". Pick another port and save again.")
	} else {
		c = callout("neutral", "tv", "Customer screen is off", "Turn it on, then open the address on the terminal. Customers tap a product, choose a quantity, and pay the QR code. You can also show a wallet button.")
	}
	if s.db.ScreenOn {
		c["link_path"] = "/api/ext/dogego.pos/shop/"
		c["link_label"] = "Open on this computer"
		c["link_icon"] = "tv"
	}
	return c
}

func (s *Service) payButtonSentence() string {
	if s.db.PayButton {
		return " The page shows a QR code and a Pay with a wallet button."
	}
	return " The page shows a QR code only. The wallet button is off."
}

func callout(tone, icon, title, body string) map[string]interface{} {
	return map[string]interface{}{
		"type": "callout", "tone": tone, "icon": icon, "title": title, "body": body,
	}
}

func (s *Service) latestPayable() *Order {
	for i := len(s.db.Orders) - 1; i >= 0; i-- {
		switch s.db.Orders[i].Status {
		case statusOpen, statusPartial, statusSeen:
			return &s.db.Orders[i]
		}
	}
	return nil
}

func (s *Service) ticketRows() []map[string]interface{} {
	var rows []map[string]interface{}
	var total int64
	for _, line := range s.db.Ticket {
		p := findProduct(s.db, line.ProductID)
		if p == nil {
			continue
		}
		lineKoinu := p.PriceKoinu * int64(line.Qty)
		total += lineKoinu
		rows = append(rows, map[string]interface{}{
			"name":  p.Name,
			"qty":   fmt.Sprintf("%d", line.Qty),
			"price": FormatDOGE(p.PriceKoinu),
			"line":  FormatDOGE(lineKoinu),
		})
	}
	if len(rows) > 0 {
		rows = append(rows, map[string]interface{}{
			"name": "Total", "qty": "", "price": "", "line": FormatDOGE(total) + " DOGE", "_total": true,
		})
	}
	return rows
}

func (s *Service) productRows() []map[string]interface{} {
	var rows []map[string]interface{}
	for _, p := range s.db.Products {
		state := "For sale"
		if !p.Active {
			state = "Hidden"
		}
		stock := "Unlimited"
		if p.Stock >= 0 {
			stock = fmt.Sprintf("%d", p.Stock)
		}
		picture := "No"
		if p.ImageFile != "" {
			picture = "Yes"
		}
		stockCount := 0
		if p.Stock > 0 {
			stockCount = p.Stock
		}
		row := map[string]interface{}{
			"name":     p.Name,
			"category": s.categoryName(p.CategoryID),
			"price":    FormatDOGE(p.PriceKoinu) + " DOGE",
			"stock":    stock,
			"picture":  picture,
			"state":    state,
			"badges": []map[string]interface{}{
				{"label": state, "tone": stateTone(p.Active)},
				{"label": stock, "tone": stockTone(p.Stock)},
			},
			"_id": p.ID,
			"_values": map[string]interface{}{
				"name":        p.Name,
				"category_id": p.CategoryID,
				"price":       FormatDOGE(p.PriceKoinu),
				"sku":         p.SKU,
				"unlimited":   p.Stock < 0,
				"stock":       stockCount,
				"hidden":      !p.Active,
				"has_image":   p.ImageFile != "",
			},
		}
		if p.ImageFile != "" {
			row["image"] = "/api/ext/dogego.pos/shop/media/product/" + p.ID
		}
		rows = append(rows, row)
	}
	return rows
}

func stateTone(active bool) string {
	if active {
		return "ok"
	}
	return "neutral"
}

func stockTone(stock int) string {
	if stock == 0 {
		return "warn"
	}
	return "neutral"
}

func (s *Service) categoryRows() []map[string]interface{} {
	var rows []map[string]interface{}
	for _, c := range s.db.Categories {
		n := 0
		for _, p := range s.db.Products {
			if p.CategoryID == c.ID {
				n++
			}
		}
		picture := "No"
		if c.ImageFile != "" {
			picture = "Yes"
		}
		row := map[string]interface{}{
			"name": c.Name, "products": fmt.Sprintf("%d", n), "picture": picture,
			"badges": []map[string]interface{}{
				{"label": fmt.Sprintf("%d products", n), "tone": "neutral"},
			},
			"_id": c.ID,
			"_values": map[string]interface{}{
				"name": c.Name, "has_image": c.ImageFile != "",
			},
		}
		if c.ImageFile != "" {
			row["image"] = "/api/ext/dogego.pos/shop/media/category/" + c.ID
		}
		rows = append(rows, row)
	}
	return rows
}

func (s *Service) orderRows() []map[string]interface{} {
	var rows []map[string]interface{}
	for i := len(s.db.Orders) - 1; i >= 0; i-- {
		o := s.db.Orders[i]
		row := map[string]interface{}{
			"id":          o.ID,
			"when":        o.Created.Local().Format("2006-01-02 15:04"),
			"total":       FormatDOGE(o.TotalKoinu),
			"status":        statusLabel(o.Status),
			"conf":          fmt.Sprintf("%d", o.Confirmations),
			"confirmations": o.Confirmations,
			"address":       o.Address,
			"status_tone": orderTone(o.Status),
		}
		if o.Status != statusPaid && o.Status != statusCancelled {
			row["_id"] = o.ID
		}
		rows = append(rows, row)
	}
	return rows
}

func orderTone(status string) string {
	switch status {
	case statusPaid:
		return "ok"
	case statusPartial, statusSeen, statusOpen:
		return "warn"
	default:
		return "neutral"
	}
}

func statusLabel(status string) string {
	switch status {
	case statusOpen:
		return "Waiting"
	case statusPartial:
		return "Partial"
	case statusSeen:
		return "Seen"
	case statusPaid:
		return "Paid"
	case statusCancelled:
		return "Cancelled"
	default:
		return status
	}
}

func (s *Service) categoryName(id string) string {
	if c := s.categoryByID(id); c != nil {
		return c.Name
	}
	if strings.TrimSpace(id) == "" {
		return ""
	}
	return ""
}

func (s *Service) categoryOptions(includeNone bool) []map[string]string {
	var out []map[string]string
	if includeNone {
		out = append(out, map[string]string{"value": "", "label": "No category"})
	}
	for _, c := range s.db.Categories {
		out = append(out, map[string]string{"value": c.ID, "label": c.Name})
	}
	return out
}

func (s *Service) productPickOptions() []map[string]string {
	var out []map[string]string
	for _, p := range s.db.Products {
		out = append(out, map[string]string{"value": p.ID, "label": p.Name})
	}
	return out
}

func (s *Service) categoryPickOptions() []map[string]string {
	var out []map[string]string
	for _, c := range s.db.Categories {
		out = append(out, map[string]string{"value": c.ID, "label": c.Name})
	}
	return out
}

func (s *Service) cancellableOptions() []map[string]string {
	var out []map[string]string
	for i := len(s.db.Orders) - 1; i >= 0; i-- {
		o := s.db.Orders[i]
		if o.Status == statusPaid || o.Status == statusCancelled {
			continue
		}
		out = append(out, map[string]string{
			"value": o.ID,
			"label": o.ID + " · " + FormatDOGE(o.TotalKoinu) + " DOGE",
		})
	}
	return out
}

func (s *Service) saleOptions() []map[string]string {
	var out []map[string]string
	for _, p := range s.db.Products {
		if !p.Active {
			continue
		}
		if p.Stock == 0 {
			continue
		}
		label := p.Name
		if cat := s.categoryName(p.CategoryID); cat != "" {
			label = cat + " / " + label
		}
		label += " · " + FormatDOGE(p.PriceKoinu) + " DOGE"
		out = append(out, map[string]string{"value": p.ID, "label": label})
	}
	return out
}
