// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseDOGE(t *testing.T) {
	n, err := ParseDOGE("2.5")
	if err != nil || n != 250_000_000 {
		t.Fatalf("2.5 -> %d %v", n, err)
	}
	if _, err := ParseDOGE("12e4"); err == nil {
		t.Fatal("exponent accepted")
	}
	if _, err := ParseDOGE("1.123456789"); err == nil {
		t.Fatal("9 decimal places accepted")
	}
	if _, err := ParseDOGE("-1"); err == nil {
		t.Fatal("negative accepted")
	}
	if got := FormatDOGE(250_000_000); got != "2.5" {
		t.Fatalf("format %q", got)
	}
}

type fakeWallet struct {
	calls   []string
	next    string
	queue   []string
	byAddr  map[string]map[string]interface{}
	mempool map[string]map[string]interface{}
}

func (f *fakeWallet) CallWalletRPC(method string, params []json.RawMessage) (interface{}, error) {
	f.calls = append(f.calls, method)
	switch method {
	case "getnewaddress":
		if len(f.queue) > 0 {
			addr := f.queue[0]
			f.queue = f.queue[1:]
			return addr, nil
		}
		if f.next == "" {
			f.next = "DH5yaieqoZN36fDVciNyRueRGvGLR3mr7L"
		}
		return f.next, nil
	case "listreceivedbyaddress":
		var rows []interface{}
		for addr, row := range f.byAddr {
			item := map[string]interface{}{"address": addr}
			for k, v := range row {
				item[k] = v
			}
			rows = append(rows, item)
		}
		return rows, nil
	case "listtransactions":
		var rows []interface{}
		add := func(addr string, row map[string]interface{}) {
			item := map[string]interface{}{
				"address": addr, "category": "receive",
				"amount": row["amount"], "confirmations": row["confirmations"],
			}
			if ids, ok := row["txids"].([]interface{}); ok && len(ids) > 0 {
				item["txid"] = ids[0]
			}
			rows = append(rows, item)
		}
		for addr, row := range f.byAddr {
			add(addr, row)
		}
		for addr, row := range f.mempool {
			add(addr, row)
		}
		return rows, nil
	default:
		tFail := method
		return nil, errMethod(tFail)
	}
}

type errMethod string

func (e errMethod) Error() string { return "unexpected wallet method " + string(e) }

func TestSaleUsesNewAddressAndMarksPaid(t *testing.T) {
	w := &fakeWallet{byAddr: map[string]map[string]interface{}{}}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCategory("Drinks"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Kibble", "category_id": "C1", "price": "2", "unlimited": false, "stock": float64(5),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddToTicket("P1", 2); err != nil {
		t.Fatal(err)
	}
	out, err := s.Charge("counter")
	if err != nil {
		t.Fatal(err)
	}
	addr, _ := out["address"].(string)
	if addr == "" || !strings.HasPrefix(out["uri"].(string), "dogecoin:"+addr+"?amount=4") {
		t.Fatalf("charge result %#v", out)
	}
	for _, method := range w.calls {
		if method != "getnewaddress" {
			t.Fatalf("wallet method %s", method)
		}
	}
	w.byAddr[addr] = map[string]interface{}{
		"amount": 4.0, "confirmations": float64(0), "txids": []interface{}{"abc"},
	}
	if _, err := s.CheckPayments(); err != nil {
		t.Fatal(err)
	}
	order := findOrder(s.db, "O1")
	if order == nil || order.Status != statusSeen || order.StockApplied {
		t.Fatalf("mempool payment %#v", order)
	}
	seen, err := s.OrderStatus("O1")
	if err != nil {
		t.Fatal(err)
	}
	if seen["paid"] != true || seen["status"] != statusSeen || seen["status_text"] != "Paid. Thank you." {
		t.Fatalf("customer screen %#v", seen)
	}
	if p := findProduct(s.db, "P1"); p == nil || p.Stock != 5 {
		t.Fatalf("stock moved before confirmations %#v", p)
	}
	w.byAddr[addr] = map[string]interface{}{
		"amount": 4.0, "confirmations": float64(4), "txids": []interface{}{"abc"},
	}
	if _, err := s.CheckPayments(); err != nil {
		t.Fatal(err)
	}
	order = findOrder(s.db, "O1")
	if order == nil || order.Status != statusPaid || !order.StockApplied {
		t.Fatalf("order %#v", order)
	}
	if p := findProduct(s.db, "P1"); p == nil || p.Stock != 3 {
		t.Fatalf("stock %#v", p)
	}
	snap := s.Snapshot()
	raw, _ := json.Marshal(snap)
	if !strings.Contains(string(raw), `"type":"number"`) {
		t.Fatal("panel price field is not a number input")
	}
	if !strings.Contains(string(raw), `"row_form"`) || !strings.Contains(string(raw), "Edit product") || !strings.Contains(string(raw), "Edit category") || !strings.Contains(string(raw), `"display":"cards"`) {
		t.Fatal("product and category cards are missing an edit form")
	}
	if !strings.Contains(string(raw), `"cancel_label":"Cancel"`) {
		t.Fatal("edit form is missing Cancel")
	}
	if strings.Contains(string(raw), `"label":"Received"`) {
		t.Fatal("orders table still shows Received")
	}
	if !strings.Contains(string(raw), `"display":"confirm_pie"`) {
		t.Fatal("orders table is missing the confirmation pie")
	}
	if !strings.Contains(string(raw), `"display":"short_copy"`) {
		t.Fatal("orders table is missing the short address with copy")
	}
	if !strings.Contains(string(raw), `"confirm_title":"Cancel this order?"`) || !strings.Contains(string(raw), `"confirm_title":"Remove this product?"`) || !strings.Contains(string(raw), `"confirm_title":"Remove this category?"`) {
		t.Fatal("delete and cancel actions are missing a confirmation title")
	}
	if _, err := s.CheckPayments(); err != nil {
		t.Fatal(err)
	}
	if p := findProduct(s.db, "P1"); p.Stock != 3 {
		t.Fatalf("stock applied twice: %d", p.Stock)
	}
}

