// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"dogego/ui/websecurity"
)

func TestPrivateClientPINRoutesWhenTrustPrivate(t *testing.T) {
	t.Setenv("DOGEGO_TRUST_PRIVATE_CLIENTS", "1")
	dir := t.TempDir()
	gate, err := websecurity.NewGate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.SetupPIN("", "123456"); err != nil {
		t.Fatal(err)
	}
	setDashboardTrustGate(gate)
	t.Cleanup(func() { setDashboardTrustGate(nil) })

	mux := http.NewServeMux()
	registerSecurityRoutes(mux, gate, securityRouteOpts{
		AllowRemoteUnlock: false,
		AllowPrivatePIN:   true,
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	priv := func(method, path string, body []byte) *http.Request {
		var req *http.Request
		if body == nil {
			req = httptest.NewRequest(method, path, nil)
		} else {
			req = httptest.NewRequest(method, path, bytes.NewReader(body))
		}
		req.RemoteAddr = "192.168.1.50:4321"
		return req
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, priv(http.MethodGet, "/api/security/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d body %q", rec.Code, rec.Body.String())
	}
	var st map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st["pin_enabled"] != true {
		t.Fatalf("status pin_enabled=%v", st["pin_enabled"])
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, priv(http.MethodGet, "/api/config", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("config before unlock: got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, priv(http.MethodPost, "/api/security/unlock", []byte(`{"pin":"123456"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock: got %d body %q", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("unlock did not set a session cookie")
	}

	cfgReq := priv(http.MethodGet, "/api/config", nil)
	cfgReq.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, cfgReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("config after unlock: got %d body %q", rec.Code, rec.Body.String())
	}

	pub := httptest.NewRequest(http.MethodGet, "/api/security/status", nil)
	pub.RemoteAddr = "203.0.113.9:9"
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, pub)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("public status: got %d body %q", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "forbidden\n" {
		t.Fatalf("public status body %q, want a single forbidden line", rec.Body.String())
	}
}

func TestPrivateClientPINRoutesStayClosedWithoutTrust(t *testing.T) {
	t.Setenv("DOGEGO_TRUST_PRIVATE_CLIENTS", "")
	dir := t.TempDir()
	gate, err := websecurity.NewGate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.SetupPIN("", "123456"); err != nil {
		t.Fatal(err)
	}
	setDashboardTrustGate(gate)
	t.Cleanup(func() { setDashboardTrustGate(nil) })

	mux := http.NewServeMux()
	registerSecurityRoutes(mux, gate, securityRouteOpts{})

	req := httptest.NewRequest(http.MethodGet, "/api/security/status", nil)
	req.RemoteAddr = "192.168.1.50:4321"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status without trust: got %d", rec.Code)
	}
}
