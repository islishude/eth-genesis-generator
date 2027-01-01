package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/islishude/eth-genesis-generator/internal/artifacts"
	beaconpresets "github.com/islishude/eth-genesis-generator/internal/consensus/presets"
)

const (
	chainID        = 754157
	validatorCount = 64
	slotMS         = 2000
	hezeFork       = 8
)

func forkVersion(index int) string {
	return fmt.Sprintf("0x%02x%06x", index, chainID)
}

type node struct {
	version       string
	genesis, spec fields
}

type difference struct {
	key, want, yaml, prysm, lighthouse string
}

type clientReport struct {
	prysm, lighthouse node
	yamlKeys, shared  int
	differences       []difference
}

// checkClients accepts the same files from a live run or an in-memory test.
// Return all usable observations even if an endpoint failed.
func checkClients(preset string, input fs.FS) (clientReport, error) {
	var r clientReport
	config, extra, err := clientExpectations(preset)
	if err != nil {
		return r, err
	}
	genesis, manifestErr := readGenesis(input)
	raw, yamlErr := readConfig(input, "consensus/config.yaml")
	if yamlErr != nil {
		yamlErr = fmt.Errorf("config.yaml: %w", yamlErr)
	}
	r.yamlKeys = len(raw)
	if ts, ok := genesis["genesis_time"]; ok {
		config["MIN_GENESIS_TIME"] = ts
	} else {
		// Only this config field depends on the resolved timestamp.
		delete(config, "MIN_GENESIS_TIME")
		delete(raw, "MIN_GENESIS_TIME")
	}
	var pErr, lErr error
	r.prysm, pErr = readNode(input, "Prysm")
	r.lighthouse, lErr = readNode(input, "Lighthouse")
	r.compare(genesis, nil, r.prysm.genesis, r.lighthouse.genesis)
	r.shared = r.compare(config, raw, r.prysm.spec, r.lighthouse.spec)
	r.shared += r.compare(extra, nil, r.prysm.spec, r.lighthouse.spec)
	return r, errors.Join(manifestErr, yamlErr, pErr, lErr)
}

// The fork version is fixed by the scenario. Only the time and validators
// root need to come from the generated manifest.
func readGenesis(input fs.FS) (fields, error) {
	genesis := fields{"genesis_fork_version": forkVersion(0)}
	data, err := fs.ReadFile(input, "manifest.json")
	if err != nil {
		return genesis, err
	}
	var m artifacts.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return genesis, fmt.Errorf("manifest.json: %w", err)
	}
	var errs []error
	check := func(key string, want, got any) {
		if got != want {
			errs = append(errs, fmt.Errorf("manifest.json %s: expected %v, got %v", key, want, got))
		}
	}
	check("chain_id", uint64(chainID), m.ChainID)
	check("state_version", "gloas", m.StateVersion)
	check("validator_count", uint64(validatorCount), m.ValidatorCount)
	check("genesis_fork_version", genesis["genesis_fork_version"], m.GenesisForkVersion)
	if m.GenesisTime == 0 {
		errs = append(errs, errors.New("manifest.json genesis_time: expected a positive timestamp, got 0"))
	} else {
		genesis["genesis_time"] = strconv.FormatUint(m.GenesisTime, 10)
	}
	if m.GenesisValidatorsRoot == "" {
		errs = append(errs, errors.New("manifest.json genesis_validators_root: expected a nonempty root, got an empty string"))
	} else {
		genesis["genesis_validators_root"] = m.GenesisValidatorsRoot
	}
	return genesis, errors.Join(errs...)
}