func TestMempoolOnlyReceiveMarksCustomerPaid(t *testing.T) {
	// Test-only fixture: listreceivedbyaddress stays empty, as on a node that
	// counts confirmed coins only. listtransactions still reports the mempool pay.
	w := &fakeWallet{
		byAddr:  map[string]map[string]interface{}{},
		mempool: map[string]map[string]interface{}{},
	}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Expresso", "price": "1", "unlimited": true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddToTicket("P1", 1); err != nil {
		t.Fatal(err)
	}
	out, err := s.Charge("counter")
	if err != nil {
		t.Fatal(err)
	}
	addr, _ := out["address"].(string)
	w.mempool[addr] = map[string]interface{}{
		"amount": 1.0, "confirmations": float64(0), "txids": []interface{}{"mempool-tx"},
	}
	if _, err := s.CheckPayments(); err != nil {
		t.Fatal(err)
	}
	order := findOrder(s.db, "O1")
	if order == nil || order.Status != statusSeen || order.StockApplied || order.ReceivedKoinu != 100_000_000 {
		t.Fatalf("mempool-only payment %#v", order)
	}
	seen, err := s.OrderStatus("O1")
	if err != nil {
		t.Fatal(err)
	}
	if seen["paid"] != true || seen["status"] != statusSeen || seen["status_text"] != "Paid. Thank you." {
		t.Fatalf("customer screen %#v", seen)
	}
}

func TestSnapshotDoesNotWaitOnWallet(t *testing.T) {
	w := &fakeWallet{byAddr: map[string]map[string]interface{}{}}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Expresso", "price": "1", "unlimited": true,
	}); err != nil {
		t.Fatal(err)
	}
	snap := s.Snapshot()
	raw, _ := json.Marshal(snap)
	if !strings.Contains(string(raw), "Expresso") {
		t.Fatal("panel snapshot is missing the product")
	}
	for _, method := range w.calls {
		if method != "getnewaddress" {
			t.Fatalf("snapshot asked the wallet for %s", method)
		}
	}
}

type slowWallet struct {
	fakeWallet
	started chan struct{}
	release chan struct{}
}

func (w *slowWallet) CallWalletRPC(method string, params []json.RawMessage) (interface{}, error) {
	if method == "listreceivedbyaddress" || method == "listtransactions" {
		select {
		case w.started <- struct{}{}:
		default:
		}
		<-w.release
	}
	return w.fakeWallet.CallWalletRPC(method, params)
}

func TestSnapshotReturnsWhilePaymentCheckWaits(t *testing.T) {
	// Test-only fixture: the wallet read stays blocked until the panel snapshot returns.
	w := &slowWallet{
		fakeWallet: fakeWallet{byAddr: map[string]map[string]interface{}{}},
		started:    make(chan struct{}, 1),
		release:    make(chan struct{}),
	}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Expresso", "price": "1", "unlimited": true,
	}); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_, _ = s.CheckPayments()
		close(done)
	}()
	select {
	case <-w.started:
	case <-time.After(2 * time.Second):
		t.Fatal("payment check did not reach the wallet")
	}
	snapDone := make(chan map[string]interface{}, 1)
	go func() { snapDone <- s.Snapshot() }()
	select {
	case snap := <-snapDone:
		raw, _ := json.Marshal(snap)
		if !strings.Contains(string(raw), "Expresso") {
			t.Fatal("panel snapshot is missing the product")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("panel snapshot waited on the wallet read")
	}
	close(w.release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("payment check did not finish")
	}
}

