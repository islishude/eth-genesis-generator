package artifacts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus/misc/eip4844"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethpandaops/go-eth2-client/spec/fulu"
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"go.yaml.in/yaml/v4"

	appconfig "github.com/islishude/eth-genesis-generator/internal/config"
	"github.com/islishude/eth-genesis-generator/internal/consensus/presets"
)

func TestGenerateArtifacts(t *testing.T) {
	var cfg appconfig.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Network.GenesisTime = 1_700_000_100
	cfg.Consensus.ValidatorCount = 1
	cfg.Consensus.Mnemonic = "legal winner thank year wave sausage worth useful legal winner thank yellow"

	outDir := t.TempDir()
	manifest, err := Generate(&cfg, outDir, time.Unix(1_700_000_001, 0))
	if err != nil {
		t.Fatal(err)
	}

	if manifest.StateVersion != "gloas" {
		t.Fatalf("state version = %s", manifest.StateVersion)
	}
	if manifest.ValidatorCount != 1 {
		t.Fatalf("validator count = %d", manifest.ValidatorCount)
	}
	if manifest.GeneratedMnemonic {
		t.Fatal("mnemonic should not be marked generated")
	}

	for _, relPath := range []string{
		"execution/genesis.json",
		"consensus/config.yaml",
		"consensus/genesis.ssz",
		"consensus/genesis.json",
		"validators/mnemonics.yaml",
		"validators/keystores/password.txt",
		"validators/keystores/keystore-000000.json",
		"manifest.json",
	} {
		if _, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(relPath))); err != nil {
			t.Fatalf("missing %s: %v", relPath, err)
		}
	}

	data, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded Manifest
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	// Compare the complete files from 60510e7, including JSON whitespace.
	for path, want := range map[string]string{
		"consensus/genesis.ssz":  "6b4a382c933b4f23ff1c7174409df4469f55fac90eae82c0033c0ed0cd2db7d8",
		"consensus/genesis.json": "fe90341c3172ec9121f30a1537c67e1df428f40d2c26b97281df9acebb287dcf",
	} {
		payload, err := os.ReadFile(filepath.Join(outDir, path))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(payload)); got != want || decoded.ArtifactHashes[path] != got {
			t.Fatalf("%s SHA-256 = %s, manifest = %s, want %s", path, got, decoded.ArtifactHashes[path], want)
		}
	}
	if decoded.ValidatorKeystoreCount != 1 {
		t.Fatalf("validator keystore count = %d", decoded.ValidatorKeystoreCount)
	}
	if decoded.ArtifactHashes["validators/keystores/password.txt"] == "" {
		t.Fatal("missing validator keystore password artifact hash")
	}
	if decoded.ArtifactHashes["validators/keystores/keystore-000000.json"] == "" {
		t.Fatal("missing validator keystore artifact hash")
	}
}

func readExecutionGenesis(t *testing.T, dir string) *core.Genesis {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "execution/genesis.json"))
	if err != nil {
		t.Fatal(err)
	}
	var genesis core.Genesis
	if err := json.Unmarshal(data, &genesis); err != nil {
		t.Fatal(err)
	}
	if err := genesis.Config.CheckConfigForkOrder(); err != nil {
		t.Fatal(err)
	}
	return &genesis
}

func checkBlobLimits(t *testing.T, chain *params.ChainConfig, timestamp uint64, want params.BlobConfig) {
	t.Helper()
	target := eip4844.TargetBlobsPerBlock(chain, timestamp)
	limit := eip4844.MaxBlobsPerBlock(chain, timestamp)
	if target != want.Target || limit != want.Max {
		t.Fatalf("blob target/max at %d = %d/%d, want %d/%d", timestamp, target, limit, want.Target, want.Max)
	}
}

