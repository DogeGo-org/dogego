// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

// Package extconf saves an extension's data/config.json without dropping the
// node connection the user configured in that same file.
package extconf

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// NodeKeys are written by the user (or by --standalone) into data/config.json.
// DogeGo reads them to export DOGEGO_RPC_URL, DOGEGO_RPC_USER, DOGEGO_RPC_PASS
// and DOGEGO_ZMQ_URL to that one extension.
var NodeKeys = []string{"rpc_url", "rpc_user", "rpc_pass", "zmq_url"}

// Save writes cfg as JSON to path. Node connection keys already in the file
// are carried over when cfg has no field of that name.
func Save(path string, cfg interface{}) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	out := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if old, err := os.ReadFile(path); err == nil {
		prev := map[string]json.RawMessage{}
		if json.Unmarshal(old, &prev) == nil {
			for _, k := range NodeKeys {
				if v, ok := prev[k]; ok {
					if _, mine := out[k]; !mine {
						out[k] = v
					}
				}
			}
		}
	}
	body, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(body, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
