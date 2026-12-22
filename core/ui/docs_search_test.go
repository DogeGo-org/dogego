// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package ui

import (
	"strings"
	"testing"
)

func TestDocSearchIndexFindsSections(t *testing.T) {
	hits := DocSearchIndex()
	if len(hits) < 20 {
		t.Fatalf("search index has %d hits", len(hits))
	}
	var web, pos bool
	for _, h := range hits {
		if strings.HasSuffix(h.Path, "WEB_UI.md") && h.Anchor != "" && h.Heading != "" {
			web = true
		}
		if strings.Contains(h.Path, "extensions/catalog/pos/docs/USER_GUIDE.md") {
			pos = true
		}
	}
	if !web {
		t.Fatal("expected a WEB_UI.md section with an anchor")
	}
	if !pos {
		t.Fatal("expected the point of sale user guide in the search index")
	}
}
