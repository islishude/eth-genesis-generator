package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	beaconpresets "github.com/ethpandaops/eth-beacon-genesis/beaconconfig/presets"

	"github.com/islishude/eth-genesis-generator/internal/artifacts"
)

var ethgen = flag.String("ethgen", "", "path to the ethgen CLI for the live client check")

func TestClientSpecs(t *testing.T) {
	if *ethgen == "" {
		t.Skip("run make client-spec to start Prysm and Lighthouse")
	}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.CommandContext(t.Context(), "bash", "clients.sh", *ethgen, preset, dir)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s client check: %v\n%s", preset, err, output)
				// A client may reject the config before exposing its REST API.
				// Still report the original field differences when available.
				if _, err := os.Stat(filepath.Join(dir, "config.yaml")); err == nil {
					checkArtifacts(t, dir, preset)
				}
				return
			}
			config, genesis := checkArtifacts(t, dir, preset)
			want := expectedSpec(t, preset, config)
			prysmGenesis, prysm := readNode(t, dir, "Prysm")
			lighthouseGenesis, lighthouse := readNode(t, dir, "Lighthouse")
			for _, issue := range compareClients(preset, genesis, prysmGenesis, lighthouseGenesis) {
				t.Error(issue)
			}
			for _, issue := range compareClients(preset, want, prysm, lighthouse) {
				t.Error(issue)
			}
			if t.Failed() {
				return
			}
			common := 0
			for key := range want {
				_, p := prysm[key]
				_, l := lighthouse[key]
				if p && l {
					common++
				}
			}
			t.Logf("%s genesis %s, validators root %s", preset, genesis["genesis_time"], genesis["genesis_validators_root"])
			t.Logf("%s checked %d original YAML fields and %d shared spec fields", preset, len(config), common)
			t.Logf("%s shared test copy adds HEZE_FORK_VERSION=%s, Heze remains unscheduled", preset, prysm["HEZE_FORK_VERSION"])
			for _, key := range []string{
				"CHURN_LIMIT_QUOTIENT_GLOAS",
				"CONSOLIDATION_CHURN_LIMIT_QUOTIENT",
				"MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS",
			} {
				t.Logf("%s %s: Prysm=%s, Lighthouse=%s", preset, key, prysm[key], lighthouse[key])
			}
		})
	}
}

func checkArtifacts(t *testing.T, dir, preset string) (config, genesis fields) {
	t.Helper()
	var m artifacts.Manifest
	if err := json.Unmarshal(readFile(t, dir, "manifest.json"), &m); err != nil {
		t.Fatal(err)
	}
	config = expectedConfig(t, preset, m.GenesisTime)
	if m.ChainID != 754157 || m.StateVersion != "gloas" || m.ValidatorCount != 64 ||
		m.GenesisTime == 0 || m.GenesisValidatorsRoot == "" || m.GenesisForkVersion != config["GENESIS_FORK_VERSION"] {
		t.Fatalf("%s: expected a 64-validator Gloas devnet manifest for chain 754157", preset)
	}
	raw, err := readConfig(os.DirFS(dir), "config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range diff(preset+" config.yaml", config, raw) {
		t.Error(change)
	}
	return config, fields{
		"genesis_time":            strconv.FormatUint(m.GenesisTime, 10),
		"genesis_validators_root": m.GenesisValidatorsRoot,
		"genesis_fork_version":    m.GenesisForkVersion,
	}
}

// Apply only the explicit inputs of clients.sh to the offline expectations.
// In particular, a missing YAML field cannot be filled in by either client.
func expectedConfig(t *testing.T, preset string, genesisTime uint64) fields {
	t.Helper()
	upstream, err := baseline(preset)
	if err != nil {
		t.Fatal(err)
	}
	want, issues := expectedDefaults(preset, upstream)
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	want["DEPOSIT_CHAIN_ID"] = "754157"
	want["DEPOSIT_NETWORK_ID"] = "754157"
	want["MIN_GENESIS_TIME"] = strconv.FormatUint(genesisTime, 10)
	want["SLOT_DURATION_MS"] = "2000"
	want["SECONDS_PER_SLOT"] = "2"
	for i, fork := range strings.Fields("GENESIS ALTAIR BELLATRIX CAPELLA DENEB ELECTRA FULU GLOAS") {
		want[fork+"_FORK_VERSION"] = fmt.Sprintf("0x%02x%06x", i, 754157)
	}
	return want
}

