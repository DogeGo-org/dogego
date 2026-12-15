// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package version

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// testOnlyReleaseServer is a test-only stand-in for the GitHub releases API.
// It answers with one release per repository and records which were asked.
func testOnlyReleaseServer(t *testing.T, tags map[string]string) (*http.Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for repo, tag := range tags {
			if strings.HasPrefix(r.URL.Path, "/repos/"+repo+"/releases") {
				mu.Lock()
				asked = append(asked, repo)
				mu.Unlock()
				_ = json.NewEncoder(w).Encode([]ghRelease{{
					TagName: tag,
					HTMLURL: "https://github.com/" + repo + "/releases/tag/" + tag,
				}})
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	client := srv.Client()
	client.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		req.URL.Scheme = "http"
		req.URL.Host = srv.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(req)
	})
	return client, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), asked...)
	}
}

func resetUpdateConfig(t *testing.T) {
	t.Helper()
	t.Setenv("DOGEGO_NO_UPDATE_CHECK", "")
	ConfigureUpdates(true, nil)
	t.Cleanup(func() { ConfigureUpdates(true, nil) })
}

func TestOperatorSourcesReplaceTheDefault(t *testing.T) {
	resetUpdateConfig(t)
	client, asked := testOnlyReleaseServer(t, map[string]string{
		"dogego-org/dogego": "v0.2.0",
		"someone/fork":      "v0.3.0",
		"other/off":         "v9.0.0",
	})

	changed := ConfigureUpdates(true, []UpdateSource{
		{Owner: "someone", Repo: "fork", Enabled: true},
		{Owner: "other", Repo: "off", Enabled: false},
	})
	if !changed {
		t.Fatal("switching sources should report a change")
	}
	best, sources, err := fetchLatestRelease(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0] != "someone/fork" {
		t.Fatalf("sources=%v", sources)
	}
	if best.TagName != "v0.3.0" || best.Source != "https://github.com/someone/fork" {
		t.Fatalf("tag=%q source=%q", best.TagName, best.Source)
	}
	for _, repo := range asked() {
		if repo != "someone/fork" {
			t.Fatalf("asked %s, which is not switched on", repo)
		}
	}
}

func TestOperatorSourcesPickNewestAcrossRepos(t *testing.T) {
	resetUpdateConfig(t)
	client, _ := testOnlyReleaseServer(t, map[string]string{
		"dogego-org/dogego": "v0.4.0",
		"someone/fork":      "v0.3.0",
	})
	ConfigureUpdates(true, []UpdateSource{
		{Owner: "someone", Repo: "fork", Enabled: true},
		{Owner: "dogego-org", Repo: "dogego", Enabled: true},
	})
	best, sources, err := fetchLatestRelease(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 {
		t.Fatalf("both repositories should be asked: %v", sources)
	}
	if best.TagName != "v0.4.0" {
		t.Fatalf("tag=%q", best.TagName)
	}
}

func TestOperatorSourcesAllOffIsAnError(t *testing.T) {
	resetUpdateConfig(t)
	client, asked := testOnlyReleaseServer(t, map[string]string{"dogego-org/dogego": "v0.2.0"})
	ConfigureUpdates(true, []UpdateSource{{Owner: "dogego-org", Repo: "dogego", Enabled: false}})
	if _, _, err := fetchLatestRelease(context.Background(), client); err == nil {
		t.Fatal("want an error when no source is switched on")
	}
	if len(asked()) != 0 {
		t.Fatalf("nothing should be asked: %v", asked())
	}
}

func TestEmptyOperatorListRestoresDefault(t *testing.T) {
	resetUpdateConfig(t)
	ConfigureUpdates(true, []UpdateSource{{Owner: "someone", Repo: "fork", Enabled: true}})
	if !ConfigureUpdates(true, nil) {
		t.Fatal("going back to the default should report a change")
	}
	got := UpdateSourceLabels()
	if len(got) != 1 || got[0] != "dogego-org/dogego" {
		t.Fatalf("labels=%v", got)
	}
	if ConfigureUpdates(true, nil) {
		t.Fatal("same settings should not report a change")
	}
}

func TestUpdateCheckSwitchStopsTheCheck(t *testing.T) {
	resetUpdateConfig(t)
	client, asked := testOnlyReleaseServer(t, map[string]string{"dogego-org/dogego": "v99.0.0"})
	c := NewUpdateChecker(t.TempDir())
	c.client = client

	ConfigureUpdates(false, nil)
	if !UpdateCheckDisabled() {
		t.Fatal("update_check false should switch the check off")
	}
	c.RefreshNow(context.Background())
	if len(asked()) != 0 {
		t.Fatalf("no request should leave while off: %v", asked())
	}
	if c.Status().Available {
		t.Fatal("nothing should be offered while off")
	}

	ConfigureUpdates(true, nil)
	c.RefreshNow(context.Background())
	if !c.Status().Available {
		t.Fatalf("check should run again once switched on: %+v", c.Status())
	}

	// Off again: the cached release is not announced.
	ConfigureUpdates(false, nil)
	if c.SummaryFields()["dogego_update_available"] != false {
		t.Fatal("summary should not announce an update while the check is off")
	}
}

func TestForgetLatestDropsCachedRelease(t *testing.T) {
	resetUpdateConfig(t)
	client, _ := testOnlyReleaseServer(t, map[string]string{"someone/fork": "v99.0.0"})
	dir := t.TempDir()
	c := NewUpdateChecker(dir)
	c.client = client
	ConfigureUpdates(true, []UpdateSource{{Owner: "someone", Repo: "fork", Enabled: true}})
	c.RefreshNow(context.Background())
	if st := c.Status(); !st.Available || st.Source != "https://github.com/someone/fork" {
		t.Fatalf("status %+v", st)
	}

	// The operator goes back to the default source: the release cached from
	// the other repository must not stay installable.
	if !ConfigureUpdates(true, nil) {
		t.Fatal("want a change")
	}
	if updateSourceChecked(c.Status().Source) {
		t.Fatal("cached source should no longer count as checked")
	}
	c.ForgetLatest()
	if st := c.Status(); st.Available || st.LatestVersion != "" || st.DownloadURL != "" || st.Source != "" {
		t.Fatalf("release not forgotten: %+v", st)
	}
	// And it does not come back from disk.
	again := NewUpdateChecker(dir)
	again.loadState()
	if st := again.Status(); st.Available || st.LatestVersion != "" {
		t.Fatalf("release came back from disk: %+v", st)
	}
}

func TestEnvStillWinsOverConfig(t *testing.T) {
	resetUpdateConfig(t)
	t.Setenv("DOGEGO_NO_UPDATE_CHECK", "1")
	ConfigureUpdates(true, nil)
	if !UpdateCheckDisabled() || !UpdateCheckEnvDisabled() {
		t.Fatal("DOGEGO_NO_UPDATE_CHECK=1 must keep the check off")
	}
}
