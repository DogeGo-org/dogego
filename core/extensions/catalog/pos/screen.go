// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const defaultScreenPort = 4200

// RestoreScreen starts the customer page when the shop saved it as on.
func (s *Service) RestoreScreen() {
	s.mu.Lock()
	on := s.db.ScreenOn
	port := s.db.ScreenPort
	host := s.screenHost
	s.mu.Unlock()
	if !on {
		return
	}
	_ = s.applyScreen(true, port, host)
}

// StopScreen closes the customer page. Disable calls this.
func (s *Service) StopScreen() {
	s.mu.Lock()
	port := s.db.ScreenPort
	s.mu.Unlock()
	_ = s.applyScreen(false, port, "")
}

// applyScreen prefers a listener in the DogeGo process. The extension process
// is sandboxed and Windows will not let a browser reach it.
func (s *Service) applyScreen(on bool, port int, host string) string {
	binder, _ := s.wallet.(interface {
		BindCustomerScreen(port int, on bool) (string, error)
	})
	if !on {
		if binder != nil {
			_, _ = binder.BindCustomerScreen(port, false)
		}
		s.stopScreen()
		s.screenMu.Lock()
		s.hostedURLs = nil
		s.hostedPort = 0
		s.screenMu.Unlock()
		return ""
	}
	if binder != nil {
		text, err := binder.BindCustomerScreen(port, true)
		if err == nil {
			s.stopScreen()
			s.screenMu.Lock()
			s.hostedURLs = strings.Fields(text)
			s.hostedPort = port
			s.screenErr = ""
			s.screenMu.Unlock()
			return ""
		}
		if localErr := s.startScreen(host, port); localErr != nil {
			return err.Error() + ". " + localErr.Error()
		}
		s.screenMu.Lock()
		s.hostedURLs = nil
		s.hostedPort = 0
		s.screenMu.Unlock()
		return ""
	}
	if err := s.startScreen(host, port); err != nil {
		return err.Error()
	}
	s.screenMu.Lock()
	s.hostedURLs = nil
	s.hostedPort = 0
	s.screenMu.Unlock()
	return ""
}

func (s *Service) startScreen(host string, port int) error {
	if port < 1 || port > 65535 {
		port = defaultScreenPort
	}
	s.screenMu.Lock()
	if s.screenLn != nil && s.boundHost == host && s.boundPort == port {
		s.screenErr = ""
		s.screenMu.Unlock()
		return nil
	}
	old := s.detachScreenLocked()
	s.screenMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		s.screenMu.Lock()
		s.screenErr = err.Error()
		s.boundPort = 0
		s.screenMu.Unlock()
		return fmt.Errorf("port %d is not available", port)
	}
	srv := &http.Server{
		Handler:           s.screenHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	s.screenMu.Lock()
	s.screenLn = ln
	s.screenSrv = srv
	s.boundHost = host
	if ta, ok := ln.Addr().(*net.TCPAddr); ok {
		s.boundPort = ta.Port
	} else {
		s.boundPort = port
	}
	s.screenErr = ""
	s.screenMu.Unlock()
	go func() { _ = srv.Serve(ln) }()
	return nil
}

func (s *Service) stopScreen() {
	s.screenMu.Lock()
	old := s.detachScreenLocked()
	s.screenErr = ""
	s.screenMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
}

func (s *Service) detachScreenLocked() *http.Server {
	srv := s.screenSrv
	s.screenSrv = nil
	s.screenLn = nil
	s.boundHost = ""
	s.boundPort = 0
	return srv
}

func (s *Service) screenStatus() (running bool, port int, errText string) {
	s.screenMu.Lock()
	defer s.screenMu.Unlock()
	if s.hostedPort > 0 && len(s.hostedURLs) > 0 {
		return true, s.hostedPort, ""
	}
	return s.screenLn != nil, s.boundPort, s.screenErr
}

func (s *Service) hostedURLList() []string {
	s.screenMu.Lock()
	defer s.screenMu.Unlock()
	if len(s.hostedURLs) == 0 {
		return nil
	}
	out := make([]string, len(s.hostedURLs))
	copy(out, s.hostedURLs)
	return out
}

