# eth-genesis-generator

Use `ethgen` to generate matching execution and consensus genesis files for a
local Ethereum proof-of-stake devnet, along with the keys for its genesis
validators. By default, the network starts with Gloas on the consensus layer
and Amsterdam on the execution layer, chain ID `32382`, and 64 validators
with 32 ETH each.

## Quick start

From the repository root, build with Go 1.27.4 or later, Make, and a C compiler.

```sh
make build
./bin/ethgen --version
./bin/ethgen all --out ./devnet
```

`all` writes the input configuration and every generated artifact to a new or
empty directory. Its default output directory is `./devnet`. With the default
configuration, generation sets genesis time to the current Unix time plus 60
seconds and creates a fresh 24-word validator mnemonic. The resolved timestamp
is recorded in `manifest.json`, and the mnemonic is saved in
`validators/mnemonics.yaml`.

To run a devnet with the generated files, see the
[client setup guide](example/example.md) for Reth, Geth, Lighthouse, and Prysm.
The guide also includes a Docker Compose setup that builds the generator and
starts a local Reth and Lighthouse network.

## Customize the genesis

Use `init` to write a template, edit `genesis.yaml`, then pass it to
`generate`.

```sh
./bin/ethgen init --out ./custom-devnet --chain-id 12345 \
  --prefund 0x1000000000000000000000000000000000000001=1000000000000000000
./bin/ethgen generate \
  --config ./custom-devnet/genesis.yaml --out ./artifacts
```

`init` writes only `genesis.yaml` and accepts `--force` to replace an existing
template. `generate` requires `--config` and defaults to `./artifacts`. Use a
fresh output directory for each network to keep its files together.

Both `init` and `all` accept the configuration flags shown by `--help`.
`--prefund ADDRESS=AMOUNT` is repeatable and takes a decimal amount in wei.
For YAML, use a quoted decimal string for each amount in `execution.prefund`.

