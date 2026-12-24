#!/usr/bin/env bash
set -euo pipefail

build_flag=--build
finalized=false
for arg in "$@"; do
  case "$arg" in
    --build|--no-build) build_flag=$arg ;;
    --finalized) finalized=true; export ETHGEN_SLOT_SECONDS=4 ;;
    *) echo "Usage: $0 [--build|--no-build] [--finalized]" >&2; exit 2 ;;
  esac
done

example_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
workdir=$(mktemp -d /tmp/ethgen-smoke.XXXXXXXX)
workdir=$(cd "$workdir" && pwd -P)
project="ethgen-smoke-$$"

init_compose() {
  PWD="$workdir" docker compose -p "$project-init" -f "$example_dir/docker-compose.init.yml" "$@"
}

node_compose() {
  PWD="$workdir" docker compose -p "$project" -f "$example_dir/docker-compose.yml" "$@"
}

cleanup() {
  status=$?
  if (( status != 0 )); then
    init_compose logs --no-color || true
    node_compose logs --no-color || true
  fi
  node_compose down --timeout 5 || true
  init_compose down --timeout 5 || true
  # On Linux the clients may create directories owned by root.
  if ! rm -rf "$workdir" 2>/dev/null; then
    docker run --rm --mount "type=bind,src=$workdir,target=/smoke" \
      alpine:3.24.4 rm -rf /smoke/devnet
    rmdir "$workdir"
  fi
}
trap cleanup EXIT

expect_equal() {
  if [[ -z "$2" || "$2" == null || "$2" != "$3" ]]; then
    echo "$1 mismatch: expected $2, got $3" >&2
    exit 1
  fi
}

init_compose up --abort-on-container-failure "$build_flag"
manifest="$workdir/devnet/artifacts/manifest.json"
expect_equal 'genesis fork' gloas "$(jq -er .fork "$manifest")"
expect_equal 'beacon state version' gloas "$(jq -er .state_version "$manifest")"
expect_equal 'Amsterdam activation' 0 "$(jq -er .config.amsterdamTime "$workdir/devnet/artifacts/execution/genesis.json")"
node_compose up --detach --wait --wait-timeout 90

wait_for_block() {
  local deadline=$((SECONDS + 180))
  while (( SECONDS < deadline )); do
    if curl --silent --fail --max-time 3 http://127.0.0.1:8545 \
      --header 'Content-Type: application/json' \
      --data '{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}' |
      jq -e '.result | strings | test("^0x[1-9a-f][0-9a-f]*$")' >/dev/null; then
      echo "The example devnet produced a block after genesis."
      return 0
    fi
    sleep 2
  done

  echo "Timed out waiting for the example devnet to produce a block." >&2
  return 1
}

wait_for_block
if ! "$finalized"; then exit 0; fi

beacon() {
  curl --silent --fail --max-time 4 -H 'Accept: application/json' "http://127.0.0.1:5052$1"
}

el_block() {
  curl --silent --fail --max-time 4 -H 'Content-Type: application/json' \
    --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"eth_getBlockByNumber\",\"params\":[\"$1\",false]}" \
    http://127.0.0.1:8545 | jq -ce '.result | objects'
}

check_genesis() {
  local deadline=$((SECONDS + 90))
  while (( SECONDS < deadline )); do
    if genesis=$(beacon /eth/v1/beacon/genesis) && spec=$(beacon /eth/v1/config/spec) && zero=$(el_block 0x0); then
      expect_equal 'EL block 0 hash' "$(jq -er .execution_genesis_hash "$manifest")" "$(jq -er .hash <<<"$zero")"
      for key in genesis_time genesis_validators_root genesis_fork_version; do
        expect_equal "$key" "$(jq -er --arg k "$key" '.[$k]' "$manifest")" "$(jq -er --arg k "$key" '.data[$k]' <<<"$genesis")"
      done
      expect_equal GLOAS_FORK_EPOCH 0 "$(jq -er .data.GLOAS_FORK_EPOCH <<<"$spec")"
      expect_equal SLOT_DURATION_MS 4000 "$(jq -er .data.SLOT_DURATION_MS <<<"$spec")"
      expect_equal SECONDS_PER_SLOT 4 "$(jq -er .data.SECONDS_PER_SLOT <<<"$spec")"
      return 0
    fi
    sleep 2
  done
  echo "Timed out reading Beacon genesis, slot configuration, and EL block 0." >&2
  return 1
}

check_genesis
deadline=$((SECONDS + 900))
while (( SECONDS < deadline )); do
  if header=$(beacon /eth/v1/beacon/headers/finalized | jq -ce '
    select(.finalized == true and .execution_optimistic == false and .data.canonical == true)
    | .data | select(.header.message.slot | test("^[1-9][0-9]*$"))') &&
     root=$(jq -er '.root | select(test("^0x[0-9a-fA-F]{64}$"))' <<<"$header") &&
     block=$(beacon "/eth/v2/beacon/blocks/$root" | jq -ce '
       select(.version == "gloas" and .execution_optimistic == false and .finalized == true) | .data.message'); then
    slot=$(jq -er .slot <<<"$block")
    expect_equal 'finalized slot' "$(jq -er .header.message.slot <<<"$header")" "$slot"
    # Gloas finalizes the parent payload of the checkpoint block's bid.
    hash=$(jq -er '.body.signed_execution_payload_bid.message.parent_block_hash | select(test("^0x[0-9a-f]{64}$"))' <<<"$block")
    # The two clients can advance finality between requests. Retry until they agree.
    if height=$(el_block finalized | jq -er --arg hash "$hash" '
         select(.hash == $hash) | .number | select(test("^0x[1-9a-f][0-9a-f]*$"))') &&
       canonical=$(el_block "$height"); then
      expect_equal 'EL block number' "$height" "$(jq -er .number <<<"$canonical")"
      expect_equal 'finalized execution hash' "$hash" "$(jq -er .hash <<<"$canonical")"
      printf 'Finalized Beacon slot %s (%s) matches finalized EL block %d (%s).\n' "$slot" "$root" "$height" "$hash"
      exit 0
    fi
  fi
  sleep 4
done
echo "Timed out waiting for an executed, finalized Beacon block matching Reth." >&2
exit 1
