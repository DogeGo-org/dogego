// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package config

import (
	"fmt"
	"regexp"
	"strings"

	"dogego/version"
)

// MaxUpdateSources caps how many repositories one release check may query.
const MaxUpdateSources = 8

var updateRepoPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})/[A-Za-z0-9._-]{1,100}$`)

// NormalizeUpdateRepo turns "https://github.com/owner/name", "github.com/owner/name"
// or "owner/name" into "owner/name". Anything else is an error.
func NormalizeUpdateRepo(s string) (string, error) {
	r := strings.TrimSpace(s)
	low := strings.ToLower(r)
	for _, p := range []string{"https://github.com/", "http://github.com/", "github.com/"} {
		if strings.HasPrefix(low, p) {
			r = r[len(p):]
			break
		}
	}
	// A pasted link may continue past the repository (/releases, /tree/main).
	if parts := strings.Split(strings.Trim(r, "/"), "/"); len(parts) >= 2 {
		r = parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")
	}
	if !updateRepoPattern.MatchString(r) || strings.Contains(r, "..") {
		return "", fmt.Errorf("update source %q: want a GitHub repository as owner/name", strings.TrimSpace(s))
	}
	return r, nil
}

// NormalizeUpdateSources validates the list, drops repeats and keeps order.
func NormalizeUpdateSources(in []UpdateSource) ([]UpdateSource, error) {
	if len(in) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]UpdateSource, 0, len(in))
	for _, s := range in {
		repo, err := NormalizeUpdateRepo(s.Repo)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(repo)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, UpdateSource{Repo: repo, Enabled: s.Enabled})
	}
	if len(out) > MaxUpdateSources {
		return nil, fmt.Errorf("update_sources: at most %d repositories", MaxUpdateSources)
	}
	return out, nil
}

// ApplyUpdateSettings hands the update_check and update_sources settings to the
// release checker. It reports whether the repositories to check changed.
func (f File) ApplyUpdateSettings() bool {
	list := make([]version.UpdateSource, 0, len(f.UpdateSources))
	for _, s := range f.UpdateSources {
		// A hand-edited file is not normalized on load, so do it here. An entry
		// that is not a GitHub owner/name is skipped.
		repo, err := NormalizeUpdateRepo(s.Repo)
		if err != nil {
			continue
		}
		if src, ok := version.ParseUpdateRepo(repo, s.Enabled); ok {
			list = append(list, src)
		}
	}
	return version.ConfigureUpdates(f.UpdateCheckEnabled(), list)
}

// dedupeHosts drops repeated hostnames (case-insensitive) and keeps order.
func dedupeHosts(in []string) []string {
	if len(in) == 0 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := in[:0]
	for _, h := range in {
		key := strings.ToLower(h)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, h)
	}
	return out
}
