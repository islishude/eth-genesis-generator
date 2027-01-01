# Beacon genesis

[BuildGenesis](genesis.go) constructs the selected fork's initial state
directly. The execution block comes from Geth. [Keystore generation](../keystores/keystores.go)
supplies ordered signing public keys and, for `0x00` credentials, withdrawal
public keys from `m/12381/3600/i/0`. The state builder uses the same resolved
network settings as the [client configuration](config.go).

The [embedded presets](presets) contain the integer constants from Phase0
through Gloas in [consensus-specs v1.7.3](https://github.com/ethereum/consensus-specs/tree/v1.7.3/presets)
(CC0-1.0). Keep each fork's section in sync with its upstream YAML file.
Use the selected preset for both SSZ encoding and tree hashing. The
default mainnet vector lengths would change a minimal state. The JSON
encoder uses the same fork's types in `go-eth2-client`.

## Compatibility rules

- The manifest's `genesis_fork_version` identifies the Phase0 network.
  The state records the current and previous versions at genesis. Scheduled
  upgrades start at the first slot of the configured epoch.
- [Validator initialization](validators.go) hashes a bounded list through
  Fulu and a progressive list for direct Gloas genesis. A later Gloas
  upgrade preserves the original genesis validators root.
- [Committee selection](duties.go) assumes one group with a uniform balance.
  Both initial sync committees use the epoch-zero seed and the 32 ETH
  threshold, including on Electra and later. Repeated members contribute
  to the aggregate public key. Fulu adds proposer lookahead. For Gloas,
  slots with no candidates retain zero indices in the payload timeliness
  committee window. These small-network fixtures check byte compatibility
  only. For a running devnet, see
  [active validators for Gloas](../../README.md#active-validators-for-gloas).
- [Execution fields](execution.go) bind the state to block zero through
  `eth1_data.block_hash`. Bellatrix through Fulu include the execution
  payload header. Gloas sets both `latest_block_hash` and the initial bid's
  `parent_block_hash` to the execution genesis hash.

## Verification

[TestGenesisCompatibility](genesis_test.go) checks SHA-256 digests of the
SSZ and JSON files produced by the [reference CLI](https://github.com/islishude/eth-genesis-generator/commit/60510e733db2ae0fdfdc0f0da4e822348193d270).
It decodes each SSZ file and checks the state root, execution hash, genesis
time and signing keys. The [artifact tests](../artifacts/generate_test.go)
also decode Fulu and Gloas with their concrete types and check the epoch-4
upgrade boundary on both presets.

Run `make all smoke` locally. For client interoperability, see the
[preset comparison](../specdiff/README.md#client-upgrades) and the
[Reth and Lighthouse finality check](../../example/example.md#smoke-tests).