func TestPartialAndCancel(t *testing.T) {
	w := &fakeWallet{next: "DH5yaieqoZN36fDVciNyRueRGvGLR3mr7L", byAddr: map[string]map[string]interface{}{}}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Bone", "price": "10", "unlimited": true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddToTicket("P1", 1); err != nil {
		t.Fatal(err)
	}
	out, err := s.Charge("")
	if err != nil {
		t.Fatal(err)
	}
	addr := out["address"].(string)
	w.byAddr[addr] = map[string]interface{}{"amount": 1.5, "confirmations": float64(2)}
	if _, err := s.CheckPayments(); err != nil {
		t.Fatal(err)
	}
	if findOrder(s.db, "O1").Status != statusPartial {
		t.Fatalf("status %s", findOrder(s.db, "O1").Status)
	}
	if _, err := s.CancelOrder("O1"); err != nil {
		t.Fatal(err)
	}
	if findOrder(s.db, "O1").Status != statusCancelled {
		t.Fatal(findOrder(s.db, "O1").Status)
	}
}

func TestRenameAndRemoveCategory(t *testing.T) {
	s, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCategory("Food"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{"name": "Bowl", "category_id": "C1", "price": "1.25", "unlimited": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameCategory("C1", "Meals"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveCategory("C1"); err != nil {
		t.Fatal(err)
	}
	if p := findProduct(s.db, "P1"); p.CategoryID != "" || p.PriceKoinu != 125_000_000 {
		t.Fatalf("product %#v", p)
	}
	if _, err := s.RemoveProduct("P1"); err != nil {
		t.Fatal(err)
	}
	if findProduct(s.db, "P1") != nil {
		t.Fatal("product remains")
	}
}

const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

func TestPictureKeptUntilCleared(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCategoryFields(map[string]interface{}{"name": "Food", "image": tinyPNG}); err != nil {
		t.Fatal(err)
	}
	if s.db.Categories[0].ImageFile == "" {
		t.Fatal("category picture missing")
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Kibble", "price": "2", "unlimited": true, "image": tinyPNG,
	}); err != nil {
		t.Fatal(err)
	}
	p := findProduct(s.db, "P1")
	if p == nil || p.ImageFile == "" {
		t.Fatal("product picture missing")
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p.ImageFile))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.EditProduct(map[string]interface{}{
		"id": "P1", "name": "Kibble", "price": "3", "unlimited": true,
	}); err != nil {
		t.Fatal(err)
	}
	p = findProduct(s.db, "P1")
	if p.ImageFile == "" || p.PriceKoinu != 300_000_000 {
		t.Fatalf("edit dropped the picture: %#v", p)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Bad", "price": "1", "unlimited": true, "image": "aaaa",
	}); err == nil {
		t.Fatal("a file that is not a picture was accepted")
	}
	if _, err := s.EditProduct(map[string]interface{}{
		"id": "P1", "name": "Kibble", "price": "3", "unlimited": true, "clear_image": true,
	}); err != nil {
		t.Fatal(err)
	}
	if findProduct(s.db, "P1").ImageFile != "" {
		t.Fatal("picture still stored")
	}
}

