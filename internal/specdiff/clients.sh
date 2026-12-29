#!/usr/bin/env bash
# Collect Beacon API responses for one generated devnet.
set -euo pipefail
umask 077
preset=$1
out=$2
heze=$3
rev=${PRYSM_REV:-5363985}
case "$preset" in
  minimal) prysm=${PRYSM_MINIMAL_IMAGE:-ethpandaops/prysm-beacon-chain:develop-minimal-$rev} ;;
  mainnet) prysm=${PRYSM_MAINNET_IMAGE:-ethpandaops/prysm-beacon-chain:develop-$rev} ;;
  *) exit 2 ;;
esac
lighthouse=${LIGHTHOUSE_IMAGE:-sigp/lighthouse:v9.0.0}

workdir=$(mktemp -d /tmp/ethgen-clients.XXXXXXXX)
workdir=$(cd "$workdir" && pwd -P)
network=
cleanup() {
  local status=$? client id
  for client in Prysm Lighthouse; do
    [[ -s "$workdir/$client.cid" ]] || continue
    id=$(cat "$workdir/$client.cid")
    if [[ ! -s "$out/$client-spec.json" ]]; then
      echo "$preset $client logs" >&2
      docker logs --tail 30 "$id" >&2 || true
    fi
    docker rm -fv "$id" >/dev/null || status=1
  done
  if [[ -n "$network" ]]; then
    docker network rm "$network" >/dev/null || status=1
  fi
  rm -rf "$workdir"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

# Prysm would inherit a Heze version already registered to its built-in
# network. Give both nodes the same extra version without scheduling Heze.
mkdir "$workdir/testnet"
cp "$out/consensus"/{config.yaml,genesis.ssz,deposit_contract_block.txt} "$workdir/testnet/"
printf '\nHEZE_FORK_VERSION: %s\n' "$heze" >> "$workdir/testnet/config.yaml"
openssl rand -hex 32 > "$workdir/jwt.hex"
network=$(docker network create "$(basename "$workdir")")

collect() {
  local client=$1 id address deadline path
  shift
  echo "$preset $client: $1"
  id=$(docker run --detach --cidfile "$workdir/$client.cid" --network "$network" \
    --publish 127.0.0.1::5052 \
    --mount "type=bind,src=$workdir/testnet,dst=/testnet,readonly" \
    --mount "type=bind,src=$workdir/jwt.hex,dst=/jwt.hex,readonly" "$@") || return 1
  if ! address=$(docker port "$id" 5052/tcp); then
    echo "$preset $client: no Beacon API port, check the preset build and startup logs" >&2
    return 1
  fi
  deadline=$((SECONDS + 60))
  for path in node/version beacon/genesis config/spec; do
    until curl --silent --fail --noproxy '*' --max-time 3 -H 'Accept: application/json' \
      "http://$address/eth/v1/$path" -o "$workdir/response"; do
      if (( SECONDS >= deadline )) || [[ $(docker inspect -f '{{.State.Running}}' "$id") != true ]]; then
        echo "$preset $client: failed to read /eth/v1/$path" >&2
        return 1
      fi
      sleep 1
    done
    mv "$workdir/response" "$out/$client-${path#*/}.json" || return 1
  done
}

# Always try both nodes so one failed startup cannot hide the other result.
status=0
collect Prysm "$prysm" --datadir=/data --chain-config-file=/testnet/config.yaml \
  --genesis-state=/testnet/genesis.ssz --execution-endpoint=http://127.0.0.1:8551 \
  --jwt-secret=/jwt.hex --min-sync-peers=0 --p2p-max-peers=0 --no-discovery \
  --accept-terms-of-use --http-host=0.0.0.0 --http-port=5052 || status=1
collect Lighthouse "$lighthouse" lighthouse beacon_node --datadir=/data \
  --testnet-dir=/testnet --execution-endpoint=http://127.0.0.1:8551 \
  --execution-jwt=/jwt.hex --target-peers=0 --disable-discovery \
  --allow-insecure-genesis-sync --http --http-address=0.0.0.0 --http-port=5052 || status=1

exit "$status"
