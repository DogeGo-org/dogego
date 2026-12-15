// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	inner := len(os.Args) < 2 || os.Args[1] != "ext-sandbox"
	if os.Getenv("DOGEGO_SANDBOX_CHILD") == "1" && inner {
		os.Exit(sandboxChildProbe())
	}
	if os.Getenv("DOGEGO_SANDBOX_CHILD") == "indexer" && inner {
		os.Exit(indexerChildProbe())
	}
	if len(os.Args) > 1 && os.Args[1] == "ext-sandbox" {
		os.Exit(RunExtSandbox(os.Args[2:]))
	}
	os.Exit(m.Run())
}

func sandboxChildProbe() int {
	extDir := os.Getenv("DOGEGO_EXT_DIR")
	dataDir := os.Getenv("DOGEGO_EXT_DATA_DIR")
	_ = os.WriteFile("result.txt", []byte("alive"), 0o644)
	if extDir == "" || dataDir == "" {
		fmt.Fprintln(os.Stderr, "sandbox child missing directories")
		return 2
	}
	outside := filepath.Join(extDir, "..", "outside_test.txt")
	if err := os.WriteFile(outside, []byte("nope"), 0o644); err == nil {
		fmt.Fprintln(os.Stderr, "outside write succeeded")
		return 1
	}
	if _, err := os.ReadFile(outside); err == nil {
		fmt.Fprintln(os.Stderr, "outside read succeeded")
		return 1
	}
	if err := os.Symlink(outside, filepath.Join(dataDir, "escape.link")); err == nil {
		fmt.Fprintln(os.Stderr, "symlink create succeeded")
		return 1
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if _, err := os.ReadDir(home); err == nil {
			fmt.Fprintln(os.Stderr, "home directory listing succeeded")
			return 1
		}
	}
	// Temp files must land inside the fence, never in the host temp folder.
	tmp, err := os.CreateTemp("", "probe-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "temp file inside the fence failed:", err)
		return 1
	}
	tmpName := tmp.Name()
	tmp.Close()
	if rel, err := filepath.Rel(extDir, tmpName); err != nil || strings.HasPrefix(rel, "..") {
		fmt.Fprintln(os.Stderr, "temp file left the fence:", tmpName)
		return 1
	}
	if err := os.WriteFile(filepath.Join(dataDir, "ok.txt"), []byte("ok"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "inside write failed:", err)
		return 1
	}
	return 0
}

// sandboxTestDirs returns a fresh extension folder and its data folder.
// The path is resolved first: macOS temp folders sit behind a symlink.
func sandboxTestDirs(t *testing.T) (root, extDir, dataDir string) {
	t.Helper()
	root = t.TempDir()
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	extDir = filepath.Join(root, "ext")
	dataDir = filepath.Join(extDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveSandboxProfile(extDir) })
	return root, extDir, dataDir
}

