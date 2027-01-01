package main

import (
	"bytes"
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/islishude/eth-genesis-generator/internal/config"
	"github.com/islishude/eth-genesis-generator/internal/consensus"
)

func responseFile(t *testing.T, data fields) *fstest.MapFile {
	t.Helper()
	body, err := json.Marshal(map[string]fields{"data": data})
	if err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: body}
}

// Model the two APIs from the rendered config, independently of the checker's
// baseline and exceptions. No validator data or recorded node output needed.
func clientFixture(t *testing.T, preset string) fstest.MapFS {
	t.Helper()
	cfg := config.DefaultInitConfig()
	cfg.Network.ChainID = 754157
	cfg.Network.GenesisTime = 1700000100
	cfg.Consensus.PresetBase = preset
	cfg.Consensus.Params = config.ConsensusParams{"SLOT_DURATION_MS": 2000}
	raw, err := consensus.RenderConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ssz, err := clientPreset(preset)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range spec {
		spec[k] = strings.Trim(v, `"`)
	}
	// Pin the API keys independently of the checker's preset comparison.
	for key := range strings.FieldsSeq(`
		EPOCHS_PER_ETH1_VOTING_PERIOD EPOCHS_PER_HISTORICAL_VECTOR EPOCHS_PER_SLASHINGS_VECTOR
		EPOCHS_PER_SYNC_COMMITTEE_PERIOD INACTIVITY_PENALTY_QUOTIENT MAX_ATTESTER_SLASHING_SIZE
		MAX_BUILDERS_PER_WITHDRAWALS_SWEEP MAX_COMMITTEES_PER_SLOT MAX_PENDING_PARTIALS_PER_WITHDRAWALS_SWEEP
		MAX_SIGNED_AGGREGATE_AND_PROOF_SIZE MAX_VALIDATORS_PER_WITHDRAWALS_SWEEP MAX_WITHDRAWALS_PER_PAYLOAD
		MIN_SLASHING_PENALTY_QUOTIENT PENDING_CONSOLIDATIONS_LIMIT PENDING_PARTIAL_WITHDRAWALS_LIMIT
		PROPORTIONAL_SLASHING_MULTIPLIER PTC_SIZE SHUFFLE_ROUND_COUNT SLOTS_PER_EPOCH
		SLOTS_PER_HISTORICAL_ROOT SYNC_COMMITTEE_SIZE TARGET_COMMITTEE_SIZE UPDATE_TIMEOUT
	`) {
		spec[key] = ssz[key]
	}
	spec["HEZE_FORK_VERSION"] = "0x080b81ed"
	spec["HEZE_FORK_EPOCH"] = "18446744073709551615"
	for key := range strings.FieldsSeq(`
		VIEW_FREEZE_CUTOFF_BPS INCLUSION_LIST_SUBMISSION_DUE_BPS PROPOSER_INCLUSION_LIST_CUTOFF_BPS
		EPOCHS_PER_SHUFFLING_PHASE PROPOSER_SELECTION_GAP MAX_REQUEST_INCLUSION_LIST MAX_BYTES_PER_INCLUSION_LIST
	`) {
		delete(spec, key)
	}
	prysm := maps.Clone(spec)
	delete(prysm, "ATTESTER_SLASHINGS_DISABLED_EPOCH")
	genesis := fields{"genesis_time": "1700000100", "genesis_validators_root": "0x1234", "genesis_fork_version": "0x000b81ed"}
	return fstest.MapFS{
		"manifest.json": {Data: []byte(`{"chain_id":754157,"state_version":"gloas","validator_count":64,
			"genesis_time":1700000100,"genesis_validators_root":"0x1234","genesis_fork_version":"0x000b81ed"}`)},
		"consensus/config.yaml":   {Data: []byte(raw)},
		"Prysm-version.json":      responseFile(t, fields{"version": "Prysm/test"}),
		"Lighthouse-version.json": responseFile(t, fields{"version": "Lighthouse/test"}),
		"Prysm-genesis.json":      responseFile(t, genesis),
		"Lighthouse-genesis.json": responseFile(t, genesis),
		"Prysm-spec.json":         responseFile(t, prysm),
		"Lighthouse-spec.json":    responseFile(t, spec),
	}
}

