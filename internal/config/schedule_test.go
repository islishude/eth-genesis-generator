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
