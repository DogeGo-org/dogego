// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Service is the point-of-sale back office: catalog, open ticket, and orders.
type Service struct {
	mu          sync.Mutex
	dir         string
	wallet      Wallet
	db          *fileDB
	payNote     string
	screenHost  string
	screenMu    sync.Mutex
	screenLn    net.Listener
	screenSrv   *http.Server
	boundHost   string
	boundPort   int
	screenErr   string
	hostedURLs  []string
	hostedPort  int
	buyWindow   time.Time
	buyCount    int
	lastRefresh time.Time
	payMu       sync.Mutex
}

// New loads pos.json from dir. wallet may be nil in tests that do not charge.
func New(dir string, wallet Wallet) (*Service, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, fmt.Errorf("extension data directory is missing")
	}
	db, err := loadDB(dir)
	if err != nil {
		return nil, err
	}
	return &Service{dir: dir, wallet: wallet, db: db}, nil
}

func (s *Service) saveLocked() error {
	return saveDB(s.dir, s.db)
}

// Snapshot returns the panel. Payment checks run on their own so a slow wallet
// history read cannot keep products and categories from opening.
func (s *Service) Snapshot() map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

// StartPaymentWatch checks open orders until stop is closed.
func (s *Service) StartPaymentWatch(stop <-chan struct{}) {
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				_, _ = s.CheckPayments()
			}
		}
	}()
}

func (s *Service) refreshPayments() {
	if s.wallet == nil {
		return
	}
	s.payMu.Lock()
	defer s.payMu.Unlock()
	s.mu.Lock()
	fresh := !s.lastRefresh.IsZero() && time.Since(s.lastRefresh) < 2*time.Second
	s.mu.Unlock()
	if fresh {
		return
	}
	// Read the wallet without the shop lock. The panel and the customer page
	// must stay usable while a history read is slow.
	got, err := s.receivedByAddress()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.payNote = "Payments could not be checked: " + err.Error()
		return
	}
	s.payNote = ""
	s.lastRefresh = time.Now()
	changed := false
	for i := range s.db.Orders {
		order := &s.db.Orders[i]
		if order.Address == "" || order.Status == statusCancelled {
			continue
		}
		rec, ok := got[order.Address]
		if !ok && order.Status == statusPaid {
			continue
		}
		before := order.Status
		beforeRecv := order.ReceivedKoinu
		beforeConf := order.Confirmations
		applyReceipt(s.db, order, rec)
		if order.Status != before || order.ReceivedKoinu != beforeRecv || order.Confirmations != beforeConf {
			changed = true
		}
	}
	if changed {
		_ = s.saveLocked()
	}
}

// AddCategory creates a category.
func (s *Service) AddCategory(name string) (map[string]interface{}, error) {
	return s.AddCategoryFields(map[string]interface{}{"name": name})
}

// AddCategoryFields creates a category and an optional picture.
func (s *Service) AddCategoryFields(fields map[string]interface{}) (map[string]interface{}, error) {
	name, err := cleanName(AmountText(fields["name"]), 40, "category name")
	if err != nil {
		return nil, err
	}
	pic, err := decodeImageChange(fields)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.categoryByName(name) != nil {
		return nil, fmt.Errorf("category %q already exists", name)
	}
	s.db.NextCategory++
	id := fmt.Sprintf("C%d", s.db.NextCategory)
	rel, err := s.commitImage(id, "", pic)
	if err != nil {
		s.db.NextCategory--
		return nil, err
	}
	s.db.Categories = append(s.db.Categories, Category{ID: id, Name: name, ImageFile: rel})
	if err := s.saveLocked(); err != nil {
		s.deleteImage(rel)
		return nil, err
	}
	return map[string]interface{}{"summary": "Added category " + name}, nil
}

// EditCategory renames a category and updates its picture.
func (s *Service) EditCategory(fields map[string]interface{}) (map[string]interface{}, error) {
	name, err := cleanName(AmountText(fields["name"]), 40, "category name")
	if err != nil {
		return nil, err
	}
	pic, err := decodeImageChange(fields)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cat := s.categoryByID(AmountText(fields["id"]))
	if cat == nil {
		return nil, fmt.Errorf("choose a category")
	}
	if other := s.categoryByName(name); other != nil && other.ID != cat.ID {
		return nil, fmt.Errorf("category %q already exists", name)
	}
	rel, err := s.commitImage(cat.ID, cat.ImageFile, pic)
	if err != nil {
		return nil, err
	}
	cat.Name = name
	cat.ImageFile = rel
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"summary": "Updated category " + name}, nil
}

