# Subprocess extensions (`entry.type: subprocess`)

Third-party extensions can ship a **native binary** executed by DogeGo in a sandbox (no wallet env, extension datadir only).

## Binary protocol (line JSON-RPC)

stdin/stdout, one JSON object per line, UTF-8.

**Request:**

```json
{"id":1,"method":"ping","params":[]}
```

**Response:**

```json
{"id":1,"result":"pong"}
```

or

```json
{"id":1,"error":"message"}
```

### Lifecycle methods (required)

| Method | When | Params |
|--------|------|--------|
| `dogego_on_enable` | After start | `[{"protocol":1,"network":"testnet","data_dir":"..."}]` |
| `dogego_on_disable` | Before kill | `[]` |

### Environment (safe subset)

| Variable | Meaning |
|----------|---------|
| `DOGEGO_EXT_ID` | Extension id |
| `DOGEGO_EXT_RPC` | Protocol version (`1`) |
| `DOGEGO_NETWORK` | `mainnet` / `testnet` |
| `DOGEGO_EXT_DIR` | Extension install directory. This is the directory fence |
| `DOGEGO_EXT_DATA_DIR` | Writable data directory (`extensions/<id>/data`, or `--data-dir` when standalone) |
| `DOGEGO_DATA_DIR` | Same path as `DOGEGO_EXT_DATA_DIR` |
| `DOGEGO_RPC_URL` | Present only when `data/config.json` sets `rpc_url` |
| `DOGEGO_RPC_USER` / `DOGEGO_RPC_PASS` | Present only when that same file sets them. The node cookie file is never copied |
| `DOGEGO_ZMQ_URL` | Present only when `data/config.json` sets `zmq_url` |
| `TMPDIR` / `TMP` / `TEMP` | `data/tmp` inside the extension directory |

The process working directory is the data directory. `HOME`, `USERPROFILE`, wallet paths, and cookie paths are not passed.

Linux uses Landlock. macOS uses `sandbox-exec` with a Seatbelt profile. Windows uses an AppContainer. The same fence is `dogego ext-sandbox`, and catalog binaries enter it through `sdk.MaybeStandalone()` when started with `--standalone --data-dir <dir>`.

If the fence cannot be applied, the extension is not started. DogeGo never falls back to running it without the fence.

### Windows

The process runs in an AppContainer named `dogego.ext.<hash>`, where the hash comes from the extension directory path. DogeGo grants that container access to the extension directory only (in standalone mode also read and execute on the one program file beside it). It does not change the permissions of the drive root, Temp, the user profile, or any other parent folder, and no administrator rights are needed to start an extension. `LOCALAPPDATA` of the process, and the `TEMP` and `TMP` Windows derives from it, sit under `data/tmp` inside the extension directory.

Windows blocks an AppContainer from dialing `127.0.0.1`. That does not affect chain data, because blocks and RPC answers reach the extension over stdin and stdout from DogeGo (the `scoped_rpc` bridge, limited to the methods in the manifest) or from the standalone launcher described below. Only an extension that must open its own connection to a service on the same PC needs a one-time loopback exemption, added by an administrator:

```text
dogego ext-sandbox --profile --ext-dir <extension directory>
CheckNetIsolation.exe LoopbackExempt -a -n=<name printed above>
```

### Standalone launcher

`<binary> --standalone --data-dir <dir>` runs a catalog extension without DogeGo. The program starts itself again inside the fence around `<dir>` and stays outside as the launcher. The launcher reads blocks from the node you name over JSON-RPC, with ZMQ as an optional wake-up, and hands them to the fenced process over the same stdin and stdout protocol DogeGo uses. The fenced process never holds the RPC password and never opens the connection itself.

| Flag | Meaning |
|------|---------|
| `--data-dir <dir>` | Fenced folder. Default: `data` beside the binary |
| `--rpc-url`, `--rpc-user`, `--rpc-pass` | Node to read from. Saved in `<dir>/config.json` so later starts need only `--standalone --data-dir` |
| `--zmq-url` | Optional block notice endpoint. Without it the launcher polls the tip |
| `--from-height <n>` | First block on a first run. Default: the current tip |

Progress is kept in `<dir>/standalone_state.json`, so a restart resumes where it stopped.

## Manifest

```json
{
  "entry": {
    "type": "subprocess",
    "module": "example.go",
    "binary": "hello-ext"
  },
  "permissions": ["rpc_register", "datadir_write", "chain_read"]
}
```

On Windows, DogeGo tries `hello-ext` then `hello-ext.exe`.

## Public RPC

Declare methods in manifest `rpc` (name + help). They appear in Console cookbook and `dogego_ext_<id>_*` help without editing DogeGo core.

Inner method `ping` becomes `dogego_ext_example_hello_ping`.

Host handlers (subprocess runtime):

- `info` - subprocess status (pid, alive); merges `ui` from binary `ui_status` when `ui_panel` permission is set
- `chain_tip` - Dogecoin tip height when `chain_read` is granted (answered by host, not forwarded to binary)
- `wallet_call` - whitelisted wallet JSON-RPC when `wallet_rpc` is granted; params `["method", ...args]` (host only, not forwarded to binary)
- other manifest `rpc` names - forwarded to the binary stdin/stdout protocol

Binary-only inner method (not in public manifest):

- `ui_status` / `info` - returns `{ "ui": { … } }` for the extension workspace panel (see [UI_PANEL.md](UI_PANEL.md); prefer `layout: "workspace"` with `nav` + `sections`)

Full walkthrough: [HELLO_WORLD.md](HELLO_WORLD.md).

## Example

See [example-go/hello](example-go/hello/main.go). Build release zip:

```powershell
cd core/extensions/catalog/example-go
./build.ps1
```

```bash
cd core/extensions/catalog/example-go
./build.sh
```

Then install:

```bash
dogego-cli dogego_instextensionzip hello.zip
dogego-cli dogego_enableextension example.go
dogego-cli dogego_ext_example_hello_ping
```

The Windows `hello-ext.exe` is ~2 MiB (static Go binary). Rebuild locally with `build.ps1` / `build.sh` before publishing; update `catalog.json` `sha256` after each release zip change.

## Wasm

`entry.type: wasm` is supported. See [WASM_PROTOCOL.md](WASM_PROTOCOL.md). Prefer **subprocess** when you need OS APIs.
