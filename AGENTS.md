# AGENTS.md

`ethgen` generates execution and consensus genesis artifacts for the same
local Ethereum PoS devnet. Both layers must agree on genesis time, execution
block hash, and fork activation times. See the [README](README.md) for CLI
examples, configuration keys, and output paths.

## CLI contracts

Keep command wiring in `cmd/ethgen`, defaults and validation in
`internal/config`, and artifact orchestration in `internal/artifacts`.

- `init` validates before writing and creates only `<out>/genesis.yaml`.
  Require `--force` to replace it. Allow `network.genesis_time: 0` in the
  template and resolve it during generation.
- `generate` reads the supplied `--config` and writes artifacts to `--out`.
  The config and output may be in different directories.
- `all` writes the config and generates artifacts in a new or empty directory.
  Keep its template flags aligned with `init`.

## Genesis and validator invariants

- Build execution genesis with go-ethereum types in `internal/execution` and
  beacon state with `go-eth2-client` and preset-aware `dynamic-ssz` in
  `internal/consensus`. Check both SSZ and JSON against the reference digests.
- Default to Gloas/Amsterdam for both CLI templates and YAML with no
  `consensus.fork`. Require an explicit `--fork fulu` or `fork: fulu` for
  Fulu/Osaka genesis. With `--fork fulu --fork-epoch gloas=4`, activate
  Gloas/Amsterdam at the first slot of epoch 4.
- For bundled predeploys, use the pinned Geth `params` addresses and code
  where available. Update the [contract list](internal/execution/contracts.md)
  and verify the affected profiles.
- Use a fixed genesis time and test mnemonic in deterministic tests. Keep
  `validators/` and configs containing mnemonics private. Commit generated
  artifacts only when the task explicitly requires fixtures.

## Verification

Run all checks that apply to the change. If a check is blocked, continue
with independent checks and report what remains unverified and why.

- **Go** — Run `gofmt -w -s . && go fix ./...` and, for dependency changes,
  `go mod tidy`. Run `make all` for build, check, lint, and test.
  Use `make format` to apply the configured formatters.
- **CLI or artifact generation** — Run `make smoke` to exercise the default
  `init` → `generate` workflow in a temporary directory.
- **Docker or Compose** — Run `bash example/smoke-test.sh` for first block
  production. Use `--finalized` for the full Gloas genesis and finality check
  used on main and release tags. Match the finalized Beacon block's bid
  `parent_block_hash` to Reth's finalized execution block.
  See [smoke tests](example/example.md#smoke-tests).
- **Forks** — Generate and decode beacon genesis SSZ for both `mainnet` and
  `minimal`. Compare `eth1_data.block_hash` with the execution genesis hash.
  For Gloas genesis, also compare `latest_block_hash`. For scheduled upgrades,
  check activation immediately before and at the expected timestamp using
  the preset's slots per epoch and configured slot duration. See
  [TestGenesisSSZWithCustomTiming](internal/artifacts/generate_test.go).
- **Execution genesis** — Import the generated `execution/genesis.json` into
  a fresh data directory using the [module-pinned Geth command](README.md#verify-and-develop).