func (s *Service) allowBuy() bool {
	s.screenMu.Lock()
	defer s.screenMu.Unlock()
	now := time.Now()
	if s.buyWindow.IsZero() || now.Sub(s.buyWindow) > time.Minute {
		s.buyWindow = now
		s.buyCount = 0
	}
	if s.buyCount >= 40 {
		return false
	}
	s.buyCount++
	return true
}

func (s *Service) screenHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.servePage)
	mux.HandleFunc("GET /catalog", s.serveCatalog)
	mux.HandleFunc("GET /theme", s.serveTheme)
	mux.HandleFunc("POST /buy", s.serveBuy)
	mux.HandleFunc("GET /order", s.serveOrder)
	mux.HandleFunc("GET /media/{kind}/{id}", s.serveMedia)
	return mux
}

func (s *Service) servePage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, customerPage(s, ""))
}

func (s *Service) serveCatalog(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.publicCatalog())
}

func (s *Service) serveTheme(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	theme := shopTheme(s.db.ScreenTheme, s.db.ScreenHue)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, theme)
}

func (s *Service) serveBuy(w http.ResponseWriter, r *http.Request) {
	if !s.allowBuy() {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "Too many sales. Wait a moment and try again.",
		})
		return
	}
	var req struct {
		ID  string `json:"id"`
		Qty int    `json:"qty"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose a product and a quantity."})
		return
	}
	out, err := s.CustomerBuy(req.ID, req.Qty)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) serveOrder(w http.ResponseWriter, r *http.Request) {
	out, err := s.OrderStatus(r.URL.Query().Get("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) serveMedia(w http.ResponseWriter, r *http.Request) {
	data, mime, err := s.imageBytes(r.PathValue("kind"), r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = w.Write(data)
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Service) publicCatalog() map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	cats := make([]map[string]interface{}, 0, len(s.db.Categories))
	for _, c := range s.db.Categories {
		item := map[string]interface{}{"id": c.ID, "name": c.Name}
		if c.ImageFile != "" {
			item["image"] = "media/category/" + c.ID
		}
		cats = append(cats, item)
	}
	products := make([]map[string]interface{}, 0, len(s.db.Products))
	for _, p := range s.db.Products {
		if !p.Active || p.Stock == 0 {
			continue
		}
		item := map[string]interface{}{
			"id":          p.ID,
			"name":        p.Name,
			"category_id": p.CategoryID,
			"price":       FormatDOGE(p.PriceKoinu),
			"unlimited":   p.Stock < 0,
		}
		if p.Stock > 0 {
			item["stock"] = p.Stock
		}
		if p.ImageFile != "" {
			item["image"] = "media/product/" + p.ID
		}
		products = append(products, item)
	}
	return map[string]interface{}{
		"shop":       s.db.ShopName,
		"pay_button": s.db.PayButton,
		"theme":      shopTheme(s.db.ScreenTheme, s.db.ScreenHue),
		"categories": cats,
		"products":   products,
	}
}

// CustomerBuy opens one order for a product the customer tapped. The address
// comes from getnewaddress. The operator ticket is left alone.
func (s *Service) CustomerBuy(productID string, qty int) (map[string]interface{}, error) {
	if qty < 1 || qty > 10000 {
		return nil, fmt.Errorf("quantity must be a whole number from 1 to 10000")
	}
	s.mu.Lock()
	p := findProduct(s.db, strings.TrimSpace(productID))
	if p == nil || !p.Active {
		s.mu.Unlock()
		return nil, fmt.Errorf("that item is not for sale")
	}
	if p.Stock >= 0 && qty > p.Stock {
		left := p.Stock
		name := p.Name
		s.mu.Unlock()
		return nil, fmt.Errorf("%s has %d left", name, left)
	}
	lineKoinu := p.PriceKoinu * int64(qty)
	if p.PriceKoinu != 0 && lineKoinu/p.PriceKoinu != int64(qty) {
		s.mu.Unlock()
		return nil, fmt.Errorf("total is too large")
	}
	if lineKoinu <= 0 {
		s.mu.Unlock()
		return nil, fmt.Errorf("that item is not for sale")
	}
	productName := p.Name
	unit := p.PriceKoinu
	s.db.NextOrder++
	id := fmt.Sprintf("O%d", s.db.NextOrder)
	s.mu.Unlock()
	// getnewaddress saves the wallet. Do that outside the shop lock so the
	// catalog stays available while the address is issued.
	addr, err := s.newReceiveAddress(id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		if s.db.NextOrder > 0 {
			s.db.NextOrder--
		}
		return nil, err
	}
	p = findProduct(s.db, strings.TrimSpace(productID))
	if p == nil || !p.Active || p.PriceKoinu != unit {
		return nil, fmt.Errorf("that item is not for sale")
	}
	if p.Stock >= 0 && qty > p.Stock {
		return nil, fmt.Errorf("%s has %d left", p.Name, p.Stock)
	}
	order := Order{
		ID:      id,
		Created: time.Now().UTC(),
		Status:  statusOpen,
		Lines: []OrderLine{{
			ProductID: p.ID,
			Name:      productName,
			Qty:       qty,
			UnitKoinu: p.PriceKoinu,
			LineKoinu: lineKoinu,
		}},
		TotalKoinu: lineKoinu,
		Address:    addr,
		Note:       "customer screen",
	}
	s.db.Orders = append(s.db.Orders, order)
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return s.publicSaleLocked(&s.db.Orders[len(s.db.Orders)-1]), nil
}

// OrderStatus returns the customer view. Payment checks run on their own.
func (s *Service) OrderStatus(id string) (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := findOrder(s.db, strings.TrimSpace(id))
	if order == nil {
		return nil, fmt.Errorf("order not found")
	}
	return s.publicSaleLocked(order), nil
}

func (s *Service) publicSaleLocked(o *Order) map[string]interface{} {
	name := ""
	qty := 0
	if len(o.Lines) > 0 {
		name = o.Lines[0].Name
		qty = o.Lines[0].Qty
		if len(o.Lines) > 1 {
			name = fmt.Sprintf("%s and %d more", name, len(o.Lines)-1)
		}
	}
	uri := ""
	qr := ""
	if o.Address != "" && o.Status != statusCancelled {
		uri = paymentURI(o.Address, o.TotalKoinu)
		if png, err := qrcode.Encode(uri, qrcode.Medium, 280); err == nil {
			qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		}
	}
	customerPaid := o.Status == statusPaid || o.Status == statusSeen
	statusText := customerStatusText(o.Status)
	if customerPaid {
		statusText = "Paid. Thank you."
	}
	return map[string]interface{}{
		"id":          o.ID,
		"status":      o.Status,
		"status_text": statusText,
		"paid":        customerPaid,
		"name":        name,
		"qty":         qty,
		"total":       FormatDOGE(o.TotalKoinu),
		"address":     o.Address,
		"uri":         uri,
		"qr":          qr,
		"pay_button":  s.db.PayButton,
	}
}

func customerStatusText(status string) string {
	switch status {
	case statusPaid:
		return "Paid. Thank you."
	case statusPartial:
		return "Part of the payment has arrived."
	case statusSeen:
		return "Payment seen. Waiting for confirmations."
	case statusCancelled:
		return "This order was cancelled."
	default:
		return "Waiting for payment."
	}
}

func (s *Service) imageBytes(kind, id string) ([]byte, string, error) {
	if !safeImageID(id) {
		return nil, "", fmt.Errorf("missing")
	}
	s.mu.Lock()
	rel := ""
	switch kind {
	case "product":
		if p := findProduct(s.db, id); p != nil {
			rel = p.ImageFile
		}
	case "category":
		if c := s.categoryByID(id); c != nil {
			rel = c.ImageFile
		}
	}
	s.mu.Unlock()
	base := filepath.Base(rel)
	if !safeImageFile(base) {
		return nil, "", fmt.Errorf("missing")
	}
	data, err := os.ReadFile(filepath.Join(s.dir, "images", base))
	if err != nil {
		return nil, "", err
	}
	return data, imageMIME(base), nil
}

func screenURLs(port int) []string {
	seen := map[string]bool{}
	var out []string
	add := func(host string) {
		if host == "" || seen[host] {
			return
		}
		seen[host] = true
		out = append(out, fmt.Sprintf("http://%s:%d/", host, port))
	}
	add("127.0.0.1")
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifa := range ifaces {
		if ifa.Flags&net.FlagUp == 0 || ifa.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifa.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP == nil || ipnet.IP.IsLoopback() || ipnet.IP.IsLinkLocalUnicast() {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil {
				continue
			}
			add(ip.String())
		}
	}
	return out
}
