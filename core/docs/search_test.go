// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package docs

import "testing"

func TestIndexMarkdownHeadingsAndBody(t *testing.T) {
	md := "# Wallet\n\nIntro.\n\n## Seeds and peers\n\nA seed only suggests peers.\n\n## Status\n\none\n\n## Status\n\ntwo\n"
	hits := IndexMarkdown("docs/WEB_UI.md", md)
	if len(hits) < 4 {
		t.Fatalf("hits %d", len(hits))
	}
	if hits[0].Title != "Wallet" || hits[0].Anchor != "wallet" {
		t.Fatalf("first %#v", hits[0])
	}
	var seeds *SearchHit
	var status2 *SearchHit
	for i := range hits {
		if hits[i].Heading == "Seeds and peers" {
			seeds = &hits[i]
		}
		if hits[i].Heading == "Status" && hits[i].Anchor == "status-1" {
			status2 = &hits[i]
		}
	}
	if seeds == nil || seeds.Anchor != "seeds-and-peers" || seeds.Path != "docs/WEB_UI.md" {
		t.Fatalf("seeds %#v", seeds)
	}
	if seeds.Text == "" || !contains(seeds.Text, "suggests peers") {
		t.Fatalf("seeds text %q", seeds.Text)
	}
	if status2 == nil || !contains(status2.Text, "two") {
		t.Fatalf("duplicate heading %#v", status2)
	}
}

func TestIndexMarkdownSkipsFencedHeading(t *testing.T) {
	md := "# Guide\n\n```\n## Not a heading\n```\n\n## Real\n\nBody.\n"
	hits := IndexMarkdown("docs/A.md", md)
	for _, h := range hits {
		if h.Heading == "Not a heading" {
			t.Fatalf("fenced heading indexed: %#v", h)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