// Keep the original YAML expectations separate from constants that only
// appear in the APIs. Neither set depends on the clients or generated YAML.
func clientExpectations(preset string) (fields, fields, error) {
	upstream, err := baseline(preset)
	if err != nil {
		return nil, nil, err
	}
	config, issues := expectedDefaults(preset, upstream)
	if len(issues) != 0 {
		return nil, nil, errors.New(strings.Join(issues, "\n"))
	}
	config["DEPOSIT_CHAIN_ID"] = strconv.Itoa(chainID)
	config["DEPOSIT_NETWORK_ID"] = strconv.Itoa(chainID)
	config["MIN_GENESIS_ACTIVE_VALIDATOR_COUNT"] = strconv.Itoa(validatorCount)
	config["SLOT_DURATION_MS"] = strconv.Itoa(slotMS)
	config["SECONDS_PER_SLOT"] = strconv.Itoa(slotMS / 1000)
	for i, fork := range strings.Fields("GENESIS ALTAIR BELLATRIX CAPELLA DENEB ELECTRA FULU GLOAS") {
		config[fork+"_FORK_VERSION"] = forkVersion(i)
	}

	// Check every constant that differs between the two compiled SSZ presets.
	mainnet, err := clientPreset("mainnet")
	if err != nil {
		return nil, nil, err
	}
	minimal, err := clientPreset("minimal")
	if err != nil {
		return nil, nil, err
	}
	selected, alternate := mainnet, minimal
	if preset == "minimal" {
		selected, alternate = minimal, mainnet
	}
	extra := fields{"HEZE_FORK_VERSION": forkVersion(hezeFork), "HEZE_FORK_EPOCH": "18446744073709551615"}
	for key, v := range selected {
		if v == alternate[key] {
			continue
		}
		if _, exists := config[key]; exists {
			return nil, nil, fmt.Errorf("%s is in both the preset and config, review the devnet override", key)
		}
		extra[key] = v
	}
	return config, extra, nil
}

func clientPreset(name string) (fields, error) {
	values, err := beaconpresets.Load(name)
	if err != nil {
		return nil, err
	}
	// The clients also expose these two Gloas networking limits. Keep
	// checking them independently of the genesis state dimensions.
	if name == "minimal" {
		values["MAX_SIGNED_AGGREGATE_AND_PROOF_SIZE"] = 1462
		values["MAX_ATTESTER_SLASHING_SIZE"] = 131536
	} else {
		values["MAX_SIGNED_AGGREGATE_AND_PROOF_SIZE"] = 16829
		values["MAX_ATTESTER_SLASHING_SIZE"] = 2097616
	}
	out := make(fields, len(values))
	for key, value := range values {
		out[key] = strconv.FormatUint(value, 10)
	}
	return out, nil
}

func readNode(input fs.FS, client string) (node, error) {
	var errs []error
	response := func(endpoint string) fields {
		file := client + "-" + endpoint + ".json"
		body, err := fs.ReadFile(input, file)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		data, err := decodeData(body)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))
		}
		return data
	}
	v := response("version")
	n := node{version: v["version"], genesis: response("genesis"), spec: response("spec")}
	if name, version, _ := strings.Cut(n.version, "/"); v != nil && (name != client || version == "") {
		errs = append(errs, fmt.Errorf("expected %s, got version %q", client, n.version))
	}
	return n, errors.Join(errs...)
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

// A nil source is either inapplicable or already has a read error. An
// empty object still fails for every required field.
func observe(source fields, key, want string, optional bool) (string, bool) {
	if source == nil {
		return "-", true
	}
	if got, ok := source[key]; ok {
		return got, got == want
	}
	return "<missing>", optional
}

// Both clients must match the same value. Keep YAML types for the original
// config and compare unquoted strings on the wire.
func (r *clientReport) compare(want, raw, prysm, lighthouse fields) int {
	keys := maps.Clone(want)
	maps.Copy(keys, raw)
	shared := 0
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		expected, known := want[key]
		if !known {
			r.differences = append(r.differences, difference{key, "<absent>", raw[key], "-", "-"})
			continue
		}
		api, err := strconv.Unquote(expected)
		if err != nil {
			api = expected
		}
		optional := slices.Contains(optionalAPIFields, key)
		// Only Lighthouse currently publishes the EIP-8560 switch.
		y, yok := observe(raw, key, expected, false)
		p, pok := observe(prysm, key, api, optional || key == "ATTESTER_SLASHINGS_DISABLED_EPOCH")
		l, lok := observe(lighthouse, key, api, optional)
		if !yok || !pok || !lok {
			r.differences = append(r.differences, difference{key, expected, y, p, l})
		}
		_, hasP := prysm[key]
		_, hasL := lighthouse[key]
		if hasP && hasL {
			shared++
		}
	}
	return shared
}
