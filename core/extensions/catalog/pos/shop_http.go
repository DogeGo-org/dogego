// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"encoding/base64"
	"strings"
)

// HandleHTTP serves the customer shop. DogeGo proxies it on the screen port
// and at /api/ext/dogego.pos/shop/. The extension does not accept the browser.
func (s *Service) HandleHTTP(req map[string]interface{}) map[string]interface{} {
	method := strings.ToUpper(strings.TrimSpace(AmountText(req["method"])))
	path := strings.Trim(strings.TrimSpace(AmountText(req["path"])), "/")
	if strings.Contains(path, "..") {
		return shopErr(400, "bad path")
	}
	base := "/api/ext/dogego.pos/shop"
	if _, ok := req["base"]; ok {
		base = strings.TrimSpace(AmountText(req["base"]))
	}
	rel := path
	if rel == "shop" {
		rel = ""
	} else if strings.HasPrefix(rel, "shop/") {
		rel = strings.TrimPrefix(rel, "shop/")
	}
	query := map[string]string{}
	if q, ok := req["query"].(map[string]interface{}); ok {
		for k, v := range q {
			query[k] = AmountText(v)
		}
	}
	body, _ := req["body"].(map[string]interface{})

	switch {
	case (method == "GET" || method == "HEAD") && (rel == "" || rel == "index.html"):
		return map[string]interface{}{
			"status":       200,
			"content_type": "text/html; charset=utf-8",
			"body":         customerPage(s, base),
		}
	case method == "GET" && rel == "catalog":
		return map[string]interface{}{"status": 200, "json": s.publicCatalog()}
	case method == "GET" && rel == "theme":
		s.mu.Lock()
		theme := shopTheme(s.db.ScreenTheme, s.db.ScreenHue)
		s.mu.Unlock()
		return map[string]interface{}{"status": 200, "json": theme}
	case method == "POST" && rel == "buy":
		if !s.allowBuy() {
			return shopErr(429, "Too many sales. Wait a moment and try again.")
		}
		out, err := s.CustomerBuy(AmountText(body["id"]), asNonNegInt(body["qty"]))
		if err != nil {
			return shopErr(400, err.Error())
		}
		return map[string]interface{}{"status": 200, "json": out}
	case method == "GET" && rel == "order":
		out, err := s.OrderStatus(query["id"])
		if err != nil {
			return shopErr(404, err.Error())
		}
		return map[string]interface{}{"status": 200, "json": out}
	case method == "GET" && strings.HasPrefix(rel, "media/"):
		parts := strings.Split(rel, "/")
		if len(parts) != 3 {
			return shopErr(404, "missing")
		}
		data, mime, err := s.imageBytes(parts[1], parts[2])
		if err != nil {
			return shopErr(404, "missing")
		}
		return map[string]interface{}{
			"status":       200,
			"content_type": mime,
			"body_base64":  base64.StdEncoding.EncodeToString(data),
		}
	default:
		return shopErr(404, "not found")
	}
}

func shopErr(status int, msg string) map[string]interface{} {
	return map[string]interface{}{
		"status": status,
		"json":   map[string]string{"error": msg},
	}
}

func customerPage(s *Service, base string) string {
	_ = s
	if strings.ContainsAny(base, "\"'<>") {
		base = ""
	}
	return strings.ReplaceAll(customerPageHTML, "__POS_BASE__", base)
}
