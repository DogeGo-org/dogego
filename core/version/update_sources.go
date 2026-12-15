// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package version

import (
	"strings"
	"sync"
)

// UpdateSource is a GitHub repository checked for DogeGo releases.
// Disable sources by setting Enabled false when consolidating to one canonical repo.
type UpdateSource struct {
	Owner   string
	Repo    string
	Enabled bool
}

// DefaultUpdateSources lists GitHub repos checked for DogeGo releases.
// Canonical source is dogego-org/dogego only.
var DefaultUpdateSources = []UpdateSource{
	{Owner: "dogego-org", Repo: "dogego", Enabled: true},
}

const preferredUpdateOwner = "dogego-org"

// PreferredCatalogURL is the extension catalog on dogego-org/dogego.
const PreferredCatalogURL = "https://raw.githubusercontent.com/dogego-org/dogego/main/core/extensions/catalog/catalog.json"

var (
	updateConfMu sync.RWMutex
	// operatorSources is the list the operator saved in dogecoinconf.json
	// (update_sources). nil means "use DefaultUpdateSources".
	operatorSources []UpdateSource
	// operatorCheckOff is true when the operator set update_check to false.
	operatorCheckOff bool
)

// ConfigureUpdates applies the operator's update settings from the config file
// and reports whether the set of repositories that will be checked changed.
// An empty list restores the default source. DOGEGO_NO_UPDATE_CHECK=1 still
// turns the check off regardless of checkOn.
func ConfigureUpdates(checkOn bool, list []UpdateSource) (sourcesChanged bool) {
	before := strings.Join(UpdateSourceLabels(), ",")
	updateConfMu.Lock()
	operatorCheckOff = !checkOn
	if len(list) == 0 {
		operatorSources = nil
	} else {
		operatorSources = append([]UpdateSource(nil), list...)
	}
	updateConfMu.Unlock()
	return before != strings.Join(UpdateSourceLabels(), ",")
}

// ParseUpdateRepo splits "owner/name" into an UpdateSource.
func ParseUpdateRepo(repo string, enabled bool) (UpdateSource, bool) {
	owner, name, ok := strings.Cut(strings.TrimSpace(repo), "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return UpdateSource{}, false
	}
	return UpdateSource{Owner: owner, Repo: name, Enabled: enabled}, true
}

// UpdateSourceLabels returns the repositories that will be checked, as owner/name.
func UpdateSourceLabels() []string {
	list, _ := enabledUpdateSources()
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, s.Owner+"/"+s.Repo)
	}
	return out
}

// updateSourceChecked reports whether a cached release source
// ("https://github.com/owner/name") is still one of the repositories checked.
func updateSourceChecked(source string) bool {
	repo := strings.TrimPrefix(strings.TrimSpace(source), "https://github.com/")
	for _, label := range UpdateSourceLabels() {
		if strings.EqualFold(label, repo) {
			return true
		}
	}
	return false
}

// enabledUpdateSources returns the sources to query and whether the operator
// chose them (true) or they are the built-in default (false).
func enabledUpdateSources() ([]UpdateSource, bool) {
	updateConfMu.RLock()
	list, custom := operatorSources, operatorSources != nil
	updateConfMu.RUnlock()
	if !custom {
		list = DefaultUpdateSources
	}
	out := make([]UpdateSource, 0, len(list))
	for _, s := range list {
		if s.Enabled && s.Owner != "" && s.Repo != "" {
			out = append(out, s)
		}
	}
	return out, custom
}
