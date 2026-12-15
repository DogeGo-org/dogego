// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package config

import (
	"encoding/json"
	"testing"
)

func TestNormalizeUpdateRepo(t *testing.T) {
	good := map[string]string{
		"dogego-org/dogego":                                 "dogego-org/dogego",
		"  someone/fork ":                                   "someone/fork",
		"https://github.com/someone/fork":                   "someone/fork",
		"https://github.com/someone/fork/":                  "someone/fork",
		"https://github.com/someone/fork.git":               "someone/fork",
		"github.com/someone/fork/releases/tag/v1.0.0":       "someone/fork",
		"HTTPS://GitHub.com/Some-One/My.Repo_1/tree/main/x": "Some-One/My.Repo_1",
	}
	for in, want := range good {
		got, err := NormalizeUpdateRepo(in)
		if err != nil || got != want {
			t.Errorf("NormalizeUpdateRepo(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "dogego", "/dogego", "owner/", "owner/..", "own er/repo",
		"https://example.com/owner/repo", "owner/repo?x=1", "-owner/repo", "owner/re po",
	} {
		if got, err := NormalizeUpdateRepo(in); err == nil {
			t.Errorf("NormalizeUpdateRepo(%q) = %q, want an error", in, got)
		}
	}
}

func TestNormalizeUpdateSourcesDedupesAndCaps(t *testing.T) {
	got, err := NormalizeUpdateSources([]UpdateSource{
		{Repo: "https://github.com/dogego-org/dogego", Enabled: false},
		{Repo: "DogeGo-Org/DogeGo", Enabled: true},
		{Repo: "someone/fork", Enabled: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Repo != "dogego-org/dogego" || got[0].Enabled || got[1].Repo != "someone/fork" || !got[1].Enabled {
		t.Fatalf("got %#v", got)
	}
	var many []UpdateSource
	for i := 0; i <= MaxUpdateSources; i++ {
		many = append(many, UpdateSource{Repo: "owner/repo" + string(rune('a'+i)), Enabled: true})
	}
	if _, err := NormalizeUpdateSources(many); err == nil {
		t.Fatal("want an error above the source cap")
	}
	if _, err := NormalizeUpdateSources([]UpdateSource{{Repo: "not a repo"}}); err == nil {
		t.Fatal("want an error for a bad repository")
	}
}

func TestSeedAndUpdateSettingsRoundTrip(t *testing.T) {
	raw := `{
		"datadir": "x", "network": "mainnet",
		"dnsseed": ["Seed.Example.org", "seed.example.org"],
		"dnsseed_disabled": ["SEED.multidoge.org"],
		"fixedseeds": false,
		"update_check": false,
		"addnode": [" 10.0.0.2:22556 ", ""],
		"update_sources": [{"repo": "https://github.com/someone/fork", "enabled": true}]
	}`
	var f File
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAndNormalize(&f); err != nil {
		t.Fatal(err)
	}
	if len(f.DNSSeeds) != 1 {
		t.Fatalf("dnsseed not deduped: %#v", f.DNSSeeds)
	}
	if len(f.DNSSeedDisabled) != 1 || f.DNSSeedDisabled[0] != "seed.multidoge.org" {
		t.Fatalf("dnsseed_disabled %#v", f.DNSSeedDisabled)
	}
	if len(f.AddedNodes) != 1 || f.AddedNodes[0] != "10.0.0.2:22556" {
		t.Fatalf("addnode %#v", f.AddedNodes)
	}
	if f.FixedSeedsEnabled() || f.UpdateCheckEnabled() {
		t.Fatal("fixedseeds and update_check should be off")
	}
	if len(f.UpdateSources) != 1 || f.UpdateSources[0].Repo != "someone/fork" {
		t.Fatalf("update_sources %#v", f.UpdateSources)
	}

	// The settings survive the file -> merged -> file trip the node does at start.
	back := FileFromMerged(FromFile(f))
	if back.FixedSeedsEnabled() || back.UpdateCheckEnabled() {
		t.Fatal("switches lost in merge")
	}
	if len(back.DNSSeedDisabled) != 1 || len(back.UpdateSources) != 1 || !back.UpdateSources[0].Enabled {
		t.Fatalf("lists lost in merge: %#v %#v", back.DNSSeedDisabled, back.UpdateSources)
	}

	var def File
	if !def.FixedSeedsEnabled() || !def.UpdateCheckEnabled() || !def.DNSSeedLookupEnabled() {
		t.Fatal("defaults must be on")
	}
}

func TestValidateRejectsBadSeedLists(t *testing.T) {
	for _, raw := range []string{
		`{"datadir":"x","network":"mainnet","dnsseed_disabled":["http://seed.example.org"]}`,
		`{"datadir":"x","network":"mainnet","addnode":["10.0.0.2 22556"]}`,
		`{"datadir":"x","network":"mainnet","update_sources":[{"repo":"https://example.com/a/b","enabled":true}]}`,
	} {
		var f File
		if err := json.Unmarshal([]byte(raw), &f); err != nil {
			t.Fatal(err)
		}
		if err := ValidateAndNormalize(&f); err == nil {
			t.Errorf("want an error for %s", raw)
		}
	}
}