| Config key | Purpose |
| --- | --- |
| `network.chain_id` | Sets the execution chain ID and consensus deposit chain and network IDs. |
| `network.genesis_time` | Sets the shared Unix genesis timestamp in seconds. Leave it at `0` to resolve it during generation. |
| `execution.base_fee_per_gas` | Sets the genesis base fee in wei per gas. Use a quoted decimal integer in the uint256 range. |
| `execution.contracts` | Selects bundled contract predeploys. Defaults to `[system]`. An explicit empty list disables all predeploys. |
| `execution.alloc` | Sets custom genesis account state by address. Defaults to an empty mapping. |
| `consensus.fork` | Selects the consensus fork active at genesis. Defaults to [`gloas`](#glamsterdam-at-genesis). |
| `consensus.fork_epochs` | Maps each scheduled post-genesis consensus upgrade to its first active epoch. |
| `consensus.blob_schedule` | Schedules [BPO1 and BPO2](#blob-parameter-only-forks) and overrides their blob parameters. Both are disabled by default. |
| `consensus.preset_base` | Selects the consensus preset. The default is `mainnet`. Set `minimal` for clients configured for the minimal preset. |
| `consensus.validator_count` | Sets the number of genesis validators. See [active validators for Gloas](#active-validators-for-gloas). |
| `consensus.mnemonic` | Supplies a BIP-39 mnemonic for validator key derivation. Leave it empty to generate a new one. |
| `consensus.output_json` | Controls whether generation also writes `consensus/genesis.json`. Defaults to `true`. |

To regenerate the same chain genesis and validator keys, reuse the resolved
genesis timestamp and mnemonic with the other settings from the original run.
Each run encrypts the keystores with a fresh password.

### Custom execution accounts

Edit `execution.alloc` in `genesis.yaml` before running `generate`. Each account
requires a balance. Decimal and `0x`-prefixed hexadecimal integers represent wei.
You can also supply a decimal amount followed by a space and `ethers` or `gwei`.
The amount must convert exactly to a whole number of wei within the uint256 range.
Nonce (uint64) accepts decimal and `0x`-prefixed hexadecimal integers and defaults
to zero. Omitted code, `""`, and `"0x"` all give the account empty bytecode.

```yaml
execution:
  alloc:
    "00000000219ab540356cbb839cbe05303d7705fa":
      balance: "0x0"
      nonce: "0x1"
      code: ""
    "0x1000000000000000000000000000000000000002":
      balance: "1.25 ethers"
      code: "0x60005400"
      storage:
        "0x00": "0x2a"
    "0x1000000000000000000000000000000000000003":
      balance: 0.5 gwei
```

Addresses are 20 hex bytes with an optional `0x` prefix. Each address may appear
only once in `alloc`, regardless of spelling, and must be distinct from every
`prefund` address and every predeploy enabled by `execution.contracts`. To fund
an enabled predeploy, use `prefund`. Storage keys and values accept up to 32
hex bytes with an optional `0x` prefix. Short words are left-padded with zeros.

### Consensus timing

Set time parameters under `consensus.params` in `genesis.yaml`, or repeat
`--consensus-param KEY=VALUE` with `init` or `all`. For a four-second slot
and an Eth1 follow distance of 16 blocks, use:

```yaml
consensus:
  params:
    SLOT_DURATION_MS: 4000
    ETH1_FOLLOW_DISTANCE: 16
```

```sh
./bin/ethgen init --out ./devnet --consensus-param SLOT_DURATION_MS=4000 \
  --consensus-param ETH1_FOLLOW_DISTANCE=16
./bin/ethgen generate --config ./devnet/genesis.yaml --out ./devnet
```

An omitted, empty, or null `params` mapping uses the preset defaults.
Use uppercase keys and unsigned decimal integers. Both slot fields describe
the same positive, whole-second duration. Setting either one fills in the
other in the generated Beacon config. If both are supplied, they must agree.
The template records only explicit overrides, so changing the preset picks
up its defaults for all other parameters. One basis point is 0.01% of a slot;
the accepted range is 0–10000. `SECONDS_PER_ETH1_BLOCK` must be positive. Changing
`MIN_VALIDATOR_WITHDRAWABILITY_DELAY` also updates the generated block request
window to that delay plus half the preset's `CHURN_LIMIT_QUOTIENT`, in epochs.

| Parameter | Unit | mainnet | minimal |
| --- | --- | ---: | ---: |
| `SECONDS_PER_SLOT` | seconds | 12 | 6 |
| `SLOT_DURATION_MS` | milliseconds | 12000 | 6000 |
| `SECONDS_PER_ETH1_BLOCK` | seconds | 14 | 14 |
| `MIN_VALIDATOR_WITHDRAWABILITY_DELAY` | epochs | 256 | 256 |
| `SHARD_COMMITTEE_PERIOD` | epochs | 256 | 64 |
| `ETH1_FOLLOW_DISTANCE` | Eth1 blocks | 2048 | 16 |
| `PROPOSER_REORG_CUTOFF_BPS` | basis points | 1667 | 1667 |
| `ATTESTATION_DUE_BPS` | basis points | 3333 | 3333 |
| `AGGREGATE_DUE_BPS` | basis points | 6667 | 6667 |
| `SYNC_MESSAGE_DUE_BPS` | basis points | 3333 | 3333 |
| `CONTRIBUTION_DUE_BPS` | basis points | 6667 | 6667 |
| `MIN_BUILDER_WITHDRAWABILITY_DELAY` | epochs | 64 | 2 |
| `ATTESTATION_DUE_BPS_GLOAS` | basis points | 2500 | 2500 |
| `AGGREGATE_DUE_BPS_GLOAS` | basis points | 5000 | 5000 |
| `SYNC_MESSAGE_DUE_BPS_GLOAS` | basis points | 2500 | 2500 |
| `CONTRIBUTION_DUE_BPS_GLOAS` | basis points | 5000 | 5000 |
| `PAYLOAD_DUE_BPS` | basis points | 5000 | 5000 |
| `PAYLOAD_ATTESTATION_DUE_BPS` | basis points | 7500 | 7500 |
| `VIEW_FREEZE_CUTOFF_BPS` | basis points | 7500 | 7500 |
| `INCLUSION_LIST_SUBMISSION_DUE_BPS` | basis points | 6667 | 6667 |
| `PROPOSER_INCLUSION_LIST_CUTOFF_BPS` | basis points | 9167 | 9167 |

Earlier templates inherited a mainnet builder withdrawal delay of 4096 epochs.
To reproduce that setting when regenerating a network, set
`consensus.params.MIN_BUILDER_WITHDRAWABILITY_DELAY` to `4096` explicitly.

### Glamsterdam at genesis

`init` and `all` write `fork: gloas` by default. When `consensus.fork` is
absent from an existing YAML file, `generate` also selects Gloas/Amsterdam.
Use clients that support both forks and fresh data directories for a new
genesis.

`ethgen` writes the selected preset's Gloas validator churn limits directly to
`consensus/config.yaml`. This keeps clients with different defaults aligned
whether Gloas activates at genesis or in a later epoch. The local
`GAS_LIMIT_SCHEDULE` is empty, so public network gas limit changes do not
apply to the devnet. Both presets leave [EIP-8560](https://github.com/ethereum/consensus-specs/pull/6072)
unscheduled by setting `ATTESTER_SLASHINGS_DISABLED_EPOCH` to the far future.

To keep the previous Fulu/Osaka default, pass `--fork fulu` or set
`consensus.fork` to `fulu`. Existing templates that specify Fulu still work.
Add this setting to older configurations that relied on the previous default
to schedule Gloas or a blob parameter change after genesis.

### Active validators for Gloas

Keep at least **8 active validators on `minimal`** or **32 on `mainnet`**
while Gloas is active. Each slot needs candidates for its payload timeliness
committee (PTC). The default of 64 validators covers both presets. For a
scheduled upgrade, ensure enough validators are active by the fork epoch.

`ethgen` still generates artifacts for smaller sets. With too few validators,
Lighthouse v9.0.0 can produce blocks from a Gloas genesis and then stop at
the first epoch boundary with `InvalidIndicesCount`. A network starting on
Fulu can stop at the Gloas upgrade itself.

### Fork upgrades

To start at Fulu/Osaka and upgrade to Gloas/Amsterdam at the first slot of
epoch 4, configure the following in `genesis.yaml`:

```yaml
consensus:
  fork: fulu
  fork_epochs:
    gloas: 4
```

The equivalent flags for `init` and `all` are `--fork fulu --fork-epoch gloas=4`.
Using `--fork-epoch gloas=4` alone fails validation because Gloas is already
active at genesis by default.

For multiple upgrades, repeat the flag, for example
`--fork electra --fork-epoch fulu=2 --fork-epoch gloas=4`. Schedule consecutive
forks with strictly increasing positive epochs, starting immediately after
the genesis fork in this order: phase0, altair, bellatrix, capella, deneb,
electra, fulu, gloas. Omitted successors stay disabled. Four-byte fork version
overrides remain in `consensus.fork_versions`.

Capella, Deneb, Electra, Fulu and Gloas activate Shanghai, Cancun, Prague,
Osaka and Amsterdam respectively. Each EL activation timestamp is the resolved
genesis time plus the epoch multiplied by slots per epoch (32 for mainnet,
8 for minimal) and configured seconds per slot. With default timing, epoch 4
starts 1,536 seconds after genesis on mainnet and 192 seconds after genesis on
minimal. Earlier CL forks keep the local PoS execution setup with terminal
total difficulty zero.

Earlier releases activated Osaka at genesis even for older CL forks.
Regenerating such a configuration now aligns the EL header with the selected
CL fork and can change the genesis hash.

### Blob parameter only forks

Use `consensus.blob_schedule` to change blob parameters independently of
consensus fork versions. For example, start Fulu with BPO1 defaults and
raise the target to 16 blobs and the limit to 24 at the start of epoch 4.

```yaml
consensus:
  fork: fulu
  blob_schedule:
    bpo1:
      epoch: 0
    bpo2:
      epoch: 4
      target: 16
      max: 24
```

The equivalent flags work with both `init` and `all`.

```sh
./bin/ethgen all --out ./blob-devnet --fork fulu \
  --bpo1 epoch=0 --bpo2 epoch=4,target=16,max=24
```

Each entry requires an explicit `epoch`. Use `0` for genesis or omit an entry
to leave that fork disabled. You can enable BPO2 alone. When both are
enabled, BPO1 must precede BPO2. Each activation must be at or after
Fulu/Osaka and, if Gloas/Amsterdam is enabled, at or before that upgrade.
With Gloas at genesis, you can enable one BPO at epoch 0.

Each omitted parameter keeps its default from the pinned Geth version.

| Parameter | BPO1 | BPO2 | Allowed values |
| --- | ---: | ---: | --- |
| `target` | 10 | 14 | 0 through `max` |
| `max` | 15 | 21 | 1 through 4096 |
| `base_fee_update_fraction` | 8346193 | 11684671 | Positive uint64 |

Validation applies to the resulting values. For example, setting BPO2
`max` to 12 also requires setting `target` to 12 or less. Changing the
target or limit leaves the fee update fraction unchanged.

For each enabled fork, the execution genesis sets `config.bpo1Time` or
`config.bpo2Time` to `0` for genesis or to the [first slot's Unix timestamp](#fork-upgrades)
for a later epoch. It writes the full parameters to `config.blobSchedule`.
The consensus `BLOB_SCHEDULE` records each matching epoch and per-block maximum.

### Contract predeploys

Genesis validators are included directly in the beacon state. Every genesis fork predeploys the same complete set of system contracts by default.

| Profile | Contracts |
| --- | --- |
| `system` | System contracts, including the validator deposit contract at `consensus.deposit_contract_address`, EIP-8282 builder deposit and exit contracts, and EIP-8483 validator and builder registration contracts. |
| `utils` | Utility contracts such as Multicall3 and Permit2. |
| `all` | Both groups. |
| `none` | Empty set of predeploys. |

With Geth v1.17.12, `system` (the default) and `all` reserve two new EIP-8483
addresses. Generation fails if `execution.alloc` or
`consensus.deposit_contract_address` uses either address. Use `execution.prefund`
to fund these contracts while preserving their code and initial storage.
The new predeploys change the execution genesis hash. Regenerate execution and
consensus artifacts together for a new devnet.
An explicit `contracts: []` continues to disable all predeploys.

Pass profiles as a comma-separated flag such as `--execution-contracts system,utils`,
or use a YAML list such as `contracts: [system, utils]` under `execution`.
Use `all` and `none` individually. See the
[bundled contract list](internal/execution/contracts.md) for addresses.

## Generated files

| Path | Use |
| --- | --- |
| `execution/genesis.json` | Initialize the execution client's chain database. |
| `consensus/config.yaml` | Configure the beacon node and validator client for the same network. |
| `consensus/deposit_contract_block.txt` | Lighthouse deposit contract deployment block. Contains `0` followed by a newline when the bundled deposit contract is deployed at genesis. |
| `consensus/genesis.ssz` | Initialize the beacon node with the genesis state. |
| `consensus/genesis.json` | Inspect the beacon genesis state as JSON. |
| `validators/mnemonics.yaml` | Record the mnemonic and derivation range used for the genesis validators. |
| `validators/keystores/*.json` | Import the EIP-2335 validator keys into a validator client. |
| `validators/keystores/password.txt` | Decrypt the generated keystores during import. |
| `manifest.json` | Check the chain ID, resolved genesis time, execution genesis block hash, `genesis_validators_root`, `genesis_fork_version`, beacon state version, validator counts, and SHA-256 digests of generated files. |

Keep `validators/` and any `genesis.yaml` containing a mnemonic private.

`ethgen` [builds beacon genesis locally](internal/consensus/README.md) from
the execution genesis, resolved config and validator public keys. The binary
embeds the mainnet and minimal presets. Generation requires no running node.

## Verify and develop

From the repository root, import the execution genesis into a temporary
database with the version of Geth pinned in `go.mod`. This example uses the
output from the quick start.

```sh
geth_datadir="$(mktemp -d)"
go tool github.com/ethereum/go-ethereum/cmd/geth init \
  --datadir "$geth_datadir" ./devnet/execution/genesis.json
```

CI uses the latest golangci-lint release. Install it and put its binary on your PATH.

```sh
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
make all smoke
```

`make all` builds the CLI, checks formatting and module files, runs vet and
lint, and runs the Go tests. Use `make format` to apply formatting changes.
`make smoke` builds the CLI and exercises `init` and `generate` in separate
directories. It checks both genesis files and the manifest, then removes
the temporary directory even on failure.

`go test ./internal/specdiff` compares both rendered consensus configs with
pinned upstream snapshots offline. A separate weekly workflow reports changes
in the latest stable release. See [consensus config checks](internal/specdiff/README.md)
for the comparison rules and baseline update procedure.

When upgrading Prysm or Lighthouse, run `make client-spec` with Docker.
It generates a fresh Gloas devnet for each preset, verifies both nodes'
genesis identities and compares their `/eth/v1/config/spec` responses with
the expected values and each other. See the [client upgrade check](internal/specdiff/README.md#client-upgrades)
for image overrides, the shared test-only Heze version and API coverage.

### CI and image releases

Pull requests to `main` run the Go checks and the [Compose smoke test](example/example.md#smoke-tests)
through the first post-genesis block. A new push to the same PR cancels the
previous run. Pushes to `main`, manual test runs and version tags run the
extended Gloas check with four-second slots. To reproduce it locally, run
`bash example/smoke-test.sh --finalized`. It checks genesis data against the
manifest and verifies that Lighthouse and Reth agree on the finalized
execution block.

Tags matching `v[0-9]+.[0-9]+.[0-9]+*` (for example, `v0.1.0`) run the
checks on the tagged commit before building native Linux amd64 and arm64
images. Each image must run `--help` by digest before the release workflow
publishes the multi-platform tag to GHCR and checks its platform list.

[MIT License](LICENSE)
