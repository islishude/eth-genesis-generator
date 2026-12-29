package config

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"
)

func TestConsensusTimeOverrides(t *testing.T) {
	// The supported names, order, and preset values are part of the config contract.
	wantDefaults := []timeDefault{
		{"SECONDS_PER_SLOT", 12, 6},
		{"SLOT_DURATION_MS", 12000, 6000},
		{"SECONDS_PER_ETH1_BLOCK", 14, 14},
		{"MIN_VALIDATOR_WITHDRAWABILITY_DELAY", 256, 256},
		{"SHARD_COMMITTEE_PERIOD", 256, 64},
		{"ETH1_FOLLOW_DISTANCE", 2048, 16},
		{"PROPOSER_REORG_CUTOFF_BPS", 1667, 1667},
		{"ATTESTATION_DUE_BPS", 3333, 3333},
		{"AGGREGATE_DUE_BPS", 6667, 6667},
		{"SYNC_MESSAGE_DUE_BPS", 3333, 3333},
		{"CONTRIBUTION_DUE_BPS", 6667, 6667},
		{"MIN_BUILDER_WITHDRAWABILITY_DELAY", 64, 2},
		{"ATTESTATION_DUE_BPS_GLOAS", 2500, 2500},
		{"AGGREGATE_DUE_BPS_GLOAS", 5000, 5000},
		{"SYNC_MESSAGE_DUE_BPS_GLOAS", 2500, 2500},
		{"CONTRIBUTION_DUE_BPS_GLOAS", 5000, 5000},
		{"PAYLOAD_DUE_BPS", 5000, 5000},
		{"PAYLOAD_ATTESTATION_DUE_BPS", 7500, 7500},
		{"VIEW_FREEZE_CUTOFF_BPS", 7500, 7500},
		{"INCLUSION_LIST_SUBMISSION_DUE_BPS", 6667, 6667},
		{"PROPOSER_INCLUSION_LIST_CUTOFF_BPS", 9167, 9167},
	}
	for _, d := range wantDefaults {
		value := uint64(1)
		if d.name == "SLOT_DURATION_MS" {
			value = 1000
		}
		for _, preset := range []string{"mainnet", "minimal"} {
			c := ConsensusConfig{Params: ConsensusParams{d.name: value}, PresetBase: preset}
			timing, err := c.ResolveTiming()
			if err != nil {
				t.Fatal(err)
			}
			params := timing.Parameters
			if len(params) != len(wantDefaults) {
				t.Fatalf("got %d time parameters, want %d", len(params), len(wantDefaults))
			}
			for i, p := range params {
				def := wantDefaults[i]
				want := def.mainnet
				if preset == "minimal" {
					want = def.minimal
				}
				switch {
				case p.Name == d.name:
					want = value
				case p.Name == "SECONDS_PER_SLOT" && d.name == "SLOT_DURATION_MS":
					want = 1
				case p.Name == "SLOT_DURATION_MS" && d.name == "SECONDS_PER_SLOT":
					want = 1000
				}
				if p.Name != def.name || p.Value != want {
					t.Fatalf("%s override %s: got %+v, want %s=%d", preset, d.name, p, def.name, want)
				}
			}
		}
	}
}

func TestConsensusParamInputs(t *testing.T) {
	for _, tc := range []struct{ entries, badKey string }{
		{"SECONDS_PER_SLOT: 4, SLOT_DURATION_MS: 4000", ""},
		{"SECONDS_PER_SLOT: 08, SLOT_DURATION_MS: 8000", ""},
		{"SECONDS_PER_SLOT: &duration 4, SECONDS_PER_ETH1_BLOCK: *duration", ""},
		{"&SECONDS_PER_SLOT ETH1_FOLLOW_DISTANCE: 1, *SECONDS_PER_SLOT: 2", "duplicate consensus.params.ETH1_FOLLOW_DISTANCE"},
		{"SECONDS_PER_SLOT: !!float 8", "SECONDS_PER_SLOT"},
		{"SECONDS_PER_SLOT: \"8\"", "SECONDS_PER_SLOT"},
		{"ATTESTATION_DUE_BPS: 0, ATTESTATION_DUE_BPS_GLOAS: 10000, ETH1_FOLLOW_DISTANCE: 0", ""},
		{"SECONDS_PER_SLOT: 18446744073709551", ""},
		{"SECONDS_PER_SLOT: 3, SLOT_DURATION_MS: 4000", "SECONDS_PER_SLOT"},
		{"SECONDS_PER_SLOT: 18446744073709552", "SECONDS_PER_SLOT"},
		{"SECONDS_PER_SLOT: 0", "SECONDS_PER_SLOT"},
		{"SLOT_DURATION_MS: 0", "SLOT_DURATION_MS"},
		{"SLOT_DURATION_MS: 1500", "SLOT_DURATION_MS"},
		{"MIN_VALIDATOR_WITHDRAWABILITY_DELAY: 18446744073709551615", "MIN_VALIDATOR_WITHDRAWABILITY_DELAY"},
		{"SECONDS_PER_ETH1_BLOCK: 0", "SECONDS_PER_ETH1_BLOCK"},
		{"ATTESTATION_DUE_BPS_GLOAS: 10001", "ATTESTATION_DUE_BPS_GLOAS"},
		{"SECONDS_PER_SLOT: 1, SECONDS_PER_SLOT: 2", "SECONDS_PER_SLOT"},
		{"seconds_per_slot: 2", "seconds_per_slot"},
		{"ETH1_FOLLOW_DISTANCE: 18446744073709551616", "ETH1_FOLLOW_DISTANCE"},
		{"ETH1_FOLLOW_DISTANCE: 1.5", "ETH1_FOLLOW_DISTANCE"},
		{"ETH1_FOLLOW_DISTANCE: null", "ETH1_FOLLOW_DISTANCE"},
		{"ETH1_FOLLOW_DISTANCE: -1", "ETH1_FOLLOW_DISTANCE"},
	} {
		t.Run(tc.entries, func(t *testing.T) {
			cfg := DefaultInitConfig()
			err := yaml.Unmarshal(fmt.Appendf(nil, "consensus:\n  params: {%s}\n", tc.entries), cfg)
			if err == nil {
				err = cfg.ValidateInit(time.Unix(1700000000, 0))
			}
			if tc.badKey == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.badKey) {
				t.Fatalf("want error naming %s, got %v", tc.badKey, err)
			}
		})
	}
}