func expectedSpec(t *testing.T, preset string, config fields) fields {
	t.Helper()
	want := maps.Clone(config)
	want["HEZE_FORK_VERSION"] = "0x080b81ed"
	want["HEZE_FORK_EPOCH"] = "18446744073709551615"

	// Clients compile these constants separately from config.yaml.
	// Require every difference between the two module-pinned SSZ presets.
	other := "mainnet"
	if preset == "mainnet" {
		other = "minimal"
	}
	load := func(name string) fields {
		f, err := readConfig(beaconpresets.PresetsFS, name+".yaml")
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	alternate := load(other)
	for key, v := range load(preset) {
		if v == alternate[key] {
			continue
		}
		if _, exists := want[key]; exists {
			t.Fatalf("%s %s is in both the preset and config, review the devnet override", preset, key)
		}
		want[key] = v
	}
	for key, value := range want {
		if s, err := strconv.Unquote(value); err == nil {
			want[key] = s
		}
	}
	return want
}

func readFile(t *testing.T, dir, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readNode(t *testing.T, dir, client string) (genesis, spec fields) {
	t.Helper()
	response := func(endpoint string) fields {
		file := client + "-" + endpoint + ".json"
		got, err := decodeData(readFile(t, dir, file))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		return got
	}
	v := response("version")["version"]
	if !strings.HasPrefix(v, client+"/") {
		t.Fatalf("expected %s, got version %q", client, v)
	}
	t.Log(v)
	return response("genesis"), response("spec")
}

func decodeData(body []byte) (fields, error) {
	// Reject duplicate names so a later value cannot hide a mismatch.
	var envelope struct {
		Data map[string]jsontext.Value `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	if envelope.Data == nil {
		return nil, fmt.Errorf("expected a data object")
	}
	result := make(fields, len(envelope.Data))
	for key, raw := range envelope.Data {
		// Avoid float64 even for bare numbers. Hex values are byte strings,
		// so leading zeroes matter and letter case does not.
		if raw.Kind() != jsontext.KindString {
			if err := raw.Compact(); err != nil {
				return nil, err
			}
			result[key] = string(raw)
			continue
		}
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		if strings.HasPrefix(v, "0x") || strings.HasPrefix(v, "0X") {
			v = strings.ToLower(v)
		}
		result[key] = v
	}
	return result, nil
}

// Neither pinned client exposes these legacy and inclusion list fields.
// If a new version starts returning one, it must match the config.
var optionalAPIFields = strings.Fields(`
	VIEW_FREEZE_CUTOFF_BPS INCLUSION_LIST_SUBMISSION_DUE_BPS PROPOSER_INCLUSION_LIST_CUTOFF_BPS
	EPOCHS_PER_SHUFFLING_PHASE PROPOSER_SELECTION_GAP MAX_REQUEST_INCLUSION_LIST MAX_BYTES_PER_INCLUSION_LIST
`)

func compareClients(preset string, want, prysm, lighthouse fields) []string {
	var issues []string
	for _, key := range slices.Sorted(maps.Keys(want)) {
		expected := want[key]
		p, pok := prysm[key]
		l, lok := lighthouse[key]
		optional := slices.Contains(optionalAPIFields, key)
		// Only Lighthouse currently publishes the EIP-8560 switch.
		prysmOptional := optional || key == "ATTESTER_SLASHINGS_DISABLED_EPOCH"
		var reason string
		switch {
		case !pok && !prysmOptional, !lok && !optional:
			reason = "missing field"
		case pok && lok && p != l:
			reason = "clients disagree"
		case pok && p != expected, lok && l != expected:
			reason = "unexpected value"
		default:
			continue
		}
		if !pok {
			p = "<missing>"
		}
		if !lok {
			l = "<missing>"
		}
		issues = append(issues, fmt.Sprintf("%s %s (%s): expected %s, Prysm=%s, Lighthouse=%s", preset, key, reason, expected, p, l))
	}
	return issues
}