func TestClientExpectations(t *testing.T) {
	for _, tc := range []struct {
		preset, slots, churn, consolidation, activation string
		aggregateSize, slashingSize                     string
	}{
		{"minimal", "8", "16", "32", "128000000000", "1462", "131536"},
		{"mainnet", "32", "32768", "65536", "256000000000", "16829", "2097616"},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			files := clientFixture(t, tc.preset)
			r, err := checkClients(tc.preset, files)
			if err != nil || len(r.differences) != 0 || r.yamlKeys != 100 || r.shared != len(r.prysm.spec) {
				t.Fatalf("got %d YAML and %d shared spec fields, differences %v, error %v", r.yamlKeys, r.shared, r.differences, err)
			}
			s := r.prysm.spec
			if s["SLOTS_PER_EPOCH"] != tc.slots || s["CHURN_LIMIT_QUOTIENT_GLOAS"] != tc.churn ||
				s["CONSOLIDATION_CHURN_LIMIT_QUOTIENT"] != tc.consolidation || s["MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS"] != tc.activation {
				t.Error("unexpected preset constants or Gloas limits")
			}
			if s["MAX_SIGNED_AGGREGATE_AND_PROOF_SIZE"] != tc.aggregateSize || s["MAX_ATTESTER_SLASHING_SIZE"] != tc.slashingSize {
				t.Error("unexpected client networking limits")
			}
			for client, spec := range map[string]fields{"Prysm": r.prysm.spec, "Lighthouse": r.lighthouse.spec} {
				want := maps.Clone(spec)
				empty := maps.Clone(files)
				empty[client+"-spec.json"] = responseFile(t, fields{})
				r, err := checkClients(tc.preset, empty)
				if err != nil {
					t.Fatal(err)
				}
				for _, d := range r.differences {
					if _, ok := want[d.key]; !ok {
						t.Errorf("unexpected missing %s field %s", client, d.key)
					}
					delete(want, d.key)
				}
				if len(want) != 0 {
					t.Errorf("unchecked %s fields: %v", client, slices.Sorted(maps.Keys(want)))
				}
			}
		})
	}
}

func TestClientDrift(t *testing.T) {
	files := clientFixture(t, "minimal")
	before, err := checkClients("minimal", files)
	if err != nil {
		t.Fatal(err)
	}
	raw := files["consensus/config.yaml"]
	raw.Data = append(raw.Data, "HEZE_FORK_VERSION: 0x080b81ed\n"...)
	p, l := before.prysm.spec, before.lighthouse.spec
	p["CHURN_LIMIT_QUOTIENT_GLOAS"], l["CHURN_LIMIT_QUOTIENT_GLOAS"] = "32768", "32768"
	p["CONSOLIDATION_CHURN_LIMIT_QUOTIENT"] = "65536"
	delete(l, "MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS")
	delete(p, "MIN_BUILDER_WITHDRAWABILITY_DELAY")
	delete(l, "MIN_BUILDER_WITHDRAWABILITY_DELAY")
	delete(l, "ATTESTER_SLASHINGS_DISABLED_EPOCH")
	p["SLOTS_PER_EPOCH"] = "32"
	l["SLOT_DURATION_MS"] = "6000"
	p["EXTRA"] = "ignored"
	p["HEZE_FORK_VERSION"] = "0x08000000"
	p["HEZE_FORK_EPOCH"] = "0"
	p["MAX_REQUEST_INCLUSION_LIST"] = "17"
	files["Prysm-spec.json"] = responseFile(t, p)
	files["Lighthouse-spec.json"] = responseFile(t, l)
	files["Prysm-genesis.json"] = responseFile(t, fields{
		"genesis_time": "1606824023", "genesis_validators_root": "0xabcd", "genesis_fork_version": "0x000b81ed",
	})
	r, err := checkClients("minimal", files)
	if err != nil {
		t.Fatal(err)
	}
	const future = "18446744073709551615"
	want := []difference{
		{"genesis_time", "1700000100", "-", "1606824023", "1700000100"},
		{"genesis_validators_root", "0x1234", "-", "0xabcd", "0x1234"},
		{"ATTESTER_SLASHINGS_DISABLED_EPOCH", future, future, "<missing>", "<missing>"},
		{"CHURN_LIMIT_QUOTIENT_GLOAS", "16", "16", "32768", "32768"},
		{"CONSOLIDATION_CHURN_LIMIT_QUOTIENT", "32", "32", "65536", "32"},
		{"HEZE_FORK_VERSION", "<absent>", "0x080b81ed", "-", "-"},
		{"MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS", "128000000000", "128000000000", "128000000000", "<missing>"},
		{"MAX_REQUEST_INCLUSION_LIST", "16", "16", "17", "<missing>"},
		{"MIN_BUILDER_WITHDRAWABILITY_DELAY", "2", "2", "<missing>", "<missing>"},
		{"SLOT_DURATION_MS", "2000", "2000", "2000", "6000"},
		{"HEZE_FORK_EPOCH", future, "-", "0", future},
		{"HEZE_FORK_VERSION", "0x080b81ed", "-", "0x08000000", "0x080b81ed"},
		{"SLOTS_PER_EPOCH", "8", "-", "32", "8"},
	}
	if !slices.Equal(r.differences, want) {
		t.Errorf("got %v\nwant %v", r.differences, want)
	}
}