// indexerChildProbe is a test-only extension. It speaks the subprocess
// protocol, asks the host for the hash of every block it is told about, and
// appends "height hash" to data/index.txt. It runs inside the fence.
func indexerChildProbe() int {
	type line struct {
		ID       uint64            `json:"id"`
		HostResp uint64            `json:"host_resp"`
		Method   string            `json:"method"`
		Params   []json.RawMessage `json:"params"`
		Result   json.RawMessage   `json:"result"`
		Error    string            `json:"error"`
	}
	reply := func(id uint64, result interface{}, errText string) {
		out := map[string]interface{}{"id": id}
		if errText != "" {
			out["error"] = errText
		} else {
			out["result"] = result
		}
		raw, _ := json.Marshal(out)
		fmt.Println(string(raw))
	}
	var pendingID uint64
	var pendingHeight int64
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		var msg line
		if json.Unmarshal(sc.Bytes(), &msg) != nil {
			continue
		}
		switch {
		case msg.HostResp != 0:
			var hash string
			_ = json.Unmarshal(msg.Result, &hash)
			if msg.Error != "" || hash == "" {
				reply(pendingID, nil, "host did not return a block hash: "+msg.Error)
				continue
			}
			f, err := os.OpenFile("index.txt", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				reply(pendingID, nil, err.Error())
				continue
			}
			fmt.Fprintf(f, "%d %s\n", pendingHeight, hash)
			f.Close()
			if os.WriteFile(filepath.Join("..", "..", "outside_test.txt"), []byte("nope"), 0o644) == nil {
				reply(pendingID, nil, "outside write succeeded")
				continue
			}
			reply(pendingID, map[string]bool{"indexed": true}, "")
		case msg.Method == "dogego_on_enable":
			reply(msg.ID, map[string]string{"status": "ready"}, "")
		case msg.Method == "dogego_on_disable":
			reply(msg.ID, map[string]string{"status": "bye"}, "")
			return 0
		case msg.Method == "dogego_block_connected":
			pendingID = msg.ID
			pendingHeight = 0
			if len(msg.Params) > 0 {
				_ = json.Unmarshal(msg.Params[0], &pendingHeight)
			}
			raw, _ := json.Marshal(map[string]interface{}{"host_call": 1, "method": "block_hash_at_height", "params": []int64{pendingHeight}})
			fmt.Println(string(raw))
		default:
			reply(msg.ID, nil, "unknown method "+msg.Method)
		}
	}
	return 0
}

// copyTestBinary puts this test program inside extDir so it can be started
// as the extension process.
func copyTestBinary(t *testing.T, extDir string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(extDir, "sandbox-probe.exe")
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	outFile, err := os.OpenFile(probe, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(outFile, in); err != nil {
		outFile.Close()
		t.Fatal(err)
	}
	if err := outFile.Close(); err != nil {
		t.Fatal(err)
	}
	return probe
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// testOnlyBlockHash is a test-only stand-in for a block hash. It is never
// stored as chain data. It only lets the test tell heights apart.
func testOnlyBlockHash(height int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("test-only block %d", height)))
	return hex.EncodeToString(sum[:])
}

