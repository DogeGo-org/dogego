// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// sandboxedExtDir is a fresh extension folder for a test. The path is
// resolved because macOS temp folders sit behind a symlink.
func sandboxedExtDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	t.Cleanup(func() { _ = RemoveSandboxProfile(dir) })
	return dir
}

func skipWithoutLandlock(t *testing.T, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), "landlock unavailable") {
		t.Skip("this kernel has no Landlock, so DogeGo refuses to start extensions here")
	}
}

func TestSubprocessExtensionPing(t *testing.T) {
	bin := buildHelloTestBinary(t)
	dir := sandboxedExtDir(t)
	man := Manifest{
		ID: "test.hello", Name: "test", Version: "0.0.1",
		Permissions: []string{"rpc_register", "datadir_write"},
		Entry:       Entry{Type: EntrySubprocess, Binary: filepath.Base(bin)},
		RPC: []RPCMethod{
			{Name: "info", Help: "info"},
			{Name: "ping", Help: "ping"},
		},
	}
	// copy binary into ext dir with expected name
	dest := filepath.Join(dir, filepath.Base(bin))
	raw, _ := os.ReadFile(bin)
	if err := os.WriteFile(dest, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	ext, err := NewSubprocessExtension(dir, man)
	if err != nil {
		t.Fatal(err)
	}
	host := &testHost{dir: dir, id: man.ID}
	if err := ext.OnEnable(context.Background(), host); err != nil {
		skipWithoutLandlock(t, err)
		t.Fatal(err)
	}
	defer ext.OnDisable()
	out, err := ext.HandleRPC("ping", nil, host)
	if err != nil {
		t.Fatal(err)
	}
	if out != "pong" {
		t.Fatalf("ping %#v", out)
	}
}

func TestSubprocessExtensionHelloWorld(t *testing.T) {
	bin := buildHelloTestBinary(t)
	dir := sandboxedExtDir(t)
	man := Manifest{
		ID: "test.hello", Name: "test", Version: "0.2.0",
		Permissions: []string{"rpc_register", "datadir_write", "ui_panel", "chain_read"},
		Entry:       Entry{Type: EntrySubprocess, Binary: filepath.Base(bin)},
		RPC: []RPCMethod{
			{Name: "info", Help: "info"},
			{Name: "ping", Help: "ping"},
			{Name: "chain_tip", Help: "chain tip"},
		},
	}
	dest := filepath.Join(dir, filepath.Base(bin))
	raw, _ := os.ReadFile(bin)
	if err := os.WriteFile(dest, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	ext, err := NewSubprocessExtension(dir, man)
	if err != nil {
		t.Fatal(err)
	}
	host := &testHost{dir: dir, id: man.ID, tip: 12345}
	if err := ext.OnEnable(context.Background(), host); err != nil {
		skipWithoutLandlock(t, err)
		t.Fatal(err)
	}
	defer ext.OnDisable()

	out, err := ext.HandleRPC("ping", nil, host)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(out) != "pong" {
		t.Fatalf("ping %#v", out)
	}

	info, err := ext.HandleRPC("info", nil, host)
	if err != nil {
		t.Fatal(err)
	}
	im, ok := info.(map[string]interface{})
	if !ok || im["ui"] == nil {
		t.Fatalf("info missing ui %#v", info)
	}

	tip, err := ext.HandleRPC("chain_tip", nil, host)
	if err != nil {
		t.Fatal(err)
	}
	tm, ok := tip.(map[string]interface{})
	if !ok || tm["tip_height"] != float64(12345) && tm["tip_height"] != int64(12345) {
		t.Fatalf("chain_tip %#v", tip)
	}
}

func buildHelloTestBinary(t *testing.T) string {
	t.Helper()
	if _, err := os.Stat(filepath.Join("catalog", "example-go", "hello", "main.go")); err != nil {
		t.Fatalf("hello example source missing: %v", err)
	}
	out := filepath.Join(t.TempDir(), "hello-ext")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, "./catalog/example-go/hello")
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "CGO_ENABLED=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "CGO_ENABLED=0")
	if out2, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build hello: %v %s", err, out2)
	}
	return out
}

type testHost struct {
	dir string
	id  string
	tip int64
}

func (h *testHost) Network() string                                  { return "testnet" }
func (h *testHost) TipHeight() (int64, error)                        { return h.tip, nil }
func (h *testHost) GetRawBlockByHeight(int64) ([]byte, error)        { return nil, nil }
func (h *testHost) LookupTxHex(string) (string, int64, bool)         { return "", 0, false }
func (h *testHost) BlockHashAtHeight(int64) (string, error)          { return "", nil }
func (h *testHost) ConfirmedTxInBlock(string, string) (uint32, bool) { return 0, false }
func (h *testHost) DataDir() string                                  { return h.dir }
func (h *testHost) ExtensionDataDir(id string) (string, error)       { return filepath.Join(h.dir, id), nil }
func (h *testHost) Log(string)                                       {}
