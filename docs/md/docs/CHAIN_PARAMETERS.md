# Chain parameters & networks

Where Dogecoin **mainnet**, **reboot testnet**, **regtest**, P2P peers, DNS seeders, genesis, checkpoints, and consensus height rules live in DogeGo, and how that compares to Dogecoin Core.

**Short answer:** every compiled chain is a `chain.Spec` in the registry (`chain/spec.go`, `chain/networks.go`). The main lookup for wire/P2P/genesis is **`chain.ParamsFor()`**. Consensus eras, subsidy, BIP9, checkpoints, and assume-valid defaults are fields on that same spec.

Core’s canonical spec is **`../src/chainparams.cpp`** (parent repo). When you change chain identity, keep DogeGo and Core in sync or document an intentional fork.

---

## Supported networks

| Config / CLI `network` | `chain.Network` constant | Core equivalent | Datadir subfolder |
|------------------------|--------------------------|---------------|-------------------|
| `mainnet`, `main` | `MainnetDogecoin` | `CMainParams` | `mainnet/` |
| `testnet`, `reboottestnet`, `test` | `RebootTestnet` | `CTestNetParams` (rebooted) | `testnet/` |
| `regtest` | `Regtest` | `CRegTestParams` (Core 1.14.9) | `regtest/` |

Parsing: `chain/network.go` (`ParseNetwork`) looks up the registry, including any extra chain compiled into this binary.

**Not implemented:** legacy testnet3.

Default when unset: **`testnet`** (`config/merge.go`, `config/validate.go`, CLI).

### Use regtest for local development

Regtest is a private chain on this computer. Coins have no value. It does not use Dogecoin mainnet or reboot testnet magic, ports, or address prefixes.

1. Setup wizard: pick **Local regtest**, or set `"network": "regtest"`.
2. CLI: `dogego node -datadir DIR -network regtest`.
3. Defaults: P2P `127.0.0.1:18444`, JSON-RPC `127.0.0.1:18332`, datadir `regtest/`. No DNS seeds. P2P listens on loopback only. Outbound peers must be loopback. DGR and UPnP stay off.
4. Mine with Console `generate 101` or `generatetoaddress`. Coinbases mature after 60 blocks.
5. From height 20, Core rules require AuxPoW. Use `createauxblock` / `getauxblock` after that, same as Core 1.14.9.
6. `setmocktime` is available for time-based tests.

Do not send real DOGE to regtest addresses (`m` / `n` prefixes, same as Core 1.14.9).

---

## Parameter map (what lives where)

### Wire, P2P, genesis, address prefixes - `chain/`

| File | Contents |
|------|----------|
| **`chain/params.go`** | `Params` struct, **`ParamsFor(net)`** - main entry point for magic, port, genesis fields, DNS/fixed peers, base58 versions, `RelaxedPoW` |
| **`chain/testnet.go`** | Reboot testnet globals (magic `fd d4 dc e1`, port **44556**, genesis time/nonce/bits/hash) |
| **`chain/mainnet_seeds.go`** | Fixed mainnet peers (`MainnetFixedSeedAddrs`) - generated from Core |
| **`chain/testnet_seeds.go`** | Fixed reboot-testnet peers (`TestnetFixedSeedAddrs`) |
| **`chain/_gen_seeds.py`** | Regenerates seed `.go` files from `src/chainparamsseeds.h` |
| **`chain/checkpoints.go`** | Checkpoint height → block hash maps (mainnet + testnet) |
| **`chain/minimum_work.go`** | Mainnet `nMinimumChainWork` |
| **`chain/maxtipage.go`** | Default `-maxtipage` (86400 s) |
| **`chain/genesis_block.go`** | Serialized genesis block + shared coinbase |
| **`chain/params_dns.go`** | `WithDNSSeeds` / `WithoutDNSSeeds` helpers |
| **`chain/network.go`** | Network string parsing |
| **`chain/datadir.go`** | Subdir names per network |
| **`chain/address.go`**, **`chain/wif.go`** | Base58 encoding using `Params` version bytes |

### Quick reference values

