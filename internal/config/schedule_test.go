package config

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"
)

func TestInvalidForkEpochs(t *testing.T) {
	for _, tc := range []struct{ entries, want string }{
		{"unknown: 1", "unknown"},
		{"capella: 1", "already active"},
		{"deneb: 1", "already active"},
		{"fulu: 1", "requires scheduling electra"},
		{"electra: 2, fulu: 2", "greater than 2"},
		{"electra: 2, fulu: 1", "greater than 2"},
		{"electra: 0", "greater than 0"},
		{"electra: 18446744073709551615", "far future"},
		{"electra: 18446744073709551614", "overflows"},
		{"electra: 48038396025285290", "overflows"}, // Fits before adding the resolved genesis time.
		{"electra: 1, ELECTRA: 2", "duplicate"},
		{"electra: -1", "electra"},
		{"electra: 1.2", "electra"},
		{"electra: null", "electra"},
		{"electra: 18446744073709551616", "electra"},
	} {
		t.Run(tc.entries, func(t *testing.T) {
			cfg := DefaultInitConfig()
			cfg.Consensus.Fork = "deneb"
			err := yaml.Unmarshal(fmt.Appendf(nil, "consensus:\n  fork_epochs: {%s}\n", tc.entries), cfg)
			if err == nil {
				err = cfg.ValidateInit(time.Unix(1700000000, 0))
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestInvalidBlobSchedule(t *testing.T) {
	for _, tc := range []struct{ config, want string }{
		{"blob_schedule: {bpo3: {epoch: 0}}", "unknown consensus.blob_schedule"},
		{"blob_schedule: {null: {epoch: 0}}", "key on line"},
		{"blob_schedule: {&fork bpo1: {epoch: 0}, *fork: {epoch: 4}}", "duplicate consensus.blob_schedule.bpo1"},
		{"blob_schedule: {bpo1: {epoch: 0, limit: 12}}", "unknown field"},
		{"blob_schedule: {bpo1: {max: 20}}", "bpo1.epoch is required"},
		{"blob_schedule: {bpo1: {epoch: 1, epoch: 2}}", "duplicate epoch"},
		{"blob_schedule: {bpo1: {epoch: 1.5}}", "epoch"},
		{"blob_schedule: {bpo1: {epoch: 0, target: -1}}", "target"},
		{"blob_schedule: {bpo1: {epoch: 0, max: null}}", "max"},
		{"blob_schedule: {bpo1: {epoch: 0, max: 0}}", "between 1 and 4096"},
		{"blob_schedule: {bpo2: {epoch: 0, max: 4097}}", "between 1 and 4096"},
		{"blob_schedule: {bpo1: {epoch: 0, target: 18446744073709551615}}", "exceeds max 15"},
		{"blob_schedule: {bpo2: {epoch: 0, base_fee_update_fraction: 0}}", "must be positive"},
		{"fork: fulu, blob_schedule: {bpo1: {epoch: 48038396025285290}}", "overflows"},
		{"blob_schedule: {bpo1: {epoch: 0}, bpo2: {epoch: 0}}", "greater than bpo1"},
		{"fork: fulu, blob_schedule: {bpo2: {epoch: 1}, bpo1: {epoch: 2}}", "greater than bpo1"},
		{"fork: electra, blob_schedule: {bpo1: {epoch: 2}}", "requires fulu"},
		{"fork: electra, fork_epochs: {fulu: 2}, blob_schedule: {bpo2: {epoch: 1}}", "requires fulu"},
		{"fork: fulu, fork_epochs: {gloas: 3}, blob_schedule: {bpo2: {epoch: 4}}", "after gloas"},
		{"fork: gloas, blob_schedule: {bpo1: {epoch: 1}}", "after gloas"},
	} {
		t.Run(tc.config, func(t *testing.T) {
			cfg := DefaultInitConfig()
			err := yaml.Unmarshal(fmt.Appendf(nil, "consensus: {%s}\n", tc.config), cfg)
			if err == nil {
				err = cfg.ValidateInit(time.Unix(1700000000, 0))
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}
