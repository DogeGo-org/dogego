// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

// Package sdk is the small helper catalog extensions use to run standalone
// inside the same directory fence as a DogeGo-managed subprocess.
package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"

	"dogego/extensions"
)

// StandaloneFlags are the values read from the command line.
type StandaloneFlags struct {
	DataDir    string
	RPCURL     string
	RPCUser    string
	RPCPass    string
	ZMQURL     string
	FromHeight int64
	Rest       []string
}

// MaybeStandalone handles --standalone. It starts this same program again
// inside the OS directory fence around --data-dir, then stays outside as the
// launcher: it reads blocks from the configured node over JSON-RPC (with ZMQ
// as an optional wake-up) and hands them to the fenced process. The fenced
// copy sees DOGEGO_EXT_SANDBOXED=1 and returns from this call immediately.
func MaybeStandalone() {
	if len(os.Args) > 1 && os.Args[1] == "ext-sandbox" {
		os.Exit(extensions.RunExtSandbox(os.Args[2:]))
	}
	if os.Getenv("DOGEGO_EXT_SANDBOXED") == "1" || !hasStandalone(os.Args[1:]) {
		return
	}
	f := ParseStandalone(os.Args[1:])
	if f.DataDir == "" {
		f.DataDir = filepath.Join(filepath.Dir(mustExe()), "data")
	}
	dataDir, err := filepath.Abs(f.DataDir)
	if err != nil {
		fail(err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "tmp"), 0o755); err != nil {
		fail(err)
	}
	if err := writeStandaloneConfig(dataDir, f.RPCURL, f.RPCUser, f.RPCPass, f.ZMQURL); err != nil {
		fail(err)
	}
	cfg := readStandaloneConfig(dataDir)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	err = extensions.RunStandalone(ctx, extensions.StandaloneOptions{
		ExtDir:     dataDir,
		DataDir:    dataDir,
		Binary:     mustExe(),
		Args:       append([]string{"--data-dir", dataDir}, f.Rest...),
		RPCURL:     cfg["rpc_url"],
		RPCUser:    cfg["rpc_user"],
		RPCPass:    cfg["rpc_pass"],
		ZMQURL:     cfg["zmq_url"],
		FromHeight: f.FromHeight,
	})
	if err != nil {
		fail(err)
	}
	os.Exit(0)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "standalone:", err)
	os.Exit(2)
}

func mustExe() string {
	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	return self
}

func hasStandalone(args []string) bool {
	for _, a := range args {
		if a == "--standalone" {
			return true
		}
	}
	return false
}

// ParseStandalone reads --data-dir, --rpc-url, --rpc-user, --rpc-pass,
// --zmq-url and --from-height. Anything else is passed to the extension.
func ParseStandalone(args []string) StandaloneFlags {
	f := StandaloneFlags{FromHeight: -1}
	for i := 0; i < len(args); i++ {
		take := func() string {
			if i+1 >= len(args) {
				return ""
			}
			i++
			return args[i]
		}
		switch args[i] {
		case "--standalone":
		case "--data-dir":
			f.DataDir = take()
		case "--rpc-url":
			f.RPCURL = take()
		case "--rpc-user":
			f.RPCUser = take()
		case "--rpc-pass":
			f.RPCPass = take()
		case "--zmq-url":
			f.ZMQURL = take()
		case "--from-height":
			if n, err := strconv.ParseInt(take(), 10, 64); err == nil && n >= 0 {
				f.FromHeight = n
			}
		default:
			f.Rest = append(f.Rest, args[i])
		}
	}
	return f
}

func readStandaloneConfig(dataDir string) map[string]string {
	cfg := map[string]string{}
	if raw, err := os.ReadFile(filepath.Join(dataDir, "config.json")); err == nil {
		var any map[string]interface{}
		if json.Unmarshal(raw, &any) == nil {
			for k, v := range any {
				if s, ok := v.(string); ok {
					cfg[k] = s
				}
			}
		}
	}
	return cfg
}

// writeStandaloneConfig stores the connection the user typed in
// data/config.json so a later start needs only --standalone --data-dir.
// Keys already in the file that are not RPC settings are kept.
func writeStandaloneConfig(dataDir, rpcURL, rpcUser, rpcPass, zmqURL string) error {
	if rpcURL == "" && rpcUser == "" && rpcPass == "" && zmqURL == "" {
		return nil
	}
	cfg := map[string]interface{}{}
	path := filepath.Join(dataDir, "config.json")
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	set := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			cfg[k] = v
		}
	}
	set("rpc_url", rpcURL)
	set("rpc_user", rpcUser)
	set("rpc_pass", rpcPass)
	set("zmq_url", zmqURL)
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}