// RenameCategory changes a category name.
func (s *Service) RenameCategory(id, name string) (map[string]interface{}, error) {
	name, err := cleanName(name, 40, "category name")
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cat := s.categoryByID(id)
	if cat == nil {
		return nil, fmt.Errorf("choose a category")
	}
	if other := s.categoryByName(name); other != nil && other.ID != cat.ID {
		return nil, fmt.Errorf("category %q already exists", name)
	}
	cat.Name = name
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"summary": "Renamed category to " + name}, nil
}

// RemoveCategory deletes a category. Products in it stay, with no category.
func (s *Service) RemoveCategory(id string) (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cat := s.categoryByID(id)
	if cat == nil {
		return nil, fmt.Errorf("choose a category")
	}
	name := cat.Name
	img := cat.ImageFile
	next := s.db.Categories[:0]
	for _, c := range s.db.Categories {
		if c.ID != cat.ID {
			next = append(next, c)
		}
	}
	s.db.Categories = next
	for i := range s.db.Products {
		if s.db.Products[i].CategoryID == id {
			s.db.Products[i].CategoryID = ""
		}
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	s.deleteImage(img)
	return map[string]interface{}{"summary": "Removed category " + name + ". Its products no longer have a category."}, nil
}

// AddProduct creates a product.
func (s *Service) AddProduct(fields map[string]interface{}) (map[string]interface{}, error) {
	p, err := s.productFromFields("", fields)
	if err != nil {
		return nil, err
	}
	pic, err := decodeImageChange(fields)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.CategoryID != "" && s.categoryByID(p.CategoryID) == nil {
		return nil, fmt.Errorf("choose a category that exists")
	}
	s.db.NextProduct++
	p.ID = fmt.Sprintf("P%d", s.db.NextProduct)
	rel, err := s.commitImage(p.ID, "", pic)
	if err != nil {
		s.db.NextProduct--
		return nil, err
	}
	p.ImageFile = rel
	s.db.Products = append(s.db.Products, p)
	if err := s.saveLocked(); err != nil {
		s.deleteImage(rel)
		return nil, err
	}
	return map[string]interface{}{"summary": "Added " + p.Name + " at " + FormatDOGE(p.PriceKoinu) + " DOGE"}, nil
}

// EditProduct replaces the editable fields of a product.
func (s *Service) EditProduct(fields map[string]interface{}) (map[string]interface{}, error) {
	id := strings.TrimSpace(AmountText(fields["id"]))
	p, err := s.productFromFields(id, fields)
	if err != nil {
		return nil, err
	}
	pic, err := decodeImageChange(fields)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := findProduct(s.db, p.ID)
	if cur == nil {
		return nil, fmt.Errorf("choose a product")
	}
	if p.CategoryID != "" && s.categoryByID(p.CategoryID) == nil {
		return nil, fmt.Errorf("choose a category that exists")
	}
	rel, err := s.commitImage(cur.ID, cur.ImageFile, pic)
	if err != nil {
		return nil, err
	}
	p.ID = cur.ID
	p.ImageFile = rel
	*cur = p
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"summary": "Updated " + p.Name}, nil
}

// RemoveProduct deletes a product and drops it from the open ticket.
func (s *Service) RemoveProduct(id string) (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := findProduct(s.db, strings.TrimSpace(id))
	if cur == nil {
		return nil, fmt.Errorf("choose a product")
	}
	name := cur.Name
	img := cur.ImageFile
	next := s.db.Products[:0]
	for _, p := range s.db.Products {
		if p.ID != cur.ID {
			next = append(next, p)
		}
	}
	s.db.Products = next
	ticket := s.db.Ticket[:0]
	for _, line := range s.db.Ticket {
		if line.ProductID != cur.ID {
			ticket = append(ticket, line)
		}
	}
	s.db.Ticket = ticket
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	s.deleteImage(img)
	return map[string]interface{}{"summary": "Removed " + name}, nil
}

// AddToTicket adds a quantity of a product to the open ticket.
func (s *Service) AddToTicket(productID string, qty int) (map[string]interface{}, error) {
	if qty < 1 || qty > 10000 {
		return nil, fmt.Errorf("quantity must be a whole number from 1 to 10000")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := findProduct(s.db, strings.TrimSpace(productID))
	if p == nil || !p.Active {
		return nil, fmt.Errorf("choose a product that is for sale")
	}
	already := ticketQty(s.db, p.ID)
	if p.Stock >= 0 && already+qty > p.Stock {
		return nil, fmt.Errorf("%s has %d left", p.Name, p.Stock)
	}
	found := false
	for i := range s.db.Ticket {
		if s.db.Ticket[i].ProductID == p.ID {
			s.db.Ticket[i].Qty += qty
			found = true
			break
		}
	}
	if !found {
		s.db.Ticket = append(s.db.Ticket, TicketLine{ProductID: p.ID, Qty: qty})
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"summary": fmt.Sprintf("Added %d × %s", qty, p.Name)}, nil
}

// ClearTicket drops the open ticket. Orders already charged are kept.
func (s *Service) ClearTicket() (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db.Ticket = nil
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"summary": "Ticket cleared"}, nil
}

