// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// catalogRefreshFixture is a test-only HTTPS server that plays the role of the
// catalog host: it serves a catalog.json and the example extension package.
type catalogRefreshFixture struct {
	srv          *httptest.Server
	catalogHits  atomic.Int32
	packageHits  atomic.Int32
	listedSHA256 string
}

func newCatalogRefreshFixture(t *testing.T, pkg []byte, listedSHA256 string) *catalogRefreshFixture {
	t.Helper()
	f := &catalogRefreshFixture{listedSHA256: listedSHA256}
	mux := http.NewServeMux()
	mux.HandleFunc("/catalog.json", func(w http.ResponseWriter, r *http.Request) {
		f.catalogHits.Add(1)
		_ = json.NewEncoder(w).Encode(f.catalog(f.listedSHA256))
	})
	mux.HandleFunc("/hello-universal.zip", func(w http.ResponseWriter, r *http.Request) {
		f.packageHits.Add(1)
		_, _ = w.Write(pkg)
	})
	f.srv = httptest.NewTLSServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *catalogRefreshFixture) catalog(sha string) CatalogFile {
	return CatalogFile{
		CatalogVersion: 1,
		Extensions: []CatalogEntry{{
			ID:      "example.go",
			Name:    "Hello",
			Version: "0.1.0",
			Downloads: map[string]PlatformArtifact{
				"universal": {DownloadURL: f.srv.URL + "/hello-universal.zip", SHA256: sha},
			},
		}},
	}
}

// manager returns a Manager that reads its catalog from the fixture and already
// holds a cached catalog listing cachedSHA256.
func (f *catalogRefreshFixture) manager(t *testing.T, cachedSHA256 string) *Manager {
	t.Helper()
	m := NewManager(t.TempDir(), "testnet", nil)
	m.httpTransport = f.srv.Client().Transport
	m.catalogSources = []string{f.srv.URL + "/catalog.json"}
	cachePath := filepath.Join(m.rootDir, catalogCacheFile)
	if err := m.saveCatalogCache(cachePath, m.catalogSources, f.catalog(cachedSHA256)); err != nil {
		t.Fatal(err)
	}
	return m
}

func readHelloUniversalZip(t *testing.T) ([]byte, string) {
	t.Helper()
	pkg, err := os.ReadFile(filepath.Join("catalog", "example-go", "dist", "hello-universal.zip"))
	if err != nil {
		t.Skip("example universal zip not built")
	}
	return pkg, hex.EncodeToString(sha256Sum(pkg))
}

// A package republished while the node still holds an older cached catalog
// must install once the catalog is read again.
func TestInstallCatalogEntryRefreshesStaleCatalogHash(t *testing.T) {
	pkg, realSHA := readHelloUniversalZip(t)
	staleSHA := strings.Repeat("0", 64)
	f := newCatalogRefreshFixture(t, pkg, realSHA)
	m := f.manager(t, staleSHA)

	row, err := m.InstallCatalogEntry(context.Background(), "example.go")
	if err != nil {
		t.Fatalf("InstallCatalogEntry: %v", err)
	}
	if row.ID != "example.go" {
		t.Fatalf("installed %q, want example.go", row.ID)
	}
	if got := f.catalogHits.Load(); got != 1 {
		t.Fatalf("catalog fetched %d times, want 1 (only after the mismatch)", got)
	}
	if got := f.packageHits.Load(); got != 2 {
		t.Fatalf("package fetched %d times, want 2", got)
	}
	cat, ok := m.loadCatalogCache(filepath.Join(m.rootDir, catalogCacheFile), m.catalogSources)
	if !ok || catalogEntrySHA256(&cat.Extensions[0]) != realSHA {
		t.Fatalf("cached catalog was not replaced with the fresh one (ok=%v)", ok)
	}
}

// When the fresh catalog still lists a hash the download does not match, the
// package must be refused and nothing unpacked.
func TestInstallCatalogEntryStillRejectsWrongHash(t *testing.T) {
	pkg, realSHA := readHelloUniversalZip(t)
	wrongSHA := strings.Repeat("0", 64)
	f := newCatalogRefreshFixture(t, pkg, wrongSHA)
	m := f.manager(t, wrongSHA)

	_, err := m.InstallCatalogEntry(context.Background(), "example.go")
	if !errors.Is(err, ErrSHA256Mismatch) {
		t.Fatalf("got %v, want sha256 mismatch", err)
	}
	if !strings.Contains(err.Error(), realSHA) || !strings.Contains(err.Error(), wrongSHA) {
		t.Fatalf("error should name both hashes: %v", err)
	}
	if got := f.packageHits.Load(); got != 1 {
		t.Fatalf("package fetched %d times, want 1 (no retry when the catalog hash is unchanged)", got)
	}
	if _, err := os.Stat(filepath.Join(m.rootDir, "example.go")); !os.IsNotExist(err) {
		t.Fatalf("extension folder exists after a rejected package (stat err=%v)", err)
	}
}
