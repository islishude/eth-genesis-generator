package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/islishude/eth-genesis-generator/internal/config"
	"github.com/islishude/eth-genesis-generator/internal/consensus"
)

// Every upstream key belongs to exactly one group. Keep the lists explicit so
// even a new field that happens to match the generator needs review.
var constants = strings.Fields(`
	PRESET_BASE TERMINAL_BLOCK_HASH TERMINAL_BLOCK_HASH_ACTIVATION_EPOCH
	INACTIVITY_SCORE_BIAS INACTIVITY_SCORE_RECOVERY_RATE EJECTION_BALANCE
	MIN_PER_EPOCH_CHURN_LIMIT CHURN_LIMIT_QUOTIENT MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT
	MIN_PER_EPOCH_CHURN_LIMIT_ELECTRA MAX_PER_EPOCH_ACTIVATION_EXIT_CHURN_LIMIT
	CHURN_LIMIT_QUOTIENT_GLOAS CONSOLIDATION_CHURN_LIMIT_QUOTIENT MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS
	PROPOSER_SCORE_BOOST REORG_HEAD_WEIGHT_THRESHOLD REORG_PARENT_WEIGHT_THRESHOLD REORG_MAX_EPOCHS_SINCE_FINALIZATION
	MAX_PAYLOAD_SIZE MAX_REQUEST_BLOCKS EPOCHS_PER_SUBNET_SUBSCRIPTION ATTESTATION_PROPAGATION_SLOT_RANGE
	MAXIMUM_GOSSIP_CLOCK_DISPARITY MESSAGE_DOMAIN_INVALID_SNAPPY MESSAGE_DOMAIN_VALID_SNAPPY
	SUBNETS_PER_NODE ATTESTATION_SUBNET_COUNT ATTESTATION_SUBNET_EXTRA_BITS
	MAX_REQUEST_BLOCKS_DENEB MIN_EPOCHS_FOR_BLOB_SIDECARS_REQUESTS BLOB_SIDECAR_SUBNET_COUNT MAX_BLOBS_PER_BLOCK
	BLOB_SIDECAR_SUBNET_COUNT_ELECTRA MAX_BLOBS_PER_BLOCK_ELECTRA
	NUMBER_OF_CUSTODY_GROUPS DATA_COLUMN_SIDECAR_SUBNET_COUNT SAMPLES_PER_SLOT CUSTODY_REQUIREMENT
	VALIDATOR_CUSTODY_REQUIREMENT BALANCE_PER_ADDITIONAL_CUSTODY_GROUP MIN_EPOCHS_FOR_DATA_COLUMN_SIDECARS_REQUESTS
	MAX_REQUEST_PAYLOADS MIN_TRANSACTION_GAS MAX_REQUEST_INCLUSION_LIST CONFIRMATION_BYZANTINE_THRESHOLD
`)

// With no consensus.params overrides, these must equal the selected preset.
var timingDefaults = strings.Fields(`
	SLOT_DURATION_MS SECONDS_PER_ETH1_BLOCK MIN_VALIDATOR_WITHDRAWABILITY_DELAY SHARD_COMMITTEE_PERIOD
	ETH1_FOLLOW_DISTANCE PROPOSER_REORG_CUTOFF_BPS ATTESTATION_DUE_BPS AGGREGATE_DUE_BPS
	SYNC_MESSAGE_DUE_BPS CONTRIBUTION_DUE_BPS MIN_BUILDER_WITHDRAWABILITY_DELAY
	ATTESTATION_DUE_BPS_GLOAS AGGREGATE_DUE_BPS_GLOAS SYNC_MESSAGE_DUE_BPS_GLOAS
	CONTRIBUTION_DUE_BPS_GLOAS PAYLOAD_DUE_BPS PAYLOAD_ATTESTATION_DUE_BPS
`)