func TestCustomerScreenQRAndPayButton(t *testing.T) {
	w := &fakeWallet{
		queue: []string{
			"DH5yaieqoZN36fDVciNyRueRGvGLR3mr7L",
			"DH5yaieqoZN36fDVciNyRueRGvGLR3mr7M",
		},
		byAddr: map[string]map[string]interface{}{},
	}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	s.screenHost = "127.0.0.1"
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Kibble", "price": "2", "unlimited": true,
	}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	out, err := s.SetConfig(map[string]interface{}{
		"shop_name": "Counter", "min_confirmations": float64(1),
		"screen_on": true, "screen_port": float64(port), "pay_button": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprint(out["summary"]), "wallet button") {
		t.Fatalf("summary %#v", out)
	}
	t.Cleanup(s.StopScreen)
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	page, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(page.Body)
	_ = page.Body.Close()
	if !strings.Contains(string(body), "Pay with a wallet") || !strings.Contains(string(body), "Payment QR code") || !strings.Contains(string(body), "Checkout") {
		t.Fatal("customer page is missing the QR code, the wallet button, or Checkout")
	}
	if !strings.Contains(string(body), "arrow_back") || !strings.Contains(string(body), "shopping_cart") || !strings.Contains(string(body), `"0 0 24 24"`) {
		t.Fatal("customer page buttons are missing Material icons")
	}
	if strings.Contains(string(body), "opacity: .42") || !strings.Contains(string(body), "has-photo") || !strings.Contains(string(body), "addrrow") || !strings.Contains(string(body), `el("span", "spin")`) || !strings.Contains(string(body), "checkPay()") {
		t.Fatal("customer page is missing the photo title, the compact address row, the waiting spinner, or the immediate payment check")
	}
	if strings.Contains(string(body), ">DOGECOIN<") {
		t.Fatal("customer page still shows the DOGECOIN banner")
	}
	buy := func() map[string]interface{} {
		t.Helper()
		res, err := http.Post(base+"/buy", "application/json", strings.NewReader(`{"id":"P1","qty":2}`))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var got map[string]interface{}
		if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("buy %d %#v", res.StatusCode, got)
		}
		return got
	}
	first := buy()
	if first["pay_button"] != true || first["address"] != "DH5yaieqoZN36fDVciNyRueRGvGLR3mr7L" || first["total"] != "4" {
		t.Fatalf("first sale %#v", first)
	}
	qr, _ := first["qr"].(string)
	if !strings.HasPrefix(qr, "data:image/png;base64,") || !strings.Contains(fmt.Sprint(first["uri"]), "dogecoin:") {
		t.Fatalf("qr %#v", first)
	}
	if len(s.db.Ticket) != 0 {
		t.Fatal("customer sale used the operator ticket")
	}
	if _, err := s.SetConfig(map[string]interface{}{
		"shop_name": "Counter", "min_confirmations": float64(1),
		"screen_on": true, "screen_port": float64(port), "pay_button": false,
	}); err != nil {
		t.Fatal(err)
	}
	second := buy()
	if second["pay_button"] != false || second["address"] == first["address"] {
		t.Fatalf("second sale %#v", second)
	}
	if !strings.HasPrefix(fmt.Sprint(second["qr"]), "data:image/png;base64,") {
		t.Fatal("qr missing when the wallet button is off")
	}
	for _, method := range w.calls {
		if method != "getnewaddress" && method != "listreceivedbyaddress" && method != "listtransactions" {
			t.Fatalf("wallet method %s", method)
		}
	}
	statusRes, err := http.Get(base + "/order?id=" + fmt.Sprint(second["id"]))
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]interface{}
	_ = json.NewDecoder(statusRes.Body).Decode(&status)
	_ = statusRes.Body.Close()
	if status["status_text"] != "Waiting for payment." || status["pay_button"] != false {
		t.Fatalf("status %#v", status)
	}
	raw, _ := json.Marshal(s.Snapshot())
	text := string(raw)
	if !strings.Contains(text, `"screen_on"`) || !strings.Contains(text, "QR code only") {
		t.Fatal("settings do not describe the customer screen")
	}
	if _, err := s.SetConfig(map[string]interface{}{
		"shop_name": "Counter", "min_confirmations": float64(1),
		"screen_on": false, "screen_port": float64(port), "pay_button": false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := http.Get(base + "/"); err == nil {
		t.Fatal("customer screen stayed up after it was turned off")
	}
}

type hostBinder struct {
	fakeWallet
	text  string
	calls int
}

func (h *hostBinder) BindCustomerScreen(port int, on bool) (string, error) {
	h.calls++
	if !on {
		return "", nil
	}
	if port < 1 {
		return "", fmt.Errorf("bad port")
	}
	return h.text, nil
}

func TestCustomerScreenUsesHostListener(t *testing.T) {
	w := &hostBinder{text: "http://127.0.0.1:4200/  http://192.168.1.20:4200/"}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	s.screenHost = "127.0.0.1"
	if _, err := s.SetConfig(map[string]interface{}{
		"shop_name": "Counter", "min_confirmations": float64(1),
		"screen_on": true, "screen_port": float64(4200), "pay_button": true,
	}); err != nil {
		t.Fatal(err)
	}
	if s.screenLn != nil {
		t.Fatal("extension accepted the browser itself")
	}
	raw, _ := json.Marshal(s.Snapshot())
	text := string(raw)
	if !strings.Contains(text, "192.168.1.20:4200") || !strings.Contains(text, `"/api/ext/dogego.pos/shop/"`) {
		t.Fatal("settings do not list the DogeGo listener")
	}
	s.StopScreen()
	if w.calls < 2 {
		t.Fatalf("stop calls %d", w.calls)
	}
}

func TestHandleHTTPCatalogAndPicture(t *testing.T) {
	s, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Kibble", "price": "1", "unlimited": true, "image": tinyPNG,
	}); err != nil {
		t.Fatal(err)
	}
	page := s.HandleHTTP(map[string]interface{}{"method": "GET", "path": "shop"})
	body, _ := page["body"].(string)
	if !strings.Contains(body, `var POS_BASE = "/api/ext/dogego.pos/shop";`) || page["content_type"] != "text/html; charset=utf-8" {
		t.Fatal("shop page base is missing")
	}
	root := s.HandleHTTP(map[string]interface{}{"method": "GET", "path": "", "base": ""})
	rootBody, _ := root["body"].(string)
	if !strings.Contains(rootBody, `var POS_BASE = "";`) {
		t.Fatal("screen port page should use the site root")
	}
	cat := s.HandleHTTP(map[string]interface{}{"method": "GET", "path": "shop/catalog"})
	payload, _ := cat["json"].(map[string]interface{})
	products, _ := payload["products"].([]map[string]interface{})
	if len(products) != 1 || products[0]["image"] != "media/product/P1" {
		t.Fatalf("catalog %#v", payload)
	}
	theme, _ := payload["theme"].(map[string]interface{})
	if theme["accent"] == "" || theme["dark"] != false {
		t.Fatalf("theme %#v", theme)
	}
	themeOnly := s.HandleHTTP(map[string]interface{}{"method": "GET", "path": "shop/theme"})
	themeJSON, _ := themeOnly["json"].(map[string]interface{})
	if themeJSON["accent"] == "" || themeJSON["hue"] != 45 {
		t.Fatalf("theme route %#v", themeOnly)
	}
	media := s.HandleHTTP(map[string]interface{}{"method": "GET", "path": "shop/media/product/P1"})
	if media["content_type"] != "image/png" || media["body_base64"] == "" {
		t.Fatalf("media %#v", media["content_type"])
	}
}

