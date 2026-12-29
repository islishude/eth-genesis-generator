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
   also compare both clients' `/eth/v1/config/spec` responses against the
   same generated YAML and verify fork activation and finality.
