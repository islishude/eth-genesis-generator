package main

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestConfigDiff(t *testing.T) {
	before, err := parse([]byte(`
PRESET_BASE: "minimal"
VERSION: 0x00000001
REMOVED: 42
BIG: 58750000000000000000000
SCHEDULE:
  - EPOCH: 2
    LIMIT: 15
  - EPOCH: 4
    LIMIT: 21
GAS_LIMIT_SCHEDULE: [{EPOCH: 2, GAS_LIMIT: 100}]
`))
	if err != nil {
		t.Fatal(err)
	}
	after, err := parse([]byte(`
# Ignore comments, key order and schedule entry order.
SCHEDULE: [{LIMIT: 21, EPOCH: 4}, {LIMIT: 15, EPOCH: 2}]
GAS_LIMIT_SCHEDULE: [{GAS_LIMIT: 200, EPOCH: 2}]
BIG: 58750000000000000000001
ADDED: 18446744073709551615
VERSION: 0x01
PRESET_BASE: minimal
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"minimal added ADDED = 18446744073709551615",
		"minimal changed BIG = 58750000000000000000000 -> 58750000000000000000001",
		`minimal changed GAS_LIMIT_SCHEDULE = [{"EPOCH": 2, "GAS_LIMIT": 100}] -> [{"EPOCH": 2, "GAS_LIMIT": 200}]`,
		"minimal removed REMOVED = 42",
		"minimal changed VERSION = 0x00000001 -> 0x01",
	}
	if got := diff("minimal", before, after); !slices.Equal(got, want) {
		t.Fatalf("diff = %q, want %q", got, want)
	}
}

func TestCompareBothUpstreamConfigs(t *testing.T) {
	pinned, err := fs.Sub(snapshots, "testdata/"+version+"/configs")
	if err != nil {
		t.Fatal(err)
	}
	changes, err := compare(pinned)
	if err != nil || len(changes) != 0 {
		t.Fatalf("identical release: changes %v, err %v", changes, err)
	}

	release := fstest.MapFS{}
	for _, preset := range []string{"mainnet", "minimal"} {
		name := preset + ".yaml"
		data, err := fs.ReadFile(pinned, name)
		if err != nil {
			t.Fatal(err)
		}
		release[name] = &fstest.MapFile{Data: append(data, []byte("\nNEW_FIELD: 1\n")...)}
	}
	changes, err = compare(release)
	want := []string{"mainnet added NEW_FIELD = 1", "minimal added NEW_FIELD = 1"}
	if err != nil || !slices.Equal(changes, want) {
		t.Fatalf("changes %v, err %v, want %v", changes, err, want)
	}
	for _, tc := range []struct{ broken, valid string }{
		{"mainnet", "minimal"},
		{"minimal", "mainnet"},
	} {
		broken := maps.Clone(release)
		broken[tc.broken+".yaml"] = &fstest.MapFile{Data: []byte("BLOB_SCHEDULE: [")}
		var stdout, stderr strings.Builder
		code := run(broken, &stdout, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), tc.broken) {
			t.Errorf("invalid %s: exit %d, stderr %q", tc.broken, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.valid+" added NEW_FIELD = 1") || strings.Contains(stdout.String(), "No configuration changes.") {
			t.Errorf("invalid %s: unexpected report %q", tc.broken, stdout.String())
		}
	}
	delete(release, "minimal.yaml")
	if changes, err := compare(release); !errors.Is(err, fs.ErrNotExist) || !slices.Equal(changes, want[:1]) {
		t.Errorf("missing minimal: changes %v, err %v", changes, err)
	}
	delete(release, "mainnet.yaml")
	_, err = compare(release)
	if err == nil || !strings.Contains(err.Error(), "mainnet.yaml") || !strings.Contains(err.Error(), "minimal.yaml") {
		t.Errorf("expected both missing files in error, got %v", err)
	}
}

func TestCollectionTags(t *testing.T) {
	for _, tc := range []struct{ input, tag string }{
		{"BLOB_SCHEDULE: !!omap []", "!!omap"},
		{"GAS_LIMIT_SCHEDULE: [!!set {EPOCH: null}]", "!!set"},
		{"!!set {PRESET_BASE: null}", "!!set"},
	} {
		if _, err := parse([]byte(tc.input)); err == nil || !strings.Contains(err.Error(), tc.tag) {
			t.Errorf("expected error naming %s for %q, got %v", tc.tag, tc.input, err)
		}
	}

	got, err := parse([]byte("!!map {BLOB_SCHEDULE: !!seq [!!map {EPOCH: 4}]}"))
	if err != nil || got["BLOB_SCHEDULE"] != `[{"EPOCH": 4}]` {
		t.Fatalf("explicit map and sequence tags: got %v, err %v", got, err)
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, input := range []string{"", "{}", "[]", "X: 1\nX: 2", "X: 1\n---\nY: 2", "X: [{A: 1, A: 2}]"} {
		if _, err := parse([]byte(input)); err == nil {
			t.Errorf("accepted invalid config %q", input)
		}
	}
}

func TestDistinctYAMLValues(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"16", "!!float 16"},
		{"[]", "\n  -\n"},
		{"[{EPOCH: 4, LIMIT: 21}]", "[{'EPOCH: 4, LIMIT': 21}]"},
	} {
		before, err := parse([]byte("FIELD: " + tc.before))
		if err != nil {
			t.Fatal(err)
		}
		after, err := parse([]byte("FIELD: " + tc.after))
		if err != nil {
			t.Fatal(err)
		}
		if changes := diff("minimal", before, after); len(changes) != 1 {
			t.Errorf("missed change from %q to %q", tc.before, tc.after)
		}
	}
}
