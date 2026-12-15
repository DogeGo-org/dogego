// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	zmq4 "github.com/go-zeromq/zmq4"
)

// StandaloneOptions describes one extension run outside DogeGo.
// The extension process still sits inside the OS directory fence. This
// launcher stays outside it, talks JSON-RPC to the node the user configured,
// and answers the extension over the same stdin/stdout protocol DogeGo uses.
type StandaloneOptions struct {
	// ExtDir is the fenced folder. DataDir must be inside it (or equal to it).
	ExtDir  string
	DataDir string
	// Binary is the extension program. Args are passed to it unchanged.
	Binary string
	Args   []string
	// RPCURL, RPCUser, RPCPass, ZMQURL come from the user (flags or data/config.json).
	RPCURL  string
	RPCUser string
	RPCPass string
	ZMQURL  string
	// FromHeight is the first block to hand to the extension on a first run.
	// A negative value starts at the node's current tip. Later runs resume
	// from data/standalone_state.json.
	FromHeight int64
	// PollInterval is how often the tip is checked when no ZMQ notice arrives.
	PollInterval time.Duration
	// Stderr receives extension log lines. Defaults to os.Stderr.
	Stderr io.Writer
	// Env is added to the clean environment of the extension process.
	Env []string
}

const (
	standaloneStateFile = "standalone_state.json"
	standaloneKeepTips  = 144
	standaloneMaxBody   = 64 << 20
)

// rpcChainHost implements Host with JSON-RPC calls to a Dogecoin node.
type rpcChainHost struct {
	url     string
	user    string
	pass    string
	client  *http.Client
	dataDir string
	logw    io.Writer
	nextID  atomic.Uint64

	netMu   sync.Mutex
	network string
}

func newRPCChainHost(opt StandaloneOptions) *rpcChainHost {
	w := opt.Stderr
	if w == nil {
		w = os.Stderr
	}
	return &rpcChainHost{
		url:     strings.TrimSpace(opt.RPCURL),
		user:    opt.RPCUser,
		pass:    opt.RPCPass,
		client:  &http.Client{Timeout: 60 * time.Second},
		dataDir: opt.DataDir,
		logw:    w,
	}
}

func (h *rpcChainHost) rpc(method string, params ...interface{}) (json.RawMessage, error) {
	if params == nil {
		params = []interface{}{}
	}
	body, err := json.Marshal(map[string]interface{}{
		"jsonrpc": "1.0",
		"id":      h.nextID.Add(1),
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if h.user != "" || h.pass != "" {
		req.SetBasicAuth(h.user, h.pass)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: node not reachable: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%s: the node refused the RPC user or password (HTTP %d)", method, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, standaloneMaxBody))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%s: HTTP %d, reply is not JSON-RPC", method, resp.StatusCode)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("%s: %s (code %d)", method, out.Error.Message, out.Error.Code)
	}
	return out.Result, nil
}

func (h *rpcChainHost) Network() string {
	h.netMu.Lock()
	defer h.netMu.Unlock()
	if h.network != "" {
		return h.network
	}
	raw, err := h.rpc("getblockchaininfo")
	if err != nil {
		return ""
	}
	var info struct {
		Chain string `json:"chain"`
	}
	if json.Unmarshal(raw, &info) != nil {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(info.Chain)) {
	case "main", "mainnet":
		h.network = "mainnet"
	case "test", "testnet":
		h.network = "testnet"
	default:
		h.network = strings.ToLower(strings.TrimSpace(info.Chain))
	}
	return h.network
}

func (h *rpcChainHost) TipHeight() (int64, error) {
	raw, err := h.rpc("getblockcount")
	if err != nil {
		return -1, err
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err != nil {
		return -1, fmt.Errorf("getblockcount: %w", err)
	}
	return n, nil
}

func (h *rpcChainHost) BlockHashAtHeight(height int64) (string, error) {
	raw, err := h.rpc("getblockhash", height)
	if err != nil {
		return "", err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("getblockhash: %w", err)
	}
	return s, nil
}

func (h *rpcChainHost) GetRawBlockByHeight(height int64) ([]byte, error) {
	hash, err := h.BlockHashAtHeight(height)
	if err != nil {
		return nil, err
	}
	raw, err := h.rpc("getblock", hash, false)
	if err != nil {
		return nil, err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("getblock: node did not return the raw block")
	}
	block, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil || len(block) < 80 {
		return nil, fmt.Errorf("getblock: node returned a block that is not valid hex")
	}
	return block, nil
}

func (h *rpcChainHost) LookupTxHex(txid string) (string, int64, bool) {
	raw, err := h.rpc("getrawtransaction", strings.TrimSpace(txid), true)
	if err != nil {
		return "", 0, false
	}
	var tx struct {
		Hex       string `json:"hex"`
		BlockHash string `json:"blockhash"`
	}
	if json.Unmarshal(raw, &tx) != nil || tx.Hex == "" || tx.BlockHash == "" {
		// Not confirmed yet, same answer the node-side index gives.
		return "", 0, false
	}
	hdrRaw, err := h.rpc("getblockheader", tx.BlockHash)
	if err != nil {
		return "", 0, false
	}
	var hdr struct {
		Height int64 `json:"height"`
	}
	if json.Unmarshal(hdrRaw, &hdr) != nil {
		return "", 0, false
	}
	return tx.Hex, hdr.Height, true
}

func (h *rpcChainHost) ConfirmedTxInBlock(blockHash, txid string) (uint32, bool) {
	raw, err := h.rpc("getblock", strings.TrimSpace(blockHash), true)
	if err != nil {
		return 0, false
	}
	var blk struct {
		Tx []string `json:"tx"`
	}
	if json.Unmarshal(raw, &blk) != nil {
		return 0, false
	}
	want := strings.ToLower(strings.TrimSpace(txid))
	for i, id := range blk.Tx {
		if strings.ToLower(id) == want {
			return uint32(i), true
		}
	}
	return 0, false
}

func (h *rpcChainHost) DataDir() string                         { return h.dataDir }
func (h *rpcChainHost) ExtensionDataDir(string) (string, error) { return h.dataDir, nil }
func (h *rpcChainHost) Log(line string)                         { fmt.Fprintln(h.logw, line) }

type standaloneTip struct {
	Height int64  `json:"height"`
	Hash   string `json:"hash"`
}

type standaloneState struct {
	Tips []standaloneTip `json:"tips"`
}

func loadStandaloneState(dataDir string) standaloneState {
	var st standaloneState
	raw, err := os.ReadFile(filepath.Join(dataDir, standaloneStateFile))
	if err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	return st
}

func saveStandaloneState(dataDir string, st standaloneState) {
	if len(st.Tips) > standaloneKeepTips {
		st.Tips = st.Tips[len(st.Tips)-standaloneKeepTips:]
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return
	}
	path := filepath.Join(dataDir, standaloneStateFile)
	tmp := path + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, path)
	}
}

