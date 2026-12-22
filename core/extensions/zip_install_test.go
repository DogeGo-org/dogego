// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeTestExtensionZip(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ext.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	man := `{
  "manifest_version": 1,
  "id": "example.update",
  "name": "Update test",
  "version": "` + version + `",
  "entry": {"type": "wasm", "module": "example.update", "wasm": "ext.wasm"}
}`
	w, err := zw.Create("dogego.extension.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(man)); err != nil {
		t.Fatal(err)
	}
	w, err = zw.Create("ext.wasm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte{0x00, 0x61, 0x73, 0x6d}); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInstallZipUpdateKeepsData(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root, "testnet", nil)
	if _, err := m.InstallZip(writeTestExtensionZip(t, "0.0.1")); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, "extensions", "example.update", "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(data, "shop.txt")
	if err := os.WriteFile(keep, []byte("orders"), 0o644); err != nil {
		t.Fatal(err)
	}
	row, err := m.InstallZip(writeTestExtensionZip(t, "0.0.2"))
	if err != nil {
		t.Fatal(err)
	}
	if row.Version != "0.0.2" {
		t.Fatalf("version %q", row.Version)
	}
	got, err := os.ReadFile(keep)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "orders" {
		t.Fatalf("data %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "extensions", "preserve-example.update")); !os.IsNotExist(err) {
		t.Fatal("preserved data was left behind")
	}
}

func TestListIgnoresInstallTempDir(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root, "testnet", nil)
	if _, err := m.InstallZip(writeTestExtensionZip(t, "0.0.1")); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(root, "extensions", "install-leftover")
	if err := os.MkdirAll(temp, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "extensions", "example.update", "dogego.extension.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(temp, "dogego.extension.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	rows := m.List()
	n := 0
	for _, row := range rows {
		if row.ID == "example.update" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("listed %d copies of example.update", n)
	}
}
