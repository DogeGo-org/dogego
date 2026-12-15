// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// SandboxCommand starts binary inside the OS directory fence for extDir.
// The child cwd is dataDir. The environment is a clean allowlist.
func SandboxCommand(extDir, dataDir, binary string, args ...string) (*exec.Cmd, error) {
	extDir = filepath.Clean(extDir)
	dataDir = filepath.Clean(dataDir)
	if err := contained(extDir, dataDir); err != nil {
		return nil, fmt.Errorf("extension data dir: %w", err)
	}
	binary = filepath.Clean(binary)
	if binary == "" || strings.Contains(binary, "\x00") {
		return nil, fmt.Errorf("extension binary required")
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "tmp"), 0o755); err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("extension sandbox: %w", err)
	}
	argv := append([]string{"ext-sandbox", "--ext-dir", extDir, "--", binary}, args...)
	cmd := exec.Command(self, argv...)
	cmd.Dir = dataDir
	cmd.Env = extensionEnv(extDir, dataDir)
	return cmd, nil
}

// RunExtSandbox is the dogego ext-sandbox entry. It applies the OS fence
// for --ext-dir and then replaces itself with the command after --.
func RunExtSandbox(args []string) int {
	// dogego ext-sandbox --profile --ext-dir DIR prints the Windows
	// AppContainer name of that folder. An administrator needs it for the
	// one-time loopback exemption (see SUBPROCESS_PROTOCOL.md).
	if len(args) == 3 && args[0] == "--profile" && args[1] == "--ext-dir" {
		name := SandboxProfileName(filepath.Clean(args[2]))
		if name == "" {
			fmt.Println("this OS has no named sandbox profile")
			return 0
		}
		fmt.Println(name)
		return 0
	}
	extDir, argv, err := parseExtSandboxArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ext-sandbox:", err)
		return 2
	}
	if err := restrictThenExec(extDir, argv); err != nil {
		fmt.Fprintln(os.Stderr, "ext-sandbox:", err)
		return 2
	}
	return 0
}

func parseExtSandboxArgs(args []string) (extDir string, argv []string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--ext-dir":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("--ext-dir needs a path")
			}
			i++
			extDir = args[i]
		case "--":
			argv = append([]string{}, args[i+1:]...)
			if extDir == "" || len(argv) == 0 {
				return "", nil, fmt.Errorf("usage: ext-sandbox --ext-dir DIR -- binary [args]")
			}
			return filepath.Clean(extDir), argv, nil
		default:
			return "", nil, fmt.Errorf("unknown ext-sandbox arg %q", args[i])
		}
	}
	return "", nil, fmt.Errorf("usage: ext-sandbox --ext-dir DIR -- binary [args]")
}

// extensionEnv is the only environment a subprocess extension receives.
// Wallet paths, cookie paths, HOME, and USERPROFILE are not copied.
func extensionEnv(extDir, dataDir string) []string {
	tmp := filepath.Join(dataDir, "tmp")
	env := []string{
		"DOGEGO_EXT_SANDBOXED=1",
		"DOGEGO_EXT_DIR=" + extDir,
		"DOGEGO_EXT_DATA_DIR=" + dataDir,
		"DOGEGO_DATA_DIR=" + dataDir,
		"DOGEGO_EXT_RPC=1",
		"TMPDIR=" + tmp,
		"TMP=" + tmp,
		"TEMP=" + tmp,
	}
	if path := sandboxPATH(); path != "" {
		env = append(env, "PATH="+path)
	}
	if runtime.GOOS == "windows" {
		if v := os.Getenv("SystemRoot"); v != "" {
			env = append(env, "SystemRoot="+v)
		}
		if v := os.Getenv("WINDIR"); v != "" {
			env = append(env, "WINDIR="+v)
		}
	}
	env = append(env, extensionRPCEnv(dataDir)...)
	return env
}

func sandboxPATH() string {
	switch runtime.GOOS {
	case "windows":
		root := os.Getenv("SystemRoot")
		if root == "" {
			root = `C:\Windows`
		}
		return filepath.Join(root, "System32")
	default:
		return "/usr/bin:/bin"
	}
}

type extensionRPCConfig struct {
	RPCURL  string `json:"rpc_url"`
	RPCUser string `json:"rpc_user"`
	RPCPass string `json:"rpc_pass"`
	ZMQURL  string `json:"zmq_url"`
}

// extensionRPCEnv reads extensions/<id>/data/config.json. Credentials are
// exported only when that file sets them. The node cookie file is never read.
func extensionRPCEnv(dataDir string) []string {
	raw, err := os.ReadFile(filepath.Join(dataDir, "config.json"))
	if err != nil || len(raw) == 0 {
		return nil
	}
	var cfg extensionRPCConfig
	if json.Unmarshal(raw, &cfg) != nil {
		return nil
	}
	var out []string
	if v := strings.TrimSpace(cfg.RPCURL); v != "" {
		out = append(out, "DOGEGO_RPC_URL="+v)
	}
	if v := strings.TrimSpace(cfg.ZMQURL); v != "" {
		out = append(out, "DOGEGO_ZMQ_URL="+v)
	}
	if v := strings.TrimSpace(cfg.RPCUser); v != "" {
		out = append(out, "DOGEGO_RPC_USER="+v)
	}
	if cfg.RPCPass != "" {
		out = append(out, "DOGEGO_RPC_PASS="+cfg.RPCPass)
	}
	return out
}