// Charge turns the open ticket into an order and asks the wallet for a new
// receive address. The private key stays in the wallet.
func (s *Service) Charge(note string) (map[string]interface{}, error) {
	note = strings.TrimSpace(note)
	if len(note) > 200 {
		return nil, fmt.Errorf("note is too long")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lines, total, err := s.priceTicketLocked()
	if err != nil {
		return nil, err
	}
	s.db.NextOrder++
	id := fmt.Sprintf("O%d", s.db.NextOrder)
	addr, err := s.newReceiveAddress(id)
	if err != nil {
		s.db.NextOrder--
		return nil, err
	}
	order := Order{
		ID:         id,
		Created:    time.Now().UTC(),
		Status:     statusOpen,
		Lines:      lines,
		TotalKoinu: total,
		Address:    addr,
		Note:       note,
	}
	s.db.Orders = append(s.db.Orders, order)
	s.db.Ticket = nil
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"summary": "Order " + id + " is " + FormatDOGE(total) + " DOGE. Pay " + addr,
		"order":   id,
		"address": addr,
		"amount":  FormatDOGE(total),
		"uri":     paymentURI(addr, total),
	}, nil
}

// CheckPayments reads the wallet and updates every open order.
func (s *Service) CheckPayments() (map[string]interface{}, error) {
	if s.wallet == nil {
		return nil, fmt.Errorf("wallet is not available")
	}
	s.mu.Lock()
	s.lastRefresh = time.Time{}
	s.mu.Unlock()
	s.refreshPayments()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.payNote != "" {
		return nil, fmt.Errorf("%s", s.payNote)
	}
	return map[string]interface{}{"summary": "Payment status updated"}, nil
}

// CancelOrder marks an unpaid order cancelled. A paid order stays paid.
func (s *Service) CancelOrder(id string) (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := findOrder(s.db, strings.TrimSpace(id))
	if order == nil {
		return nil, fmt.Errorf("choose an order")
	}
	if order.Status == statusPaid {
		return nil, fmt.Errorf("order %s is already paid", order.ID)
	}
	if order.Status == statusCancelled {
		return map[string]interface{}{"summary": "Order " + order.ID + " was already cancelled"}, nil
	}
	order.Status = statusCancelled
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"summary": "Cancelled order " + order.ID}, nil
}

// SetConfig stores the shop name, confirmations, and the customer screen.
func (s *Service) SetConfig(fields map[string]interface{}) (map[string]interface{}, error) {
	name, err := cleanName(AmountText(fields["shop_name"]), 60, "shop name")
	if err != nil {
		return nil, err
	}
	minConf := asNonNegInt(fields["min_confirmations"])
	if _, ok := fields["min_confirmations"]; ok {
		if minConf > 100 {
			return nil, fmt.Errorf("confirmations must be from 0 to 100")
		}
	} else {
		minConf = 1
	}
	s.mu.Lock()
	screenOn := s.db.ScreenOn
	if _, ok := fields["screen_on"]; ok {
		screenOn = truthy(fields["screen_on"])
	}
	payButton := s.db.PayButton
	if _, ok := fields["pay_button"]; ok {
		payButton = truthy(fields["pay_button"])
	}
	port := s.db.ScreenPort
	if _, ok := fields["screen_port"]; ok {
		port = asNonNegInt(fields["screen_port"])
	}
	if port < 1 || port > 65535 {
		s.mu.Unlock()
		return nil, fmt.Errorf("port must be from 1 to 65535")
	}
	theme := s.db.ScreenTheme
	if _, ok := fields["screen_theme"]; ok {
		theme = normalizeScreenTheme(AmountText(fields["screen_theme"]))
	}
	hue := s.db.ScreenHue
	if _, ok := fields["screen_hue"]; ok {
		hue = normalizeHue(asNonNegInt(fields["screen_hue"]))
	}
	showResults := s.db.ShowResults
	if _, ok := fields["show_results"]; ok {
		showResults = truthy(fields["show_results"])
	}
	s.db.ShopName = name
	s.db.MinConfirmations = minConf
	s.db.ScreenOn = screenOn
	s.db.ScreenPort = port
	s.db.PayButton = payButton
	s.db.ScreenTheme = theme
	s.db.ScreenHue = hue
	s.db.ShowResults = showResults
	s.db.Version = 4
	err = s.saveLocked()
	host := s.screenHost
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	summary := fmt.Sprintf("Saved. An order is paid after %d confirmation(s).", minConf)
	if screenOn {
		if errText := s.applyScreen(true, port, host); errText != "" {
			summary += " Customer screen did not start: " + errText + "."
		} else if payButton {
			summary += " Customer screen is on, with a QR code and a wallet button."
		} else {
			summary += " Customer screen is on, with a QR code only."
		}
	} else {
		_ = s.applyScreen(false, port, host)
		summary += " Customer screen is off."
	}
	return map[string]interface{}{"summary": summary}, nil
}