// standaloneManifest loads dogego.extension.json from beside the program or
// from the fenced folder. Without one, the extension gets chain reads only.
func standaloneManifest(opt StandaloneOptions) Manifest {
	for _, dir := range []string{filepath.Dir(opt.Binary), opt.ExtDir, filepath.Dir(opt.ExtDir)} {
		if m, err := LoadManifest(dir); err == nil && m.ID != "" {
			return m
		}
	}
	id := strings.TrimSuffix(strings.ToLower(filepath.Base(opt.Binary)), ".exe")
	return Manifest{
		ID:          "standalone." + id,
		Name:        id,
		Permissions: []string{"chain_read", "rpc:read", "chain_index", "datadir_write"},
		Entry:       Entry{Type: EntrySubprocess, Binary: filepath.Base(opt.Binary)},
	}
}

// RunStandalone starts the extension inside the directory fence and feeds it
// blocks from the configured node until ctx ends or the extension exits.
func RunStandalone(ctx context.Context, opt StandaloneOptions) error {
	if strings.TrimSpace(opt.RPCURL) == "" {
		return fmt.Errorf("standalone needs --rpc-url (or rpc_url in %s)", filepath.Join(opt.DataDir, "config.json"))
	}
	if opt.PollInterval <= 0 {
		opt.PollInterval = 5 * time.Second
	}
	host := newRPCChainHost(opt)
	network := host.Network()
	if network == "" {
		if _, err := host.rpc("getblockchaininfo"); err != nil {
			return err
		}
		return fmt.Errorf("the node did not report which chain it is on")
	}
	man := standaloneManifest(opt)

	cmd, err := SandboxCommand(opt.ExtDir, opt.DataDir, opt.Binary, opt.Args...)
	if err != nil {
		return err
	}
	cmd.Env = append(cmd.Env,
		"DOGEGO_EXT_ID="+man.ID,
		"DOGEGO_NETWORK="+network,
		"DOGEGO_EXT_STANDALONE=1",
	)
	cmd.Env = append(cmd.Env, opt.Env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = host.logw
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("extension start: %w", err)
	}
	exited := make(chan error, 1)
	bridge := newSubprocessBridge(stdin, bufio.NewReaderSize(stdout, 64*1024), host, man)
	go func() {
		// Process.Wait leaves the stdout pipe open, so replies already
		// written by the extension are still read.
		state, err := cmd.Process.Wait()
		if err == nil && state != nil && !state.Success() {
			err = fmt.Errorf("%s", state.String())
		}
		exited <- err
	}()
	stop := func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _, _ = bridge.Call("dogego_on_disable", nil)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-exited:
		case <-time.After(3 * time.Second):
		}
	}

	init := map[string]interface{}{
		"protocol":   subprocessRPCVersion,
		"network":    network,
		"data_dir":   opt.DataDir,
		"standalone": true,
	}
	if _, _, err := bridge.Call("dogego_on_enable", []interface{}{init}); err != nil {
		stop()
		return fmt.Errorf("extension enable: %w", err)
	}
	host.Log(fmt.Sprintf("standalone %s ready on %s, data in %s", man.ID, network, opt.DataDir))

	wake := make(chan struct{}, 1)
	if z := strings.TrimSpace(opt.ZMQURL); z != "" {
		go standaloneZMQWake(ctx, z, wake, host.Log)
	}
	indexes := man.HasPermission("chain_index")
	for _, c := range man.Capabilities {
		if c == "indexer" {
			indexes = true
		}
	}
	st := loadStandaloneState(opt.DataDir)
	ticker := time.NewTicker(opt.PollInterval)
	defer ticker.Stop()
	for {
		if indexes {
			if err := standaloneAdvance(ctx, host, bridge, opt, &st); err != nil {
				host.Log("standalone: " + err.Error())
			}
		}
		select {
		case <-ctx.Done():
			stop()
			return nil
		case err := <-exited:
			bridge.Close()
			if err != nil {
				return fmt.Errorf("extension exited: %w", err)
			}
			return nil
		case <-ticker.C:
		case <-wake:
		}
	}
}

