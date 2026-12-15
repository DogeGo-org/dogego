// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package ui

import (
	"io/fs"
	"net/http"
	"strings"
	"testing"

	"dogego/config"
)

func TestAlignWebUIWithListen(t *testing.T) {
	got := alignWebUIWithListen("10.69.0.25:2013", "localhost:2013")
	if got != "10.69.0.25:2013" {
		t.Fatalf("loopback form default should follow pup listen, got %q", got)
	}
	got = alignWebUIWithListen("10.69.0.25:2013", "127.0.0.1:2013")
	if got != "10.69.0.25:2013" {
		t.Fatalf("127.0.0.1 form default should follow pup listen, got %q", got)
	}
	got = alignWebUIWithListen("10.69.0.25:2013", "10.69.0.25:2013")
	if got != "10.69.0.25:2013" {
		t.Fatalf("already aligned: got %q", got)
	}
	got = alignWebUIWithListen("127.0.0.1:2013", "localhost:2013")
	if got != "localhost:2013" {
		t.Fatalf("loopback listen should keep form webui, got %q", got)
	}
	got = alignWebUIWithListen("0.0.0.0:2013", "localhost:2013")
	if got != "0.0.0.0:2013" {
		t.Fatalf("all-interfaces listen should replace loopback webui, got %q", got)
	}
}

func TestDualWebUIAddrsKeepNonLoopbackHost(t *testing.T) {
	cases := []struct{ base, wantMain, wantTest string }{
		{"", "localhost:2013", "localhost:2014"},
		{"localhost:2013", "localhost:2013", "localhost:2014"},
		{"127.0.0.1:2013", "localhost:2013", "localhost:2014"},
		// DogeBox pup address, saved from either dashboard.
		{"10.69.0.25:2013", "10.69.0.25:2013", "10.69.0.25:2014"},
		{"10.69.0.25:2014", "10.69.0.25:2013", "10.69.0.25:2014"},
		{"http://10.69.0.25:2013/", "10.69.0.25:2013", "10.69.0.25:2014"},
		{"0.0.0.0:2013", "0.0.0.0:2013", "0.0.0.0:2014"},
		{"[::]:2013", "[::]:2013", "[::]:2014"},
		{"node.lan:9000", "node.lan:2013", "node.lan:2014"},
	}
	for _, tc := range cases {
		gotMain, gotTest := dualWebUIAddrs(tc.base)
		if gotMain != tc.wantMain || gotTest != tc.wantTest {
			t.Fatalf("dualWebUIAddrs(%q) = %q, %q want %q, %q", tc.base, gotMain, gotTest, tc.wantMain, tc.wantTest)
		}
	}
}

// On DogeBox the dashboard listens on the pup address. Switching both networks
// on must put the testnet dashboard on that same address, not on localhost.
func TestBuildDualInstanceConfigsKeepsPupAddress(t *testing.T) {
	dir := t.TempDir()
	base := config.File{DataDir: dir, Network: "mainnet", WebUI: "10.69.0.25:2013"}
	mainnet, testnet, inst, _, _, err := buildDualInstanceConfigs(base, dir)
	if err != nil {
		t.Fatal(err)
	}
	if mainnet.WebUI != "10.69.0.25:2013" || testnet.WebUI != "10.69.0.25:2014" {
		t.Fatalf("webui mainnet %q testnet %q", mainnet.WebUI, testnet.WebUI)
	}
	if len(inst.Instances) != 2 || inst.Instances[0].WebUI != "10.69.0.25:2013" || inst.Instances[1].WebUI != "10.69.0.25:2014" {
		t.Fatalf("instances %+v", inst.Instances)
	}
}

// The network badge must open the other dashboard on the host the browser is
// already on (DogeBox forwards the port), not on the address the node binds.
func TestNetSwitcherOpensPeerOnBrowserHost(t *testing.T) {
	data, err := fs.ReadFile(static, "static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	app := string(data)
	for _, want := range []string{
		"function peerSwitchURL(url, loc)",
		"window.location.href = peerSwitchURL(url, window.location)",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
}

func TestSetupDashboardURLForBrowserDogeboxProxy(t *testing.T) {
	f := config.File{WebUI: "10.69.0.28:2013"}
	req, err := http.NewRequest(http.MethodPost, "http://10.69.0.28:2013/api/setup", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "http://dogebox:10002")
	got := setupDashboardURLForBrowser(req, f)
	if got != "http://dogebox:10002/" {
		t.Fatalf("DogeBox proxy origin should win over pup bind, got %q", got)
	}
}

func TestSetupDashboardURLForBrowserSameHostKeepsPort(t *testing.T) {
	f := config.File{WebUI: "localhost:9999"}
	req, err := http.NewRequest(http.MethodPost, "http://localhost:2013/api/setup", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "http://localhost:2013")
	got := setupDashboardURLForBrowser(req, f)
	if got != "http://localhost:9999/" {
		t.Fatalf("same hostname should keep configured webui port, got %q", got)
	}
}

func TestSetupDashboardURLForBrowserRefererFallback(t *testing.T) {
	f := config.File{WebUI: "10.69.0.28:2013"}
	req, err := http.NewRequest(http.MethodPost, "http://10.69.0.28:2013/api/setup", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Referer", "http://dogebox:10002/")
	got := setupDashboardURLForBrowser(req, f)
	if got != "http://dogebox:10002/" {
		t.Fatalf("Referer host should win when Origin missing, got %q", got)
	}
}