func checkBeaconConfig(t *testing.T, dir, preset string, wantSchedule ...map[string]uint64) {
	t.Helper()
	// Read the emitted YAML directly, without applying client defaults.
	data, err := os.ReadFile(filepath.Join(dir, "consensus/config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	type limits struct {
		ChurnQuotient         uint64 `yaml:"CHURN_LIMIT_QUOTIENT_GLOAS"`
		ConsolidationQuotient uint64 `yaml:"CONSOLIDATION_CHURN_LIMIT_QUOTIENT"`
		MaxActivation         uint64 `yaml:"MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS"`
	}
	var cl struct {
		Schedule                       []map[string]uint64 `yaml:"BLOB_SCHEDULE"`
		Churn                          limits              `yaml:",inline"`
		AttesterSlashingsDisabledEpoch uint64              `yaml:"ATTESTER_SLASHINGS_DISABLED_EPOCH"`
	}
	if err := yaml.Unmarshal(data, &cl); err != nil {
		t.Fatal(err)
	}
	if cl.Schedule == nil || !slices.EqualFunc(cl.Schedule, wantSchedule, maps.Equal) {
		t.Fatalf("BLOB_SCHEDULE = %v, want %v", cl.Schedule, wantSchedule)
	}
	if cl.AttesterSlashingsDisabledEpoch != math.MaxUint64 {
		t.Errorf("ATTESTER_SLASHINGS_DISABLED_EPOCH = %d, want far future", cl.AttesterSlashingsDisabledEpoch)
	}
	// Validator cycle values from the pinned ethereum/consensus-specs configs.
	want := limits{32768, 65536, 256000000000}
	if preset == "minimal" {
		want = limits{16, 32, 128000000000}
	}
	if cl.Churn != want {
		t.Errorf("Gloas churn limits = %+v, want %+v", cl.Churn, want)
	}
}

func TestGenesisSSZWithCustomTiming(t *testing.T) {
	// Reference files from 60510e7 also cover the empty PTC slots of a
	// single-validator network and the scheduled upgrade's Fulu registry.
	wantSSZ := map[string]string{
		"fulu/mainnet":  "11d9f8f7598097c10530d6dc879257e0843557e64432da814b777225d4801abb",
		"fulu/minimal":  "99d806213d2d0b88221a3c6f3a56f402fe8850ed75cbb56175041d66633054be",
		"gloas/mainnet": "fdc0e6e5c01f73a255ce6ee92768d215f5e2bc89e412f8116df41caee61ebd3e",
		"gloas/minimal": "a70f15167c5a230de2767555c38ed5a6448bf940bfe4e7512e34bd2f132ce3e7",
	}
	for _, fork := range []string{"fulu", "gloas"} {
		for _, preset := range []string{"mainnet", "minimal"} {
			t.Run(fork+"/"+preset, func(t *testing.T) {
				now := time.Unix(1_700_000_000, 0)
				var cfg appconfig.Config
				cfg.ApplyDefaults(now)
				cfg.Network.GenesisTime = 1_700_000_100
				cfg.Consensus.Fork = fork
				if fork == "fulu" {
					cfg.Consensus.ForkEpochs = appconfig.ForkEpochs{"gloas": 4}
					cfg.Consensus.BlobSchedule = appconfig.BlobSchedule{"bpo1": {"epoch": 2}, "bpo2": {"epoch": 4}}
				} else {
					cfg.Consensus.BlobSchedule = appconfig.BlobSchedule{"bpo2": {"epoch": 0}}
				}
				cfg.Consensus.Params = appconfig.ConsensusParams{"SLOT_DURATION_MS": 4000, "ETH1_FOLLOW_DISTANCE": 0, "MIN_VALIDATOR_WITHDRAWABILITY_DELAY": 512}
				cfg.Consensus.ForkVersions = map[string]string{"genesis": "0x00112233", "fulu": "0x06010203", "gloas": "0x07010203"}
				cfg.Consensus.OutputJSON = new(false)
				cfg.Consensus.PresetBase = preset
				cfg.Consensus.ValidatorCount = 1
				cfg.Consensus.Mnemonic = "legal winner thank year wave sausage worth useful legal winner thank yellow"
				if err := cfg.Validate(); err != nil {
					t.Fatal(err)
				}
				dir := t.TempDir()
				if err := os.MkdirAll(filepath.Join(dir, "consensus"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "consensus/genesis.json"), []byte("{}"), 0o644); err != nil {
					t.Fatal(err)
				}
				manifest, err := Generate(&cfg, dir, now)
				if err != nil {
					t.Fatal(err)
				}
				if manifest.GenesisForkVersion != "0x00112233" {
					t.Fatalf("genesis fork version = %s", manifest.GenesisForkVersion)
				}
				if _, err := os.Stat(filepath.Join(dir, "consensus/genesis.json")); !os.IsNotExist(err) {
					t.Fatalf("unexpected genesis JSON: %v", err)
				}
				if manifest.StateVersion != fork || manifest.ValidatorCount != 1 {
					t.Fatalf("manifest state version %s, validators %d", manifest.StateVersion, manifest.ValidatorCount)
				}
				raw, err := os.ReadFile(filepath.Join(dir, "consensus/config.yaml"))
				if err != nil {
					t.Fatal(err)
				}
				var cl struct {
					Preset     string  `yaml:"PRESET_BASE"`
					Window     uint64  `yaml:"MIN_EPOCHS_FOR_BLOCK_REQUESTS"`
					Seconds    uint64  `yaml:"SECONDS_PER_SLOT"`
					SlotMS     uint64  `yaml:"SLOT_DURATION_MS"`
					Follow     *uint64 `yaml:"ETH1_FOLLOW_DISTANCE"`
					GloasEpoch *uint64 `yaml:"GLOAS_FORK_EPOCH"`
				}
				if err := yaml.Unmarshal(raw, &cl); err != nil {
					t.Fatal(err)
				}
				window := uint64(33280)
				if preset == "minimal" {
					window = 528
				}
				if cl.Preset != preset || cl.Window != window || cl.Seconds != 4 || cl.SlotMS != 4000 || cl.Follow == nil || *cl.Follow != 0 {
					t.Fatalf("unexpected beacon config %+v", cl)
				}
				values, err := presets.Load(cl.Preset)
				if err != nil {
					t.Fatal(err)
				}
				if cl.GloasEpoch == nil || *cl.GloasEpoch != cfg.Consensus.ForkEpochs["gloas"] {
					t.Fatal("wrong or missing Gloas activation epoch")
				}
				data, err := os.ReadFile(filepath.Join(dir, "consensus/genesis.ssz"))
				if err != nil {
					t.Fatal(err)
				}
				if got, want := fmt.Sprintf("%x", sha256.Sum256(data)), wantSSZ[fork+"/"+preset]; got != want {
					t.Fatalf("genesis.ssz SHA-256 = %s, want %s", got, want)
				}
				el := readExecutionGenesis(t, dir)
				block := el.ToBlock()
				hash := block.Hash()
				if hash.Hex() != manifest.ExecutionGenesisHash {
					t.Fatal("execution genesis differs from manifest")
				}
				if fork == "fulu" {
					checkBeaconConfig(t, dir, preset,
						map[string]uint64{"EPOCH": 2, "MAX_BLOBS_PER_BLOCK": 15},
						map[string]uint64{"EPOCH": 4, "MAX_BLOBS_PER_BLOCK": 21},
					)
					// Check the EL schedule against the Beacon preset and emitted slot duration.
					epochSeconds := values["SLOTS_PER_EPOCH"] * cl.Seconds
					first := cfg.Network.GenesisTime + 2*epochSeconds
					checkBlobLimits(t, el.Config, first-1, *params.DefaultPragueBlobConfig)
					checkBlobLimits(t, el.Config, first, *params.DefaultBPO1BlobConfig)
					boundary := cfg.Network.GenesisTime + *cl.GloasEpoch*epochSeconds
					if el.Config.IsAmsterdam(big.NewInt(1), boundary-1) || !el.Config.IsAmsterdam(big.NewInt(1), boundary) {
						t.Fatalf("Amsterdam activation differs from %d", boundary)
					}
					checkBlobLimits(t, el.Config, boundary-1, *params.DefaultBPO1BlobConfig)
					checkBlobLimits(t, el.Config, boundary, *params.DefaultBPO2BlobConfig)
					if block.Header().SlotNumber != nil || block.Header().BlockAccessListHash != nil {
						t.Fatal("expected an Osaka execution genesis")
					}
					var state fulu.BeaconState
					if err := values.Codec().UnmarshalSSZ(&state, data); err != nil {
						t.Fatal(err)
					}
					if manifest.GenesisValidatorsRoot != common.Hash(state.GenesisValidatorsRoot).Hex() || state.Fork.CurrentVersion != [4]byte{6, 1, 2, 3} {
						t.Fatal("Fulu genesis identity mismatch")
					}
					if state.GenesisTime != block.Time() || common.BytesToHash(state.ETH1Data.BlockHash) != hash || common.Hash(state.LatestExecutionPayloadHeader.BlockHash) != hash {
						t.Fatalf("Fulu SSZ block hash differs from execution hash %s", hash)
					}
					return
				}
				checkBeaconConfig(t, dir, preset, map[string]uint64{"EPOCH": 0, "MAX_BLOBS_PER_BLOCK": 21})
				checkBlobLimits(t, el.Config, el.Timestamp, *params.DefaultBPO2BlobConfig)
				var state gloas.BeaconState
				if err := values.Codec().UnmarshalSSZ(&state, data); err != nil {
					t.Fatal(err)
				}
				if manifest.GenesisValidatorsRoot != common.Hash(state.GenesisValidatorsRoot).Hex() {
					t.Fatal("Gloas genesis validators root mismatch")
				}
				if state.Fork.CurrentVersion != [4]byte{7, 1, 2, 3} || state.Fork.Epoch != 0 || len(state.Validators) != 1 {
					t.Fatalf("SSZ fork %v, validators %d", state.Fork, len(state.Validators))
				}
				if state.GenesisTime != block.Time() || common.BytesToHash(state.ETH1Data.BlockHash) != hash || common.Hash(state.LatestBlockHash) != hash || common.Hash(state.LatestExecutionPayloadBid.ParentBlockHash) != hash {
					t.Fatalf("SSZ execution hashes differ from manifest hash %s", hash)
				}
			})
		}
	}
}

func TestBlobSchedule(t *testing.T) {
	type fork struct {
		epoch uint64
		blobs params.BlobConfig
	}
	bpo1 := params.BlobConfig{Target: 10, Max: 15, UpdateFraction: 8346193}
	bpo2 := params.BlobConfig{Target: 14, Max: 21, UpdateFraction: 11684671}
	for _, tc := range []struct {
		name   string
		input  string
		first  *fork
		second *fork
	}{
		{"disabled", "{}", nil, nil},
		{"bpo1-at-genesis", "{bpo1: {epoch: 0, target: 0, max: 4096}}",
			&fork{0, params.BlobConfig{Target: 0, Max: 4096, UpdateFraction: 8346193}}, nil},
		{"bpo2-at-genesis", "{bpo2: {epoch: 0}}", nil, &fork{0, bpo2}},
		{"custom-upgrade", "{bpo1: {epoch: 0}, bpo2: {epoch: 4, target: 16, max: 24}}",
			&fork{0, bpo1}, &fork{4, params.BlobConfig{Target: 16, Max: 24, UpdateFraction: 11684671}}},
		{"same-max", "{bpo2: {epoch: 4, max: 15, base_fee_update_fraction: 9000000}, bpo1: {epoch: 2}}",
			&fork{2, bpo1}, &fork{4, params.BlobConfig{Target: 14, Max: 15, UpdateFraction: 9000000}}},
		{"skip-bpo1", "{bpo2: {epoch: 4}}", nil, &fork{4, bpo2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := appconfig.DefaultInitConfig()
			cfg.Consensus.Fork = "fulu"
			cfg.Network.GenesisTime = 1700000100
			cfg.Consensus.ValidatorCount = 1
			cfg.Consensus.Mnemonic = "legal winner thank year wave sausage worth useful legal winner thank yellow"
			if err := yaml.Unmarshal([]byte(tc.input), &cfg.Consensus.BlobSchedule); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if _, err := Generate(cfg, dir, time.Unix(1700000000, 0)); err != nil {
				t.Fatal(err)
			}
			chain := readExecutionGenesis(t, dir).Config
			var wantSchedule []map[string]uint64
			previous := *params.DefaultPragueBlobConfig
			check := func(name string, timestamp *uint64, config *params.BlobConfig, want *fork) {
				t.Helper()
				if want == nil {
					if timestamp != nil || config != nil {
						t.Fatalf("unexpected %s in execution genesis", name)
					}
					return
				}
				var activation uint64
				if want.epoch != 0 {
					activation = cfg.Network.GenesisTime + want.epoch*32*12
					checkBlobLimits(t, chain, activation-1, previous)
				}
				if timestamp == nil || *timestamp != activation {
					t.Fatalf("expected %s at timestamp %d", name, activation)
				}
				if config == nil || *config != want.blobs {
					t.Fatalf("%s parameters = %v, want %v", name, config, want.blobs)
				}
				checkBlobLimits(t, chain, max(activation, cfg.Network.GenesisTime), want.blobs)
				wantSchedule = append(wantSchedule, map[string]uint64{"EPOCH": want.epoch, "MAX_BLOBS_PER_BLOCK": uint64(want.blobs.Max)})
				previous = want.blobs
			}
			check("bpo1", chain.BPO1Time, chain.BlobScheduleConfig.BPO1, tc.first)
			check("bpo2", chain.BPO2Time, chain.BlobScheduleConfig.BPO2, tc.second)
			checkBeaconConfig(t, dir, cfg.Consensus.PresetBase, wantSchedule...)
		})
	}
}

func TestGenesisDepositBlock(t *testing.T) {
	const marker = "consensus/deposit_contract_block.txt"
	now := time.Unix(1700000000, 0)
	out := t.TempDir()
	for _, tc := range []struct {
		name     string
		profiles []string
		deployed bool
	}{
		{"default", nil, true}, {"system", []string{"system"}, true}, {"none", []string{"none"}, false},
		{"all", []string{"all"}, true}, {"utils", []string{"utils"}, false}, {"system and utils", []string{"system", "utils"}, true}, {"prefund only", []string{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := appconfig.DefaultInitConfig()
			cfg.Network.GenesisTime = uint64(now.Unix())
			cfg.Consensus.ValidatorCount = 1
			cfg.Consensus.Mnemonic = "legal winner thank year wave sausage worth useful legal winner thank yellow"
			if tc.profiles != nil {
				cfg.Execution.Contracts = tc.profiles
			}
			if tc.name == "utils" {
				cfg.Consensus.DepositContractAddress = "0xcA11bde05977b3631167028862bE2a173976CA11"
			}
			if tc.name == "all" {
				cfg.Consensus.DepositContractAddress = "0x0000000000000000000000000000000000001234"
			}
			if tc.name == "prefund only" {
				cfg.Execution.Prefund = map[string]string{cfg.Consensus.DepositContractAddress: "42"}
			}
			if err := cfg.Validate(); err != nil {
				t.Fatal(err)
			}
			manifest, err := Generate(cfg, out, now)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(out, marker)
			data, err := os.ReadFile(path)
			digest, listed := manifest.ArtifactHashes[marker]
			if !tc.deployed {
				if !os.IsNotExist(err) || listed {
					t.Fatalf("unexpected marker: read error %v, hash listed %t", err, listed)
				}
				return
			}
			if err != nil || string(data) != "0\n" || digest != fmt.Sprintf("%x", sha256.Sum256(data)) {
				t.Fatalf("marker %q, hash %s, err %v", data, digest, err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o644 {
				t.Fatalf("mode = %v", info.Mode().Perm())
			}
		})
	}
}
