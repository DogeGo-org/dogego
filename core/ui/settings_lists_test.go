// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package ui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The Settings list editors live in their own script. Static files are routed
// one by one, so a missing route would leave the lists empty in the browser.
func TestSettingsListsScriptIsServed(t *testing.T) {
	mux := http.NewServeMux()
	addBrandingRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings_lists.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /settings_lists.js = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("content type %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "DogeGoSettingsLists") {
		t.Fatal("settings_lists.js does not export DogeGoSettingsLists")
	}
}

func TestSettingsListsWiring(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := fs.ReadFile(static, "static/"+name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	index := read("index.html")
	app := read("app.js")
	lists := read("settings_lists.js")

	// Every control the script drives must exist in the page.
	for _, id := range []string{
		"st-ext-remote-install", "st-rpc-allow-list", "st-rpc-allow",
		"st-update-auto", "st-update-sources", "st-update-sources-warn", "st-update-sources-reset",
		"st-dnsseed-lookup", "st-dns-seeds", "st-fixedseeds", "st-addnodes", "st-seeds-warn",
	} {
		if !strings.Contains(index, `id="`+id+`"`) {
			t.Errorf("index.html missing #%s", id)
		}
		if !strings.Contains(lists, `"`+id+`"`) {
			t.Errorf("settings_lists.js never touches #%s", id)
		}
	}

	// The script must load before app.js, which calls into it.
	at := strings.Index(index, `src="/settings_lists.js`)
	appAt := strings.Index(index, `<script defer src="/app.js`)
	if at < 0 || appAt < 0 || at > appAt {
		t.Fatalf("settings_lists.js must be loaded before app.js (lists=%d app=%d)", at, appAt)
	}
	for _, call := range []string{
		"DogeGoSettingsLists.applyConfig(f)",
		"DogeGoSettingsLists.applyRuntime(c.runtime)",
		"DogeGoSettingsLists.collect(body)",
	} {
		if !strings.Contains(app, call) {
			t.Errorf("app.js does not call %s", call)
		}
	}

	// Every config key the editors own is written on save.
	for _, key := range []string{
		"allow_remote_extension_install", "update_check", "update_sources",
		"dnsseed_lookup", "dnsseed_disabled", "dnsseed", "fixedseeds", "addnode", "rpcallowip",
	} {
		if !strings.Contains(lists, "body."+key) {
			t.Errorf("settings_lists.js does not save %s", key)
		}
	}

	// Workspace rule: no em dash in UI copy.
	for name, src := range map[string]string{"settings_lists.js": lists} {
		if strings.ContainsRune(src, '\u2014') {
			t.Errorf("%s contains an em dash", name)
		}
	}
}
