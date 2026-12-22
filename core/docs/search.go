// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package docs

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// SearchHit is one searchable slice of a markdown document.
// Anchor matches the heading id the docs viewer assigns, so a click can open
// that file and scroll to the section.
type SearchHit struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Heading string `json:"heading"`
	Anchor  string `json:"anchor"`
	Text    string `json:"text"`
}

const searchChunkRunes = 900

// IndexMarkdown splits one markdown file into heading sections the docs
// search can match. Heading ids follow the same rules as the web viewer.
func IndexMarkdown(path, md string) []SearchHit {
	path = strings.TrimSpace(path)
	body := withoutFences(md)
	lines := strings.Split(body, "\n")
	type section struct {
		heading string
		level   int
		text    string
	}
	var sections []section
	for _, line := range lines {
		level, heading, ok := parseHeading(line)
		if ok {
			sections = append(sections, section{heading: heading, level: level})
			continue
		}
		if len(sections) == 0 {
			sections = append(sections, section{})
		}
		plain := plainLine(line)
		if plain == "" {
			continue
		}
		cur := &sections[len(sections)-1]
		if cur.text != "" {
			cur.text += " "
		}
		cur.text += plain
	}
	title := ""
	for _, sec := range sections {
		if sec.level == 1 && sec.heading != "" {
			title = sec.heading
			break
		}
	}
	if title == "" {
		title = strings.TrimSuffix(pathBase(path), ".md")
	}
	used := map[string]int{}
	var hits []SearchHit
	for _, sec := range sections {
		heading := sec.heading
		anchor := ""
		if heading != "" {
			anchor = uniqueSlug(headingSlug(heading), used)
		}
		if heading == "" {
			heading = title
		}
		text := strings.TrimSpace(sec.text)
		chunks := chunkRunes(text, searchChunkRunes)
		if len(chunks) == 0 {
			chunks = []string{""}
		}
		for _, chunk := range chunks {
			hits = append(hits, SearchHit{
				Path:    path,
				Title:   title,
				Heading: heading,
				Anchor:  anchor,
				Text:    chunk,
			})
		}
	}
	if len(hits) == 0 {
		hits = append(hits, SearchHit{Path: path, Title: title, Heading: title})
	}
	return hits
}

func pathBase(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func withoutFences(md string) string {
	lines := strings.Split(md, "\n")
	var b strings.Builder
	in := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			in = !in
			b.WriteByte('\n')
			continue
		}
		if in {
			b.WriteByte('\n')
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func parseHeading(line string) (level int, text string, ok bool) {
	trim := strings.TrimRight(line, " \t")
	if !strings.HasPrefix(trim, "#") {
		return 0, "", false
	}
	i := 0
	for i < len(trim) && trim[i] == '#' {
		i++
	}
	if i == 0 || i > 6 {
		return 0, "", false
	}
	if i >= len(trim) || (trim[i] != ' ' && trim[i] != '\t') {
		return 0, "", false
	}
	text = headingPlain(trim[i:])
	if text == "" {
		return 0, "", false
	}
	return i, text, true
}

func headingPlain(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "# ")
	s = strings.TrimSpace(s)
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '[' {
			end := strings.IndexByte(s[i:], ']')
			if end > 1 && i+end+1 < len(s) && s[i+end+1] == '(' {
				close := strings.IndexByte(s[i+end+1:], ')')
				if close >= 0 {
					b.WriteString(s[i+1 : i+end])
					i = i + end + 1 + close + 1
					continue
				}
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == '`' || r == '*' {
			i += size
			continue
		}
		b.WriteRune(r)
		i += size
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func plainLine(line string) string {
	trim := strings.TrimSpace(line)
	if trim == "" || strings.HasPrefix(trim, "|") && strings.Contains(trim, "|") && strings.Count(trim, "|") >= 2 {
		// Keep table cell text, drop the pipes.
		trim = strings.ReplaceAll(trim, "|", " ")
	}
	return headingPlain(trim)
}

// headingSlug matches assignDocHeadingIds in the web viewer:
// lower case, drop characters that are not letters, numbers, spaces,
// underscores, or hyphens, then turn spaces into hyphens.
func headingSlug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteByte(' ')
		}
	}
	s := strings.Join(strings.Fields(b.String()), "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.Trim(s, "-")
	if s == "" {
		return "section"
	}
	return s
}

func uniqueSlug(slug string, used map[string]int) string {
	n := used[slug]
	used[slug] = n + 1
	if n == 0 {
		return slug
	}
	return slug + "-" + itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d [16]byte
	i := len(d)
	for n > 0 {
		i--
		d[i] = byte('0' + n%10)
		n /= 10
	}
	return string(d[i:])
}

func chunkRunes(s string, size int) []string {
	if s == "" {
		return nil
	}
	r := []rune(s)
	if len(r) <= size {
		return []string{s}
	}
	var out []string
	for i := 0; i < len(r); i += size {
		end := i + size
		if end > len(r) {
			end = len(r)
		}
		out = append(out, string(r[i:end]))
	}
	return out
}
