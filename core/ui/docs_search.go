// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package ui

import (
	"sync"

	"dogego/docs"
)

var (
	docSearchOnce sync.Once
	docSearchHits []docs.SearchHit
)

// DocSearchIndex returns one hit per section of every embedded markdown file.
// Built once per process from the same files the Docs tab can open.
func DocSearchIndex() []docs.SearchHit {
	docSearchOnce.Do(func() {
		names := EmbeddedMarkdownFiles()
		hits := make([]docs.SearchHit, 0, len(names)*8)
		for _, name := range names {
			b, canon, err := ReadEmbeddedMarkdown(name)
			if err != nil {
				continue
			}
			p := canon
			if p == "" {
				p = name
			}
			hits = append(hits, docs.IndexMarkdown(p, string(b))...)
		}
		docSearchHits = hits
	})
	return docSearchHits
}
