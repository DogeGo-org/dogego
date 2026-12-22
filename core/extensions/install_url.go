// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	installHTTPTimeout = 120 * time.Second
	installMaxBytes    = MaxExtensionZipBytes
)

// InstallFromURL downloads a verified zip and installs it.
func (m *Manager) InstallFromURL(ctx context.Context, url, wantSHA256 string) (InstalledRow, error) {
	if m == nil {
		return InstalledRow{}, fmt.Errorf("extensions unwired")
	}
	url = strings.TrimSpace(url)
	if url == "" {
		return InstalledRow{}, fmt.Errorf("empty download url")
	}
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		return InstalledRow{}, fmt.Errorf("only https download urls are allowed")
	}
	if _, _, _, _, ok := ParseGitHubTreeURL(url); ok {
		return m.InstallFromGitHubTree(ctx, url)
	}
	sha := strings.TrimSpace(strings.ToLower(wantSHA256))
	if sha == "" {
		return InstalledRow{}, fmt.Errorf("sha256 required before unpacking a downloaded extension")
	}
	tmp, err := m.downloadToTemp(ctx, url)
	if err != nil {
		return InstalledRow{}, err
	}
	defer os.Remove(tmp)
	if err := verifyFileSHA256(tmp, sha); err != nil {
		return InstalledRow{}, err
	}
	return m.InstallZip(tmp)
}

// InstallCatalogEntry installs a catalog row (builtin entries are no-ops).
//
// The catalog is cached for hours. A package republished inside that window
// no longer matches the cached hash, so on a mismatch the catalog is read
// again and the install retried once. The download is still only unpacked
// when it matches the hash the catalog lists.
func (m *Manager) InstallCatalogEntry(ctx context.Context, id string) (InstalledRow, error) {
	entry, err := m.catalogEntry(ctx, id, false)
	if err != nil {
		return InstalledRow{}, err
	}
	row, err := m.installCatalogEntry(ctx, id, entry)
	if err == nil || !errors.Is(err, ErrSHA256Mismatch) {
		return row, err
	}
	fresh, ferr := m.catalogEntry(ctx, id, true)
	if ferr != nil || catalogEntrySHA256(fresh) == catalogEntrySHA256(entry) {
		return InstalledRow{}, err
	}
	return m.installCatalogEntry(ctx, id, fresh)
}

// catalogEntry finds one catalog row. force skips the cached catalog.
func (m *Manager) catalogEntry(ctx context.Context, id string, force bool) (*CatalogEntry, error) {
	cat, err := m.FetchCatalog(ctx, force)
	if err != nil {
		return nil, err
	}
	for i := range cat.Extensions {
		if cat.Extensions[i].ID == id {
			return &cat.Extensions[i], nil
		}
	}
	return nil, fmt.Errorf("extension %q not in catalog", id)
}

// catalogEntrySHA256 is the hash the catalog lists for the package this host would download.
func catalogEntrySHA256(entry *CatalogEntry) string {
	if entry == nil {
		return ""
	}
	if len(entry.Downloads) > 0 {
		if _, art, err := SelectPlatformArtifact(entry.Downloads); err == nil {
			return strings.ToLower(strings.TrimSpace(art.SHA256))
		}
	}
	return strings.ToLower(strings.TrimSpace(entry.SHA256))
}

