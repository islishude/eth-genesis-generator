# Consensus config checks

The baseline is [ethereum/consensus-specs v1.7.3](https://github.com/ethereum/consensus-specs/tree/f6c5571616b2e22b1975a7da6757a026f909c49b/configs)
at commit `f6c5571616b2e22b1975a7da6757a026f909c49b` (CC0-1.0).
[mainnet.yaml](testdata/v1.7.3/configs/mainnet.yaml) and
[minimal.yaml](testdata/v1.7.3/configs/minimal.yaml) are unmodified copies.

## Pull requests

Run `go test ./internal/specdiff` from the repository root. The existing
`make test` target also runs these tests. They parse the YAML returned by
`consensus.RenderConfig` with a fixed genesis timestamp and no overrides.
No release lookup or client defaults are involved.

[config_test.go](config_test.go) classifies every upstream field once.

| Group | Required behavior |
| --- | --- |
| `constants`, `timingDefaults` | Emit the exact preset value. Test explicit timing overrides separately in `internal/config`. |
| `devnetDefaults` | Emit the specified local network, genesis, fork, deposit and schedule values. Public network activation epochs, including [EIP-8560](https://github.com/ethereum/consensus-specs/pull/6072), do not apply to a new chain. |
| `unsupported` | Omit the named fields for forks beyond Gloas. Adding support requires reviewing those fields individually. |
| `clientDefaults` | Keep the listed legacy names and derived client values with explicit expected defaults. They must be absent upstream. |

The test fails on an unclassified field, a stale rule or a difference between
expected and generated values. Add a reason next to any new exception and
test its exact value or absence. Avoid wildcard exemptions for future forks.

## Client upgrades

Run `make client-spec` from the repository root with Go, Bash, Docker,
`curl` and `openssl`. This opt-in check builds the current CLI and starts
two real beacon nodes per preset. Ordinary Go tests exercise the comparison
offline. The live run always bypasses the Go test cache.

The following command shows the defaults in [clients.sh](clients.sh).
Set `PRYSM_REV` once to select both `ethpandaops/prysm-beacon-chain` builds
(`develop-minimal-<rev>` and `develop-<rev>`). The optional
`PRYSM_MINIMAL_IMAGE` and `PRYSM_MAINNET_IMAGE` overrides take precedence
for their respective presets. Use a Lighthouse image supporting both
presets. Prefer immutable tags or digests and pull moving tags before
running the check. The test logs each client's `/eth/v1/node/version`.

```sh
make client-spec PRYSM_REV=5363985 LIGHTHOUSE_IMAGE=sigp/lighthouse:v9.0.0
```

For each preset the [Go test](clients_test.go) runs `ethgen init` with chain ID
754157, 64 validators, Gloas, `system,utils` contracts and `SLOT_DURATION_MS=2000`,
then runs `ethgen generate` once. Both nodes mount the same read-only copy
of the consensus files. The only addition to the copy is
`HEZE_FORK_VERSION: 0x080b81ed`. Prysm at `5363985` inherits a conflicting
built-in version without it. Naming the devnet `mainnet` can select the
embedded mainnet genesis instead. Both nodes must report the test version
and the far-future Heze epoch. The original YAML and SSZ stay unchanged.

The check uses a temporary Docker network, random loopback ports and private
temporary directories. It never mounts validator keys or starts validators.
The Make target cleans up the Go test directory and validator files even
on Ctrl-C. The collector removes its containers and network on exit.
Use the separate [Compose smoke test](../../example/example.md#smoke-tests)
for block production and finality.

### What the check compares

[checkClients](clientcheck_test.go) reads the original config, manifest and
six API responses from a directory or an in-memory test fixture. Each
difference shows the expected value, original YAML and both client values.
`<missing>` marks an omitted field. A dash indicates an inapplicable or
unavailable source. Unexpected YAML keys are reported separately from API
values. Manifest and collection errors fail the run while preserving checks
that can use the remaining data.

- Compare the original `config.yaml` with the pinned config rules above,
  applying the local chain ID, fork versions, resolved genesis time and
  two-second slots. A missing field fails even if both nodes supply the
  correct default.
- Match each `/eth/v1/beacon/genesis` response to the manifest's genesis
  time, validators root and genesis fork version.
- Compare both `/eth/v1/config/spec` responses against the same expectations
  and each other. Include every constant that differs between the two
  [embedded consensus presets](../consensus/presets), including
  `SLOTS_PER_EPOCH` and `SYNC_COMMITTEE_SIZE`. Check the client API limits
  `MAX_SIGNED_AGGREGATE_AND_PROOF_SIZE` and `MAX_ATTESTER_SLASHING_SIZE`
  separately. Accept quoted and bare decimal integers without rounding,
  and ignore hex case while preserving byte width.

| Gloas parameter | minimal | mainnet |
| --- | ---: | ---: |
| `CHURN_LIMIT_QUOTIENT_GLOAS` | 16 | 32768 |
| `CONSOLIDATION_CHURN_LIMIT_QUOTIENT` | 32 | 65536 |
| `MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS` | 128000000000 | 256000000000 |

The seven legacy and inclusion list fields in
[`optionalAPIFields`](clientcheck_test.go) are absent from both pinned APIs.
Only Prysm may omit `ATTESTER_SLASHINGS_DISABLED_EPOCH`. If a client
publishes any of these fields, its value must match. Review these exceptions
when upgrading. Unrelated client-specific keys are outside the comparison.

## Upstream releases

The [weekly check](../../.github/workflows/consensus-specs.yaml) also runs
manually from the Actions tab. It compares both snapshots directly with the
latest stable GitHub release, including fields omitted from devnets. It
ignores comments, mapping order and schedule entry order. It preserves
integer precision and the width of hexadecimal values. Only standard YAML
maps (`!!map`) and sequences (`!!seq`) are accepted as collections.

Added, removed and changed fields appear in the job log and summary by preset.
If one preset fails to download or parse, the summary includes the error and
the results for the other preset. Differences and errors both fail the job.
The workflow cannot update the repository.
To compare a local consensus-specs checkout, run
`go run ./internal/specdiff /path/to/consensus-specs/configs`.

## Updating the baseline

1. Review the release notes, resolve the tag to a commit, and compare its
   `configs` directory with the current baseline before changing the pin.
2. Copy both upstream YAML files unchanged from that commit into
   `internal/specdiff/testdata/<tag>/configs/`. Remove the old snapshot
   directory. Update `version` in [main.go](main.go), the source links in
   [config.go](../consensus/config.go), and the tag and commit above.
3. Review each difference for both presets. Update supported defaults,
   tests and documentation together. Check whether a previously unsupported
   or client-only field now has an upstream definition.
4. Run `make all smoke` and compare the new baseline with the same upstream
   checkout. The comparison should exit successfully. For client upgrades,
   also run `make client-spec` and verify fork activation and finality.
