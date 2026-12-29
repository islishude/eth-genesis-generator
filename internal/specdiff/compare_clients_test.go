package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestClientExpectations(t *testing.T) {
	for _, tc := range []struct {
		preset, slots, period, delay, window string
		churn, consolidation, activation     string
	}{
		{"minimal", "8", "64", "2", "272", "16", "32", "128000000000"},
		{"mainnet", "32", "256", "64", "33024", "32768", "65536", "256000000000"},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			config := expectedConfig(t, tc.preset, 1700000100)
			want := expectedSpec(t, tc.preset, config)
			checks := fields{
				"PRESET_BASE":                                tc.preset,
				"SLOTS_PER_EPOCH":                            tc.slots,
				"SHARD_COMMITTEE_PERIOD":                     tc.period,
				"MIN_BUILDER_WITHDRAWABILITY_DELAY":          tc.delay,
				"MIN_EPOCHS_FOR_BLOCK_REQUESTS":              tc.window,
				"CHURN_LIMIT_QUOTIENT_GLOAS":                 tc.churn,
				"CONSOLIDATION_CHURN_LIMIT_QUOTIENT":         tc.consolidation,
				"MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS": tc.activation,
				"CONFIG_NAME":                                "devnet",
				"DEPOSIT_CHAIN_ID":                           "754157",
				"MIN_GENESIS_TIME":                           "1700000100",
				"GLOAS_FORK_VERSION":                         "0x070b81ed",
				"GLOAS_FORK_EPOCH":                           "0",
				"GAS_LIMIT_SCHEDULE":                         "[]",
				"SLOT_DURATION_MS":                           "2000",
				"SECONDS_PER_SLOT":                           "2",
				"HEZE_FORK_EPOCH":                            "18446744073709551615",
			}
			for key, v := range checks {
				if want[key] != v {
					t.Errorf("%s = %q, want %q", key, want[key], v)
				}
			}
			if _, ok := config["HEZE_FORK_VERSION"]; ok {
				t.Error("test-only fork version leaked into generator expectations")
			}
			// Model the omissions seen in the pinned APIs independently of
			// the comparator's exceptions. Every other key is required.
			p, l := maps.Clone(want), maps.Clone(want)
			for key := range strings.FieldsSeq(`
				VIEW_FREEZE_CUTOFF_BPS INCLUSION_LIST_SUBMISSION_DUE_BPS PROPOSER_INCLUSION_LIST_CUTOFF_BPS
				EPOCHS_PER_SHUFFLING_PHASE PROPOSER_SELECTION_GAP MAX_REQUEST_INCLUSION_LIST MAX_BYTES_PER_INCLUSION_LIST
			`) {
				delete(p, key)
				delete(l, key)
			}
			delete(p, "ATTESTER_SLASHINGS_DISABLED_EPOCH")
			p["EXTRA"] = "ignored"
			if issues := compareClients(tc.preset, want, p, l); len(issues) != 0 {
				t.Fatal(issues)
			}
			for key, v := range l {
				field := fields{key: v}
				if len(compareClients(tc.preset, field, field, nil)) == 0 {
					t.Errorf("accepted missing Lighthouse %s", key)
				}
				if _, required := p[key]; required && len(compareClients(tc.preset, field, nil, field)) == 0 {
					t.Errorf("accepted missing Prysm %s", key)
				}
			}
		})
	}
}

func TestClientDrift(t *testing.T) {
	want := expectedSpec(t, "minimal", expectedConfig(t, "minimal", 1700000100))
	p, l := maps.Clone(want), maps.Clone(want)
	// A fallback to mainnet is wrong even if both clients agree.
	p["CHURN_LIMIT_QUOTIENT_GLOAS"] = "32768"
	l["CHURN_LIMIT_QUOTIENT_GLOAS"] = "32768"
	p["CONSOLIDATION_CHURN_LIMIT_QUOTIENT"] = "65536"
	delete(l, "MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS")
	delete(p, "MIN_BUILDER_WITHDRAWABILITY_DELAY")
	delete(l, "MIN_BUILDER_WITHDRAWABILITY_DELAY")
	delete(l, "ATTESTER_SLASHINGS_DISABLED_EPOCH")
	p["SLOTS_PER_EPOCH"] = "32"
	l["SLOT_DURATION_MS"] = "6000"
	p["HEZE_FORK_EPOCH"] = "0"
	p["MAX_REQUEST_INCLUSION_LIST"] = "17"
	delete(l, "MAX_REQUEST_INCLUSION_LIST")
	issues := compareClients("minimal", want, p, l)
	for _, msg := range []string{
		"CHURN_LIMIT_QUOTIENT_GLOAS (unexpected value): expected 16, Prysm=32768, Lighthouse=32768",
		"CONSOLIDATION_CHURN_LIMIT_QUOTIENT (clients disagree): expected 32, Prysm=65536, Lighthouse=32",
		"MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS (missing field): expected 128000000000, Prysm=128000000000, Lighthouse=<missing>",
		"MIN_BUILDER_WITHDRAWABILITY_DELAY (missing field): expected 2, Prysm=<missing>, Lighthouse=<missing>",
		"ATTESTER_SLASHINGS_DISABLED_EPOCH (missing field): expected 18446744073709551615, Prysm=18446744073709551615, Lighthouse=<missing>",
		"SLOTS_PER_EPOCH (clients disagree): expected 8, Prysm=32, Lighthouse=8",
		"SLOT_DURATION_MS (clients disagree): expected 2000, Prysm=2000, Lighthouse=6000",
		"HEZE_FORK_EPOCH (clients disagree): expected 18446744073709551615, Prysm=0, Lighthouse=18446744073709551615",
		"MAX_REQUEST_INCLUSION_LIST (unexpected value): expected 16, Prysm=17, Lighthouse=<missing>",
	} {
		if !slices.Contains(issues, "minimal "+msg) {
			t.Errorf("missing %q in %q", msg, issues)
		}
	}
}

func TestBeaconData(t *testing.T) {
	p, err := decodeData([]byte(`{"data":{"X":18446744073709551615,"VERSION":"0X000B81ED","SCHEDULE":[ ]}}`))
	if err != nil {
		t.Fatal(err)
	}
	l, err := decodeData([]byte(`{"data":{"X":"18446744073709551615","VERSION":"0x000b81ed","SCHEDULE":[]}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := fields{"X": "18446744073709551615", "VERSION": "0x000b81ed", "SCHEDULE": "[]"}
	if issues := compareClients("mainnet", want, p, l); len(issues) != 0 {
		t.Error(issues)
	}
	wrong, err := decodeData([]byte(`{"data":{"X":18446744073709551614,"VERSION":"0x0b81ed","SCHEDULE":null}}`))
	if err != nil {
		t.Fatal(err)
	}
	if issues := compareClients("mainnet", want, wrong, l); len(issues) != 3 {
		t.Errorf("missed a precision, hex width or schedule change: %v", issues)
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

func TestWrongGenesis(t *testing.T) {
	want := fields{"genesis_time": "1700000100", "genesis_validators_root": "0x1234", "genesis_fork_version": "0x000b81ed"}
	wrong := maps.Clone(want)
	wrong["genesis_time"] = "1606824023"
	wrong["genesis_validators_root"] = "0xabcd"
	issues := compareClients("mainnet", want, wrong, want)
	if len(issues) != 2 || !strings.Contains(issues[1], "genesis_validators_root") {
		t.Errorf("wrong network with matching fork version: %v", issues)
	}
}