| | Mainnet | Reboot testnet | Regtest |
|---|---------|----------------|---------|
| P2P magic | `c0 c0 c0 c0` | `fd d4 dc e1` | `fa bf b5 da` |
| P2P port (default; override with `"port"`) | **22556** | **44556** | **18444** (loopback) |
| JSON-RPC | **22555** | **44555** | **18332** |
| DNS seeds | **`seed.dogego.org`** and **`seed.thedogego.org`** (queried first), then `seed.multidoge.org`, `seed2.multidoge.org`, `seed.dogecoin.org` | **`tseed.dogego.org`** (default, queried first; Core ships none for this chain) | none |
| Fixed seeds | `mainnet_seeds.go` (~250+) | `testnet_seeds.go` (33) | none |
| Genesis block hash | `1a91e3dace36…` | `d5d619f8be02…` | `3d2160a3b5dc…` |
| P2PKH prefix | `D` (0x1e) | `T` (0x41) | `m`/`n` (111) |
| `RelaxedPoW` | `false` | `false` (real scrypt PoW; same as Core reboot testnet) | `false` (real scrypt, easy limit) |
| Standard mempool txs | required (non-standard rejected) | not required (non-standard accepted, same as Core `fRequireStandard = false`) | not required |

**Mainnet DNS seeds.** `ParamsFor(MainnetDogecoin)` queries [`seed.dogego.org`](https://seed.dogego.org) and `seed.thedogego.org` first, then the Core hostnames `seed.multidoge.org`, `seed2.multidoge.org`, and `seed.dogecoin.org`. Extra `"dnsseed"` hostnames from `dogecoinconf.json` are appended after that list (deduped, `chain.WithDNSSeeds`). Test: `chain/params_dns_test.go` (`TestMainnetDNSSeedsIncludeDogecoinOrg`).

**Reboot testnet DNS seeds.** `ParamsFor(RebootTestnet)` sets `DNSSeeds: ["tseed.dogego.org", "tseed.thedogego.org"]` by default. The hostnames point at public DogeGo reboot-testnet full nodes, so a fresh install finds a peer within seconds instead of walking the 33 fixed seeds. Order at startup: `tseed.dogego.org`, `tseed.thedogego.org`, then any extra `"dnsseed"` hostnames from `dogecoinconf.json` (deduped, `chain.WithDNSSeeds`), then `testnet_seeds.go`. Set `"dnsseed_lookup": false` to skip DNS entirely (Core `-dnsseed=0`). Test: `chain/params_dns_test.go` (`TestRebootTestnetDNSSeedsFirst`).

### Height-dependent consensus - `consensus/`

| File | Contents |
|------|----------|
| **`consensus/dogeconsensus.go`** | `LookupConsensus(height)` - Digishield, AuxPoW, BIP34/65/66, CSV, coinbase maturity |
| **`consensus/versionbits.go`** | BIP9 deployments (CSV, segwit disabled) |
| **`consensus/subsidy_params.go`** | Halving interval, post-145k rewards |
| **`consensus/assumevalid.go`** | Default assume-valid block hash per network |
| **`consensus/header_checkpoints.go`** | Checkpoint enforcement toggle |
| **`pow/powlimit.go`** | Shared proof-of-work limit |
| **`pow/genesis.go`** | 80-byte genesis header builder |

### Operator overrides - `config/` + `dogecoinconf.json`

These **select** or **tune** a hardcoded network; they do **not** redefine magic/genesis:

| Field | Effect |
|-------|--------|
| `"network"` | `mainnet` / `testnet` / `reboottestnet` / `regtest` / any compiled custom id → `ParamsFor` |
| `"port"` | Core `-port`: TCP listen + advertise (0 = network default above) |
| `"dogego_relay_cgnat.relay_port"` / `listen` | DGR QUIC UDP (default **24433**) |
| `"dnsseed"` | Extra DNS hostnames merged into `Params.DNSSeeds` (appended after `seed.dogego.org` and `seed.thedogego.org` on mainnet and `tseed.dogego.org` and `tseed.thedogego.org` on reboot testnet) |
| `"dnsseed_lookup": false` | Skip built-in DNS discovery |
| `"dnsseed_disabled"` | Built-in DNS seed hostnames to leave out (for example `["seed.dogecoin.org"]`). The others are still asked |
| `"fixedseeds": false` | Do not dial the node addresses compiled into DogeGo. Use it only together with your own `"addnode"` / `"peer"` or working DNS seeds |
| `"assumevalid"` | Override default assume-valid hash (`"0"` = verify all) |
| `"checkpoints": false` | Disable checkpoint enforcement |
| `"maxtipage"` | Stale tip threshold (seconds) |
| `"peer"`, `"addnode"` | Manual peers (not chain params) |

Schema: `config/conf.go`. Merge: `config/merge.go`. Wired in `node/run.go`.

### DogeGo-only ports (not P2P)

| | Mainnet | Reboot testnet | Regtest |
|---|---------|----------------|---------|
| JSON-RPC default | `127.0.0.1:22555` | `127.0.0.1:44555` | `127.0.0.1:18332` |
| Inbound P2P (default) | **22556** | **44556** | **18444** (loopback) |
| DGR QUIC UDP (default) | **24433** | same | same |
| Web UI default | `127.0.0.1:2013` | same | same |

Defaults match Dogecoin Core P2P/RPC (`config/rpc_defaults.go`). Override P2P with `"port"` and DGR with `dogego_relay_cgnat.relay_port` / `listen` (wizard / Settings / conf). If Core already owns `:22555`, set `"rpc": "127.0.0.1:22557"` so both can run side by side. See [OPERATOR.md](OPERATOR.md) § Custom P2P and DGR ports.

### Discovery & dial - `p2p/` + `node/`

| File | Role |
|------|------|
| `p2p/discover.go` | DNS lookup then fixed seeds → candidate `host:port` list |
| `p2p/addrorder.go` | IPv4-first shuffle |
| `node/run.go` | Applies config DNS merge, starts discovery, handshake uses `Params.Magic` / `ProtocolVersion` |

---

## Add a new Layer 1 or a new testnet

Compile a new chain into the binary. Do not put magic or genesis in `dogecoinconf.json`.

1. Copy `chain/custom_chain_example.go` to `chain/mychain.go` and remove the `//go:build ignore` line.
2. Choose values that **do not collide** with Dogecoin mainnet, reboot testnet, or regtest:
   - config id and datadir (`mychain`, `mychain4`, …)
   - P2P magic (4 bytes)
   - default P2P port and RPC port
   - P2PKH address prefix
   - genesis hash
3. Mine a **real** genesis block for those bits. Registration and node start both need a header that matches the compiled hash. Do not invent placeholder headers.
4. Fill consensus eras, subsidy, checkpoints (at least height 0), and optional DNS seeds.
5. `Register` in `init()`. Rebuild. Start with `-network mychain`.
6. Run `go test ./chain ./consensus`.

`chain.Register` refuses a new chain when id, magic, datadir, default ports, genesis hash, or P2PKH prefix matches a chain that is already compiled in. That keeps a new Layer 1 or testnet4 from talking to Dogecoin mainnet or reboot testnet by accident.

A later public testnet (for example testnet4) is the same process: new genesis, new magic, new ports, new datadir, `KindTestnet`.

### Layer 2

A Layer 2 overlay (ZK proofs, tokens, EVM bridge) does **not** register a new `chain.Network`. Keep Dogecoin mainnet or testnet as Layer 1 and add an extension. See [EXTENSIONS.md](EXTENSIONS.md). Use a new compiled chain only when the new system needs its own blocks, magic, and UTXO set.

### Changing Dogecoin testnet or mainnet parameters

Dogecoin mainnet stays locked to Core. For a reboot-testnet experiment, edit the reboot testnet spec in `chain/networks.go` (and seeds in `chain/testnet.go` / `testnet_seeds.go`), then wipe `testnet/` on every node.

### What stays in Core sync

If this repo’s **`src/chainparams.cpp`** is still the spec, update **both** Core and DogeGo.

### Operator JSON cannot replace genesis

Do not put magic, genesis, or checkpoint tables in `dogecoinconf.json`. Use `"network"` to pick a compiled chain.

---

## Call graph (runtime)

```text
dogecoinconf.json / CLI -network
        │
        ▼
config.Merge ──► chain.ParseNetwork
        │
        ▼
chain.ParamsFor(net) ──► p2p.DiscoverPeers / node handshake
        │
        ├── consensus.LookupConsensus(height)  (validation)
        ├── chain.CheckpointAt(height)         (if checkpoints enabled)
        └── consensus.AssumeValid policy       (IBD fast path)
```

---

## Roadmap: single source of truth

Today only **fixed seeds** are codegen’d (`chain/_gen_seeds.py` ← `chainparamsseeds.h`). Everything else is hand-maintained against `chainparams.cpp`.

**Target for contributors:**

The registry in `chain/spec.go` is that bundle. `ParamsFor` and `consensus.LookupConsensus` read it. Remaining work: CI that checks generated Go against `src/chainparams.cpp`.

---

## Related docs

- [DEVELOPER_GUIDE.md](DEVELOPER_GUIDE.md) - full repo map for contributors
- [OPERATOR.md](OPERATOR.md) - `dogecoinconf.json` operator reference
- [ARCHITECTURE.md](ARCHITECTURE.md) - package roles
- Parent: `src/chainparams.cpp`, `src/chainparamsseeds.h`