var devnetDefaults = fields{
	// Local PoS genesis uses a fixed test time and prefilled validators.
	"CONFIG_NAME":                        `"devnet"`,
	"TERMINAL_TOTAL_DIFFICULTY":          "0",
	"MIN_GENESIS_ACTIVE_VALIDATOR_COUNT": "64",
	"MIN_GENESIS_TIME":                   "1700000100",
	"GENESIS_DELAY":                      "0",

	// Fork versions use the local chain ID. All supported forks start at genesis.
	"GENESIS_FORK_VERSION":   "0x00007e7e",
	"ALTAIR_FORK_VERSION":    "0x01007e7e",
	"ALTAIR_FORK_EPOCH":      "0",
	"BELLATRIX_FORK_VERSION": "0x02007e7e",
	"BELLATRIX_FORK_EPOCH":   "0",
	"CAPELLA_FORK_VERSION":   "0x03007e7e",
	"CAPELLA_FORK_EPOCH":     "0",
	"DENEB_FORK_VERSION":     "0x04007e7e",
	"DENEB_FORK_EPOCH":       "0",
	"ELECTRA_FORK_VERSION":   "0x05007e7e",
	"ELECTRA_FORK_EPOCH":     "0",
	"FULU_FORK_VERSION":      "0x06007e7e",
	"FULU_FORK_EPOCH":        "0",
	"GLOAS_FORK_VERSION":     "0x07007e7e",
	"GLOAS_FORK_EPOCH":       "0",

	// EIP-8560 activates independently of Gloas. Epoch 501248 is specific
	// to Ethereum mainnet, and local chains have no activation scheduled.
	"ATTESTER_SLASHINGS_DISABLED_EPOCH": "18446744073709551615",

	// Deposits target the local execution network and its bundled contract.
	"DEPOSIT_CHAIN_ID":         "32382",
	"DEPOSIT_NETWORK_ID":       "32382",
	"DEPOSIT_CONTRACT_ADDRESS": `"0x4242424242424242424242424242424242424242"`,

	// Local chains do not inherit public network blob or gas limit changes.
	"BLOB_SCHEDULE":      "[]",
	"GAS_LIMIT_SCHEDULE": "[]",
}

// ethgen supports forks through Gloas. Omit only the named later forks
// and the parameters specific to those forks.
var unsupported = strings.Fields(`
	HEZE_FORK_VERSION HEZE_FORK_EPOCH
	IZAR_FORK_VERSION IZAR_FORK_EPOCH UNREGISTERED_VALIDATOR_WITHDRAWABILITY_DELAY
	CORE_SIZE ORBIT_SIZE ATTESTATION_SUBNET_COUNT_IZAR SUBNETS_PER_NODE_IZAR
	EIP7805_FORK_VERSION EIP7805_FORK_EPOCH INCLUSION_LIST_DUE_BPS
	MIN_SLOTS_FOR_INCLUSION_LISTS_REQUESTS MAX_TRANSACTIONS_BYTES_PER_INCLUSION_LIST
	EIP8198_FORK_VERSION EIP8198_FORK_EPOCH SLOT_DURATION_MS_EIP8198 MIN_BLOB_DATA_RETENTION_MS
`)

// These client compatibility fields are absent upstream. Check their exact
// defaults too, including derived values no longer in the upstream YAML.
func clientDefaults(preset string) fields {
	extra := fields{
		"SECONDS_PER_SLOT":                  "12",
		"MIN_EPOCHS_FOR_BLOCK_REQUESTS":     "33024",
		"ATTESTATION_SUBNET_PREFIX_BITS":    "6",
		"MAX_REQUEST_BLOB_SIDECARS":         "768",
		"MAX_REQUEST_BLOB_SIDECARS_ELECTRA": "1152",
		"MAX_REQUEST_DATA_COLUMN_SIDECARS":  "16384",
		// Preserve existing timing overrides and older inclusion list names.
		"VIEW_FREEZE_CUTOFF_BPS":             "7500",
		"INCLUSION_LIST_SUBMISSION_DUE_BPS":  "6667",
		"PROPOSER_INCLUSION_LIST_CUTOFF_BPS": "9167",
		"EPOCHS_PER_SHUFFLING_PHASE":         "256",
		"PROPOSER_SELECTION_GAP":             "2",
		"MAX_BYTES_PER_INCLUSION_LIST":       "8192",
	}
	if preset == "minimal" {
		extra["SECONDS_PER_SLOT"] = "6"
		extra["MIN_EPOCHS_FOR_BLOCK_REQUESTS"] = "272"
	}
	return extra
}