func (m *Manager) installCatalogEntry(ctx context.Context, id string, entry *CatalogEntry) (InstalledRow, error) {
	if entry.Builtin && entry.Repository == "" && entry.DownloadURL == "" && len(entry.Downloads) == 0 {
		row := manifestRow(DefaultBuiltinManifest(entry.ID), true, m.isInstalledLocked(entry.ID))
		return row, nil
	}
	if !catalogCompatible(*entry, m.network) {
		return InstalledRow{}, fmt.Errorf("extension %q not supported on network %q", id, m.network)
	}
	if err := catalogVersionOK(*entry); err != nil {
		return InstalledRow{}, err
	}
	if len(entry.Downloads) > 0 {
		plat, art, err := SelectPlatformArtifact(entry.Downloads)
		if err != nil {
			return InstalledRow{}, err
		}
		row, err := m.InstallFromURL(ctx, art.DownloadURL, art.SHA256)
		if err == nil {
			return row, nil
		}
		if repo := strings.TrimSpace(entry.Repository); repo != "" && isDownloadHTTPError(err) {
			row, repoErr := m.InstallFromRepository(ctx, repo)
			if repoErr == nil {
				return row, nil
			}
			return InstalledRow{}, fmt.Errorf("install %s (%s): %w (github source fallback: %v)", id, plat, err, repoErr)
		}
		return InstalledRow{}, fmt.Errorf("install %s (%s): %w", id, plat, err)
	}
	if entry.DownloadURL != "" {
		row, err := m.InstallFromURL(ctx, entry.DownloadURL, entry.SHA256)
		if err == nil {
			return row, nil
		}
		if repo := strings.TrimSpace(entry.Repository); repo != "" && isDownloadHTTPError(err) {
			row, repoErr := m.InstallFromRepository(ctx, repo)
			if repoErr == nil {
				return row, nil
			}
			return InstalledRow{}, fmt.Errorf("install %s: %w (github source fallback: %v)", id, err, repoErr)
		}
		return InstalledRow{}, err
	}
	if strings.TrimSpace(entry.Repository) != "" {
		return m.InstallFromRepository(ctx, entry.Repository)
	}
	return InstalledRow{}, fmt.Errorf("catalog entry %q has no downloads, download_url, or repository", id)
}

func isDownloadHTTPError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "download http") || strings.Contains(msg, "github archive:")
}

func DefaultBuiltinManifest(id string) Manifest {
	return Manifest{ID: id, Name: id, Version: "0.0.0", Entry: Entry{Type: EntryBuiltin, Module: id}}
}

func (m *Manager) downloadToTemp(ctx context.Context, url string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{
		Timeout:   installHTTPTimeout,
		Transport: m.httpTransport,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			if !strings.EqualFold(r.URL.Scheme, "https") {
				return fmt.Errorf("refusing non-https redirect to %s", r.URL.Redacted())
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(m.rootDir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(m.rootDir, "dl-*.zip")
	if err != nil {
		return "", err
	}
	path := f.Name()
	n, err := io.Copy(f, io.LimitReader(resp.Body, installMaxBytes+1))
	_ = f.Close()
	if err != nil {
		os.Remove(path)
		return "", err
	}
	if n > installMaxBytes {
		os.Remove(path)
		return "", fmt.Errorf("download exceeds size limit")
	}
	return path, nil
}

// ErrSHA256Mismatch reports a package whose bytes do not match the expected hash.
var ErrSHA256Mismatch = errors.New("sha256 mismatch")

// VerifyFileSHA256 checks a downloaded or operator-supplied package before it is unpacked.
func VerifyFileSHA256(path, want string) error {
	return verifyFileSHA256(path, want)
}

func verifyFileSHA256(path, want string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	got := hex.EncodeToString(sum[:])
	want = strings.ToLower(strings.TrimSpace(want))
	if got != want {
		return fmt.Errorf("%w (got %s, expected %s)", ErrSHA256Mismatch, got, want)
	}
	return nil
}

// Uninstall removes a non-builtin extension from disk.
func (m *Manager) Uninstall(id string, removeData bool) error {
	if m == nil {
		return fmt.Errorf("extensions unwired")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("empty extension id")
	}
	if !ValidID(id) {
		return fmt.Errorf("invalid extension id %q", id)
	}

	m.mu.Lock()
	ext := m.active[id]
	delete(m.active, id)
	delete(m.activeManifest, id)
	delete(m.enabled, id)
	root := m.rootDir
	_ = m.saveStateLocked()
	m.mu.Unlock()

	if ext != nil {
		_ = ext.OnDisable()
	}

	dir := filepath.Join(root, id)
	man, _ := LoadManifest(dir)
	forceKillExtensionBinary(dir, man.Entry.Binary)
	killStaleSubprocess(filepath.Join(dir, "data"))

	if removeData {
		_ = RemoveSandboxProfile(dir)
		return removePathRetry(dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, ent := range entries {
		if ent.Name() == "data" {
			continue
		}
		if err := removePathRetry(filepath.Join(dir, ent.Name())); err != nil {
			return err
		}
	}
	return nil
}