func TestInvalidManifest(t *testing.T) {
	files := clientFixture(t, "minimal")
	files["manifest.json"].Data = []byte(`{"chain_id":1,"state_version":"fulu","validator_count":2,"genesis_fork_version":"0x00000000"}`)
	raw := files["consensus/config.yaml"]
	raw.Data = bytes.Replace(raw.Data, []byte("CHURN_LIMIT_QUOTIENT_GLOAS: 16"), nil, 1)
	r, err := checkClients("minimal", files)
	for _, part := range []string{
		"chain_id: expected 754157, got 1", "state_version: expected gloas, got fulu",
		"validator_count: expected 64, got 2", "genesis_fork_version: expected 0x000b81ed, got 0x00000000",
		"genesis_time: expected", "genesis_validators_root: expected",
	} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("missing %q in %v", part, err)
		}
	}
	want := []difference{{"CHURN_LIMIT_QUOTIENT_GLOAS", "16", "<missing>", "16", "16"}}
	if !slices.Equal(r.differences, want) {
		t.Errorf("got %v, want %v", r.differences, want)
	}
}

func TestPartialCollection(t *testing.T) {
	files := clientFixture(t, "minimal")
	delete(files, "manifest.json")
	delete(files, "Prysm-spec.json")
	files["Prysm-version.json"] = files["Lighthouse-version.json"]
	files["Prysm-genesis.json"] = &fstest.MapFile{Data: []byte(`{"data":null}`)}
	raw := files["consensus/config.yaml"]
	raw.Data = bytes.Replace(raw.Data, []byte("CHURN_LIMIT_QUOTIENT_GLOAS: 16"), nil, 1)
	r, err := checkClients("minimal", files)
	for _, part := range []string{"manifest.json", "Prysm-spec.json", "expected Prysm", "Prysm-genesis.json"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("missing %s error in %v", part, err)
		}
	}
	want := difference{"CHURN_LIMIT_QUOTIENT_GLOAS", "16", "<missing>", "-", "16"}
	if !slices.Equal(r.differences, []difference{want}) {
		t.Errorf("got %v, want only %v", r.differences, want)
	}
}

func TestBeaconData(t *testing.T) {
	want := fields{"X": "18446744073709551615", "VERSION": "0x000b81ed", "SCHEDULE": "[]"}
	for _, body := range []string{
		`{"data":{"X":18446744073709551615,"VERSION":"0X000B81ED","SCHEDULE":[ ]}}`,
		`{"data":{"X":"18446744073709551615","VERSION":"0x000b81ed","SCHEDULE":[]}}`,
	} {
		if got, err := decodeData([]byte(body)); err != nil || !maps.Equal(got, want) {
			t.Errorf("got %v, error %v, want %v", got, err, want)
		}
	}
	wrong, err := decodeData([]byte(`{"data":{"X":18446744073709551614,"VERSION":"0x0b81ed","SCHEDULE":null}}`))
	if err != nil {
		t.Fatal(err)
	}
	var r clientReport
	r.compare(want, nil, wrong, want)
	if len(r.differences) != 3 {
		t.Errorf("missed a precision, hex width or schedule change: %v", r.differences)
	}
	for _, invalid := range []string{
		`{}`, `{"data":null}`, `{"data":[]}`, `{"data":{}`, `{"data":{}} {}`,
		`{"data":{"X":1},"data":{"X":2}}`, `{"data":{"X":1,"X":2}}`,
	} {
		if _, err := decodeData([]byte(invalid)); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
}