func (s *Service) productFromFields(id string, fields map[string]interface{}) (Product, error) {
	name, err := cleanName(AmountText(fields["name"]), 80, "product name")
	if err != nil {
		return Product{}, err
	}
	price, err := ParseDOGE(AmountText(fields["price"]))
	if err != nil {
		return Product{}, err
	}
	if price <= 0 {
		return Product{}, fmt.Errorf("price must be more than 0")
	}
	sku := strings.TrimSpace(AmountText(fields["sku"]))
	if len(sku) > 40 {
		return Product{}, fmt.Errorf("sku is too long")
	}
	stock := -1
	if !truthy(fields["unlimited"]) {
		stock = asNonNegInt(fields["stock"])
		if stock > 1_000_000 {
			return Product{}, fmt.Errorf("stock is too large")
		}
	}
	cat, _ := fields["category_id"].(string)
	return Product{
		ID:         id,
		Name:       name,
		CategoryID: strings.TrimSpace(cat),
		PriceKoinu: price,
		SKU:        sku,
		Stock:      stock,
		Active:     !truthy(fields["hidden"]),
	}, nil
}

func (s *Service) priceTicketLocked() ([]OrderLine, int64, error) {
	if len(s.db.Ticket) == 0 {
		return nil, 0, fmt.Errorf("the ticket is empty")
	}
	var lines []OrderLine
	var total int64
	for _, line := range s.db.Ticket {
		p := findProduct(s.db, line.ProductID)
		if p == nil || !p.Active {
			return nil, 0, fmt.Errorf("a product on the ticket is no longer for sale")
		}
		if line.Qty < 1 {
			continue
		}
		if p.Stock >= 0 && line.Qty > p.Stock {
			return nil, 0, fmt.Errorf("%s has %d left", p.Name, p.Stock)
		}
		lineKoinu := p.PriceKoinu * int64(line.Qty)
		if p.PriceKoinu != 0 && lineKoinu/p.PriceKoinu != int64(line.Qty) {
			return nil, 0, fmt.Errorf("ticket total is too large")
		}
		if total > (1<<62)-lineKoinu {
			return nil, 0, fmt.Errorf("ticket total is too large")
		}
		total += lineKoinu
		lines = append(lines, OrderLine{
			ProductID: p.ID,
			Name:      p.Name,
			Qty:       line.Qty,
			UnitKoinu: p.PriceKoinu,
			LineKoinu: lineKoinu,
		})
	}
	if total <= 0 || len(lines) == 0 {
		return nil, 0, fmt.Errorf("the ticket is empty")
	}
	return lines, total, nil
}

func (s *Service) categoryByID(id string) *Category {
	id = strings.TrimSpace(id)
	for i := range s.db.Categories {
		if s.db.Categories[i].ID == id {
			return &s.db.Categories[i]
		}
	}
	return nil
}

func (s *Service) categoryByName(name string) *Category {
	for i := range s.db.Categories {
		if strings.EqualFold(s.db.Categories[i].Name, name) {
			return &s.db.Categories[i]
		}
	}
	return nil
}

func findProduct(db *fileDB, id string) *Product {
	for i := range db.Products {
		if db.Products[i].ID == id {
			return &db.Products[i]
		}
	}
	return nil
}

func findOrder(db *fileDB, id string) *Order {
	for i := range db.Orders {
		if db.Orders[i].ID == id {
			return &db.Orders[i]
		}
	}
	return nil
}

func ticketQty(db *fileDB, productID string) int {
	n := 0
	for _, line := range db.Ticket {
		if line.ProductID == productID {
			n += line.Qty
		}
	}
	return n
}

func cleanName(raw string, max int, label string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("%s is required", label)
	}
	if len(name) > max {
		return "", fmt.Errorf("%s is too long", label)
	}
	if strings.ContainsAny(name, "\r\n") {
		return "", fmt.Errorf("%s cannot contain a new line", label)
	}
	return name, nil
}

func truthy(v interface{}) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1" || s == "yes" || s == "on"
	case float64:
		return t != 0
	default:
		return false
	}
}

func paymentURI(addr string, koinu int64) string {
	return "dogecoin:" + addr + "?amount=" + FormatDOGE(koinu)
}
