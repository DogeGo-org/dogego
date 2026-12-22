// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package ui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"dogego/extensions"
	"dogego/ui/websecurity"
)

// registerExtensionHTTPGateway mounts a generic proxy at /api/ext/{extension.id}/...
// so packages can own REST APIs without dogego-specific host routes.
//
// Contract: enabled extension implements RPC method "httphandle" with one object param:
//
//	{ "method": "GET", "path": "v1/status", "query": {"k":"v"}, "body": {…} | null }
//
// Response may be the JSON body directly, or:
//
//	{ "status": 200, "json": {…}, "public": true }
//
// GET/HEAD/OPTIONS are public (CORS *). POST/PUT/PATCH/DELETE require dashboard unlock
// and a same-origin request (requestGuardMiddleware).
func registerExtensionHTTPGateway(mux *http.ServeMux, invoke func(method string, params []json.RawMessage) map[string]interface{}, webGate *websecurity.Gate) {
	if mux == nil || invoke == nil {
		return
	}
	mux.HandleFunc("/api/ext/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/ext/")
		rest = strings.Trim(rest, "/")
		if rest == "" {
			http.Error(w, "extension id required", http.StatusBadRequest)
			return
		}
		id, path := rest, ""
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			id = rest[:i]
			path = strings.Trim(rest[i+1:], "/")
		}
		id = strings.TrimSpace(id)
		if id == "" || strings.Contains(id, "..") || !extensions.ValidID(id) {
			http.Error(w, "bad extension id", http.StatusBadRequest)
			return
		}

		if r.Method == http.MethodOptions {
			// Only public reads are cross-origin; writes stay same-origin (dashboard unlock).
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		writeMethod := r.Method != http.MethodGet && r.Method != http.MethodHead
		// The point-of-sale customer page is public. A terminal is not the unlocked dashboard.
		publicShop := id == "dogego.pos" && (path == "shop" || strings.HasPrefix(path, "shop/"))
		if writeMethod && !publicShop {
			if webGate != nil && !webGate.RequireUnlocked(w, r) {
				return
			}
		}

		var body interface{}
		if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch) {
			raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if err == nil && len(raw) > 0 {
				_ = json.Unmarshal(raw, &body)
			}
		}
		query := map[string]string{}
		for k, vs := range r.URL.Query() {
			if len(vs) > 0 {
				query[k] = vs[0]
			}
		}
		req := map[string]interface{}{
			"method": r.Method,
			"path":   path,
			"query":  query,
			"body":   body,
		}
		param, _ := json.Marshal(req)
		rpc := extensions.ExtRPCPrefix(id) + "httphandle"
		res := invoke(rpc, []json.RawMessage{param})
		if errMsg, code := rpcResultErr(res); code != 0 {
			status := http.StatusBadGateway
			if code == -32601 {
				status = http.StatusServiceUnavailable
			}
			http.Error(w, errMsg, status)
			return
		}
		writeExtensionHTTPResult(w, res["result"], !writeMethod || publicShop)
	})
}

func writeExtensionHTTPResult(w http.ResponseWriter, payload interface{}, cors bool) {
	status := http.StatusOK
	if m, ok := payload.(map[string]interface{}); ok {
		if st, ok := asHTTPStatus(m["status"]); ok {
			status = st
		}
		if ct, _ := m["content_type"].(string); ct != "" {
			var raw []byte
			if b64, _ := m["body_base64"].(string); b64 != "" {
				decoded, err := base64.StdEncoding.DecodeString(b64)
				if err != nil {
					http.Error(w, "bad image", http.StatusBadGateway)
					return
				}
				raw = decoded
			} else if body, _ := m["body"].(string); body != "" {
				raw = []byte(body)
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
			if cors {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}
			if strings.HasPrefix(ct, "text/html") {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'")
				w.Header().Set("Referrer-Policy", "no-referrer")
			}
			w.WriteHeader(status)
			_, _ = w.Write(raw)
			return
		}
		if j, ok := m["json"]; ok {
			payload = j
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if cors {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// The customer screen listens in the DogeGo process. The extension runs inside
// a Windows AppContainer, which cannot accept a browser on 127.0.0.1 or the LAN.
var posShop struct {
	mu   sync.Mutex
	ln   net.Listener
	srv  *http.Server
	port int
}

func bindPOSShop(invoke func(method string, params []json.RawMessage) map[string]interface{}, id string, port int, on bool) (string, error) {
	if id != "dogego.pos" {
		return "", fmt.Errorf("customer screen is only for point of sale")
	}
	posShop.mu.Lock()
	defer posShop.mu.Unlock()
	if !on {
		closePOSShopLocked()
		return "", nil
	}
	if port < 1 || port > 65535 {
		port = 4200
	}
	if posShop.ln != nil && posShop.port == port {
		return shopURLText(port), nil
	}
	closePOSShopLocked()
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return "", fmt.Errorf("port %d is not available", port)
	}
	srv := &http.Server{Handler: posShopHandler(invoke), ReadHeaderTimeout: 5 * time.Second}
	posShop.ln = ln
	posShop.srv = srv
	posShop.port = port
	go func() { _ = srv.Serve(ln) }()
	return shopURLText(port), nil
}

func closePOSShopLocked() {
	if posShop.srv != nil {
		_ = posShop.srv.Close()
	}
	posShop.srv = nil
	posShop.ln = nil
	posShop.port = 0
}

func posShopHandler(invoke func(method string, params []json.RawMessage) map[string]interface{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		path := strings.Trim(r.URL.Path, "/")
		shopPath := "shop"
		if path != "" {
			shopPath = "shop/" + path
		}
		var body interface{}
		if r.Body != nil && r.Method == http.MethodPost {
			raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if err == nil && len(raw) > 0 {
				_ = json.Unmarshal(raw, &body)
			}
		}
		query := map[string]string{}
		for k, vs := range r.URL.Query() {
			if len(vs) > 0 {
				query[k] = vs[0]
			}
		}
		req := map[string]interface{}{
			"method": r.Method,
			"path":   shopPath,
			"base":   "",
			"query":  query,
			"body":   body,
		}
		param, _ := json.Marshal(req)
		res := invoke(extensions.ExtRPCPrefix("dogego.pos")+"httphandle", []json.RawMessage{param})
		if errMsg, code := rpcResultErr(res); code != 0 {
			http.Error(w, errMsg, http.StatusBadGateway)
			return
		}
		writeExtensionHTTPResult(w, res["result"], true)
	})
}

func shopURLText(port int) string {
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
	if err == nil {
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
	}
	return strings.Join(out, "  ")
}

func asHTTPStatus(v interface{}) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x >= 100 && x < 600 {
			return int(x), true
		}
	case int:
		if x >= 100 && x < 600 {
			return x, true
		}
	}
	return 0, false
}
