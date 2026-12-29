package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

var ethgen = flag.String("ethgen", "", "path to the ethgen CLI for the live client check")

func TestClientSpecs(t *testing.T) {
	if *ethgen == "" {
		t.Skip("run make client-spec to start Prysm and Lighthouse")
	}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			dir := t.TempDir()
			runEthgen := func(args ...string) {
				t.Helper()
				if output, err := exec.CommandContext(t.Context(), *ethgen, args...).CombinedOutput(); err != nil {
					t.Fatalf("%s ethgen %s: %v\n%s", preset, args[0], err, output)
				}
			}
			runEthgen("init", "--out", dir, "--preset-base", preset, "--chain-id", strconv.Itoa(chainID),
				"--validator-count", strconv.Itoa(validatorCount), "--fork", "gloas",
				"--execution-contracts", "system,utils", "--consensus-param", "SLOT_DURATION_MS="+strconv.Itoa(slotMS))
			runEthgen("generate", "--config", filepath.Join(dir, "genesis.yaml"), "--out", dir)

			cmd := exec.CommandContext(t.Context(), "bash", "clients.sh", preset, dir, forkVersion(hezeFork))
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s collection: %v\n%s", preset, err, output)
			}

			// Even a failed startup can leave useful evidence in the other
			// node's responses and the original config.
			r, err := checkClients(preset, os.DirFS(dir))
			if err != nil {
				t.Errorf("%s: %v", preset, err)
			}
			t.Logf("%s %s %s", preset, r.prysm.version, r.lighthouse.version)
			for _, d := range r.differences {
				t.Errorf("%s %s: expected=%s YAML=%s Prysm=%s Lighthouse=%s", preset, d.key, d.want, d.yaml, d.prysm, d.lighthouse)
			}
			if t.Failed() {
				return
			}
			g := r.prysm.genesis
			t.Logf("%s genesis %s, validators root %s", preset, g["genesis_time"], g["genesis_validators_root"])
			t.Logf("%s checked %d original YAML fields and %d shared spec fields", preset, r.yamlKeys, r.shared)
			t.Logf("%s shared test copy adds HEZE_FORK_VERSION=%s, Heze remains unscheduled", preset, r.prysm.spec["HEZE_FORK_VERSION"])
			for _, key := range []string{
				"CHURN_LIMIT_QUOTIENT_GLOAS",
				"CONSOLIDATION_CHURN_LIMIT_QUOTIENT",
				"MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS",
			} {
				t.Logf("%s %s: Prysm=%s, Lighthouse=%s", preset, key, r.prysm.spec[key], r.lighthouse.spec[key])
			}
		})
	}
}