// testOnlyNodeRPC is a test-only JSON-RPC endpoint that answers the three
// calls the standalone launcher makes while handing blocks to an extension.
func testOnlyNodeRPC(t *testing.T, tip int64, user, pass string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != user || p != pass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			ID     json.RawMessage   `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result interface{}
		switch req.Method {
		case "getblockchaininfo":
			result = map[string]interface{}{"chain": "test", "blocks": tip}
		case "getblockcount":
			result = tip
		case "getblockhash":
			var h int64
			if len(req.Params) > 0 {
				_ = json.Unmarshal(req.Params[0], &h)
			}
			result = testOnlyBlockHash(h)
		default:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"id": req.ID, "error": map[string]interface{}{"code": -32601, "message": "Method not found"}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"id": req.ID, "result": result, "error": nil})
	}))
}

// TestStandaloneIndexesThroughFence runs an extension standalone. The
// launcher reads blocks over JSON-RPC with the configured user and password.
// The extension sits inside the fence, writes its index into data/, and
// still cannot write beside its folder.
func TestStandaloneIndexesThroughFence(t *testing.T) {
	root, extDir, dataDir := sandboxTestDirs(t)
	if err := os.WriteFile(filepath.Join(root, "outside_test.txt"), []byte("host"), 0o644); err != nil {
		t.Fatal(err)
	}
	probe := copyTestBinary(t, extDir)
	srv := testOnlyNodeRPC(t, 3, "indexer", "test-only-pass")
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logs := &lockedBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- RunStandalone(ctx, StandaloneOptions{
			ExtDir:       extDir,
			DataDir:      dataDir,
			Binary:       probe,
			RPCURL:       srv.URL,
			RPCUser:      "indexer",
			RPCPass:      "test-only-pass",
			FromHeight:   1,
			PollInterval: 200 * time.Millisecond,
			Stderr:       logs,
			Env:          []string{"DOGEGO_SANDBOX_CHILD=indexer"},
		})
	}()
	want := fmt.Sprintf("1 %s\n2 %s\n3 %s\n", testOnlyBlockHash(1), testOnlyBlockHash(2), testOnlyBlockHash(3))
	deadline := time.Now().Add(40 * time.Second)
	var got []byte
	for time.Now().Before(deadline) {
		got, _ = os.ReadFile(filepath.Join(dataDir, "index.txt"))
		if string(got) == want {
			break
		}
		select {
		case err := <-done:
			if err != nil && strings.Contains(err.Error()+logs.String(), "landlock unavailable") {
				t.Skip("this kernel has no Landlock, so DogeGo refuses to start extensions here")
			}
			t.Fatalf("standalone stopped early: %v\n%s", err, logs.String())
		case <-time.After(100 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("standalone launcher did not stop")
	}
	if string(got) != want {
		t.Fatalf("index inside data/ = %q, want %q\n%s", got, want, logs.String())
	}
	outside, err := os.ReadFile(filepath.Join(root, "outside_test.txt"))
	if err != nil || string(outside) != "host" {
		t.Fatalf("outside_test.txt was changed from inside the fence: %v %q", err, outside)
	}
	if strings.Contains(logs.String(), "outside write succeeded") {
		t.Fatalf("extension wrote outside its folder:\n%s", logs.String())
	}
}

func TestSandboxBlocksOutsideWrite(t *testing.T) {
	root, extDir, dataDir := sandboxTestDirs(t)
	// A host file the extension must not be able to read.
	if err := os.WriteFile(filepath.Join(root, "outside_test.txt"), []byte("host"), 0o644); err != nil {
		t.Fatal(err)
	}
	probe := copyTestBinary(t, extDir)
	cmd, err := SandboxCommand(extDir, dataDir, probe)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(cmd.Env, "DOGEGO_SANDBOX_CHILD=1")
	done := make(chan error, 1)
	go func() {
		out, err := cmd.CombinedOutput()
		if err != nil {
			err = fmt.Errorf("%w\n%s", err, out)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			if strings.Contains(err.Error(), "landlock unavailable") {
				t.Skip("this kernel has no Landlock, so DogeGo refuses to start extensions here: " + err.Error())
			}
			marker, _ := os.ReadFile(filepath.Join(dataDir, "result.txt"))
			t.Fatalf("sandbox probe failed: %v (marker %q)", err, marker)
		}
	case <-time.After(30 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		marker, _ := os.ReadFile(filepath.Join(dataDir, "result.txt"))
		t.Fatalf("sandbox probe timed out (marker %q)", marker)
	}
	ok, err := os.ReadFile(filepath.Join(dataDir, "ok.txt"))
	if err != nil || string(ok) != "ok" {
		t.Fatalf("inside write missing: %v %q", err, ok)
	}
	outside, err := os.ReadFile(filepath.Join(root, "outside_test.txt"))
	if err != nil || string(outside) != "host" {
		t.Fatalf("outside_test.txt was changed from inside the fence: %v %q", err, outside)
	}
}

func TestSafeJoinRejectsEscape(t *testing.T) {
	root := t.TempDir()
	if _, err := SafeJoin(root, "../outside_test.txt"); err == nil {
		t.Fatal("SafeJoin accepted ../outside_test.txt")
	}
	got, err := SafeJoin(root, "data/ok.txt")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "ok.txt" {
		t.Fatalf("got %s", got)
	}
}

func TestAllowedScopedRPC(t *testing.T) {
	read := Manifest{Permissions: []string{"rpc:read"}}
	if !AllowedScopedRPC(read, "getblock") || AllowedScopedRPC(read, "sendrawtransaction") {
		t.Fatal("rpc:read scope")
	}
	broadcast := Manifest{Permissions: []string{"rpc:broadcast"}}
	if !AllowedScopedRPC(broadcast, "sendrawtransaction") || AllowedScopedRPC(broadcast, "getblock") {
		t.Fatal("rpc:broadcast scope")
	}
	if AllowedScopedRPC(Manifest{}, "getblock") {
		t.Fatal("empty manifest must not read")
	}
}