func TestPanelUsesPaymentCardDropdownAndHiddenResults(t *testing.T) {
	w := &fakeWallet{}
	s, err := New(t.TempDir(), w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCategory("Drinks"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddProduct(map[string]interface{}{
		"name": "Kibble", "category_id": "C1", "price": "1", "unlimited": true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddToTicket("P1", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Charge("counter"); err != nil {
		t.Fatal(err)
	}
	snap := s.Snapshot()
	ui, _ := snap["ui"].(map[string]interface{})
	if ui["hide_results_console"] != true {
		t.Fatalf("results should start hidden: %#v", ui["hide_results_console"])
	}
	if ui["refresh_seconds"] != 2 {
		t.Fatalf("till refresh %#v", ui["refresh_seconds"])
	}
	refreshSections, _ := ui["refresh_sections"].([]string)
	if len(refreshSections) != 2 || refreshSections[0] != "till" || refreshSections[1] != "orders" {
		t.Fatalf("refresh sections %#v", ui["refresh_sections"])
	}
	chips, _ := ui["status_chips"].([]map[string]interface{})
	if len(chips) < 2 || chips[1]["icon"] != "account_balance_wallet" {
		t.Fatalf("paid chip %#v", chips)
	}
	sections, _ := ui["sections"].(map[string]interface{})
	till, _ := sections["till"].(map[string]interface{})
	widgets, _ := till["widgets"].([]map[string]interface{})
	foundPay := false
	for _, widget := range widgets {
		if widget["type"] == "payment" && widget["address"] != "" && widget["amount"] == "1 DOGE" {
			foundPay = true
		}
		if widget["type"] == "callout" && widget["title"] == "Current payment" {
			t.Fatal("till still uses the plain current payment text")
		}
	}
	if !foundPay {
		t.Fatalf("till widgets %#v", widgets)
	}
	products, _ := sections["products"].(map[string]interface{})
	tools, _ := products["tools"].([]map[string]interface{})
	foundDrop := false
	for _, tool := range tools {
		fields, _ := tool["fields"].([]map[string]interface{})
		for _, field := range fields {
			if field["name"] == "category_id" && field["type"] == "dropdown" {
				foundDrop = true
			}
		}
	}
	if !foundDrop {
		t.Fatal("product category is not a dropdown")
	}
	settings, _ := sections["settings"].(map[string]interface{})
	stools, _ := settings["tools"].([]map[string]interface{})
	if len(stools) != 1 || stools[0]["autosave"] != true {
		t.Fatalf("settings %#v", stools)
	}
}