// standaloneAdvance hands every block between the last delivered tip and the
// node tip to the extension, in order. A changed hash at a delivered height
// is reported as a disconnect first, so a reorg is replayed the same way
// DogeGo replays it for a managed extension.
func standaloneAdvance(ctx context.Context, host *rpcChainHost, bridge *subprocessBridge, opt StandaloneOptions, st *standaloneState) error {
	tip, err := host.TipHeight()
	if err != nil {
		return err
	}
	for len(st.Tips) > 0 {
		last := st.Tips[len(st.Tips)-1]
		if last.Height <= tip {
			hash, err := host.BlockHashAtHeight(last.Height)
			if err != nil {
				return err
			}
			if strings.EqualFold(hash, last.Hash) {
				break
			}
		}
		// An extension without a disconnect handler answers with an error.
		// DogeGo carries on in that case, and so does this loop.
		if _, _, err := bridge.Call("dogego_block_disconnected", []interface{}{last.Height}); err != nil {
			host.Log(fmt.Sprintf("standalone: block %d disconnect: %v", last.Height, err))
		}
		st.Tips = st.Tips[:len(st.Tips)-1]
		saveStandaloneState(opt.DataDir, *st)
	}
	next := tip
	if len(st.Tips) > 0 {
		next = st.Tips[len(st.Tips)-1].Height + 1
	} else if opt.FromHeight >= 0 {
		next = opt.FromHeight
	}
	for h := next; h <= tip; h++ {
		if ctx.Err() != nil {
			return nil
		}
		hash, err := host.BlockHashAtHeight(h)
		if err != nil {
			return err
		}
		if _, _, err := bridge.Call("dogego_block_connected", []interface{}{h}); err != nil {
			if strings.Contains(err.Error(), "bridge closed") || strings.Contains(err.Error(), "subprocess write") {
				return err
			}
			host.Log(fmt.Sprintf("standalone: block %d: %v", h, err))
		}
		st.Tips = append(st.Tips, standaloneTip{Height: h, Hash: hash})
		if h == tip || h%50 == 0 {
			saveStandaloneState(opt.DataDir, *st)
		}
	}
	return nil
}

// standaloneZMQWake subscribes to hashblock and wakes the block loop early.
// The notice is only a hint. Block data always comes from JSON-RPC.
func standaloneZMQWake(ctx context.Context, endpoint string, wake chan<- struct{}, log func(string)) {
	if !strings.Contains(endpoint, "://") {
		endpoint = "tcp://" + endpoint
	}
	for ctx.Err() == nil {
		sub := zmq4.NewSub(ctx)
		err := sub.Dial(endpoint)
		if err == nil {
			err = sub.SetOption(zmq4.OptionSubscribe, "hashblock")
		}
		if err != nil {
			_ = sub.Close()
			log("standalone: zmq " + endpoint + ": " + err.Error() + " (polling instead)")
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
			continue
		}
		for {
			if _, err := sub.Recv(); err != nil {
				break
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		}
		_ = sub.Close()
	}
}