func expectedDefaults(preset string, upstream fields) (fields, []string) {
	unclassified := maps.Clone(upstream)
	var issues []string
	take := func(key string) string {
		v, ok := unclassified[key]
		if !ok {
			issues = append(issues, fmt.Sprintf("%s %s missing upstream or classified twice", preset, key))
		}
		delete(unclassified, key)
		return v
	}
	want := clientDefaults(preset)
	for key := range want {
		if _, ok := upstream[key]; ok {
			issues = append(issues, fmt.Sprintf("%s %s is now upstream, review compatibility rule", preset, key))
		}
	}
	for _, key := range slices.Concat(constants, timingDefaults) {
		want[key] = take(key)
	}
	for key, expected := range devnetDefaults {
		take(key)
		want[key] = expected
	}
	for _, key := range unsupported {
		take(key)
	}
	for key, v := range unclassified {
		issues = append(issues, fmt.Sprintf("%s unclassified upstream %s = %s", preset, key, v))
	}
	slices.Sort(issues)
	return want, issues
}

func checkDefaults(preset string, upstream, generated fields) []string {
	want, issues := expectedDefaults(preset, upstream)
	return append(issues, diff(preset, want, generated)...)
}

func renderedDefaults(t *testing.T, preset string) (fields, fields) {
	t.Helper()
	upstream, err := baseline(preset)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultInitConfig()
	cfg.Network.GenesisTime = 1700000100
	cfg.Consensus.PresetBase = preset
	raw, err := consensus.RenderConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Inspect config.yaml before any client or genesis loader supplies defaults.
	got, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return upstream, got
}

func TestConsensusConfigDefaults(t *testing.T) {
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			upstream, got := renderedDefaults(t, preset)
			for _, issue := range checkDefaults(preset, upstream, got) {
				t.Error(issue)
			}
		})
	}
}

func TestDetectConfigDrift(t *testing.T) {
	upstream, got := renderedDefaults(t, "minimal")
	upstream["NEW_FORK_EPOCH"] = "7"
	got["NEW_FORK_EPOCH"] = "7"
	delete(got, "CHURN_LIMIT_QUOTIENT_GLOAS")
	got["MIN_BUILDER_WITHDRAWABILITY_DELAY"] = "4096"
	got["GLOAS_FORK_EPOCH"] = "4"
	got["ATTESTER_SLASHINGS_DISABLED_EPOCH"] = "501248"
	got["SECONDS_PER_SLOT"] = "12"
	got["HEZE_FORK_EPOCH"] = "0"
	got["EXTRA"] = "3"

	issues := checkDefaults("minimal", upstream, got)
	for _, want := range []string{
		"minimal unclassified upstream NEW_FORK_EPOCH = 7",
		"minimal removed CHURN_LIMIT_QUOTIENT_GLOAS = 16",
		"minimal changed MIN_BUILDER_WITHDRAWABILITY_DELAY = 2 -> 4096",
		"minimal changed GLOAS_FORK_EPOCH = 0 -> 4",
		"minimal changed ATTESTER_SLASHINGS_DISABLED_EPOCH = 18446744073709551615 -> 501248",
		"minimal changed SECONDS_PER_SLOT = 6 -> 12",
		"minimal added HEZE_FORK_EPOCH = 0",
		"minimal added EXTRA = 3",
	} {
		if !slices.Contains(issues, want) {
			t.Errorf("missing %q in %q", want, issues)
		}
	}
}
