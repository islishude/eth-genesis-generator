package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/islishude/eth-genesis-generator/internal/artifacts"
	appconfig "github.com/islishude/eth-genesis-generator/internal/config"
)

func TestRunHelpVersionAndUsageErrors(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "no arguments", wantCode: 2, wantStdout: "USAGE:"},
		{name: "root help", args: []string{"--help"}, wantStdout: "USAGE:"},
		{name: "command help", args: []string{"generate", "--help"}, wantStdout: "--config"},
		{name: "version", args: []string{"--version"}, wantStdout: buildVersion()},
		{name: "required config", args: []string{"generate"}, wantCode: 1, wantStdout: "--config", wantStderr: "config"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(tt.args...)
			if code != tt.wantCode || !strings.Contains(stdout, tt.wantStdout) {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
			}
			if tt.wantStderr == "" && stderr != "" || !strings.Contains(stderr, tt.wantStderr) {
				t.Fatalf("stderr = %q, want %q", stderr, tt.wantStderr)
			}
		})
	}
}

func TestInitRejectsInvalidFlagsBeforeWriting(t *testing.T) {
	for _, arg := range []string{"-?", "--output-json="} {
		t.Run(arg, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "devnet")
			if code, _, stderr := runCLI("init", "--out", out, arg); code != 1 || stderr == "" {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("invalid flag created the output directory or stat failed: %v", err)
			}
		})
	}
}

func TestInitRequiresExplicitForceToOverwrite(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "empty force value", args: []string{"--force="}},
		{name: "force after positional argument", args: []string{"unused", "--force"}},
		{name: "force with leading whitespace", args: []string{" --force"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := t.TempDir()
			path := filepath.Join(out, "genesis.yaml")
			original := []byte("original template\n")
			if err := os.WriteFile(path, original, 0o600); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"init", "--out", out}, tt.args...)
			if code, _, stderr := runCLI(args...); code != 1 || !strings.Contains(stderr, "force") {
				t.Fatalf("exit = %d, stderr = %q", code, stderr)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("expected existing template to remain intact")
			}
		})
	}
}

func TestAllMatchesTwoStepGenesis(t *testing.T) {
	one, two := t.TempDir(), t.TempDir()
	flags := []string{"--chain-id", "12345", "--genesis-time", "1700000100", "--validator-count", "1", "--mnemonic", "legal winner thank year wave sausage worth useful legal winner thank yellow"}
	flags = append(flags,
		"--fork", "electra",
		"--fork-epoch", " fulu=2, gloas=4 ",
		"--bpo2", "epoch=4, target=16, max=24, base_fee_update_fraction=13000000",
		"--bpo1", "epoch=2",
		"--consensus-param", " SLOT_DURATION_MS=08000, ETH1_FOLLOW_DISTANCE=0 ",
	)
	template := t.TempDir()
	for _, args := range [][]string{
		append([]string{"all", "--out", one}, flags...),
		append([]string{"init", "--out", template}, flags...),
		{"generate", "--config", filepath.Join(template, "genesis.yaml"), "--out", two},
	} {
		if code, _, stderr := runCLI(args...); code != 0 {
			t.Fatalf("%s: %s", args[0], stderr)
		}
	}
	info, err := os.Stat(filepath.Join(one, "genesis.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v", info.Mode().Perm())
	}
	for _, dir := range []string{one, template} {
		consensus := readInitConfig(t, dir).Consensus
		if !maps.Equal(consensus.ForkEpochs, appconfig.ForkEpochs{"fulu": 2, "gloas": 4}) {
			t.Fatalf("template fork epochs = %v", consensus.ForkEpochs)
		}
		wantBlobs := appconfig.BlobSchedule{
			"bpo1": {"epoch": 2},
			"bpo2": {"epoch": 4, "target": 16, "max": 24, "base_fee_update_fraction": 13000000},
		}
		if !maps.EqualFunc(consensus.BlobSchedule, wantBlobs, maps.Equal) {
			t.Fatalf("template blob schedule = %v", consensus.BlobSchedule)
		}
		overrides := consensus.Params
		if !maps.Equal(overrides, appconfig.ConsensusParams{"SLOT_DURATION_MS": 8000, "ETH1_FOLLOW_DISTANCE": 0}) {
			t.Fatalf("template overrides = %v", overrides)
		}
	}
	got, want := readManifest(t, one), readManifest(t, two)
	if got.ChainID != 12345 || got.ExecutionGenesisHash == "" || got.ExecutionGenesisHash != want.ExecutionGenesisHash {
		t.Fatal("unexpected chain ID or execution genesis hash")
	}
	for _, path := range []string{"consensus/config.yaml", "execution/genesis.json"} {
		if got.ArtifactHashes[path] == "" || got.ArtifactHashes[path] != want.ArtifactHashes[path] {
			t.Fatalf("%s differs", path)
		}
	}
	readSSZ := func(dir string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, "consensus", "genesis.ssz"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(readSSZ(one), readSSZ(two)) {
		t.Fatal("consensus genesis differs")
	}
}

func TestRejectBaseFeeOverflowBeforeWriting(t *testing.T) {
	overflow := new(big.Int).Lsh(big.NewInt(1), 256).String()
	path := filepath.Join(t.TempDir(), "genesis.yaml")
	input := "execution:\n  base_fee_per_gas: '" + overflow + "'\n"
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "--base-fee-per-gas", overflow},
		{"all", "--fork", "fulu", "--base-fee-per-gas", overflow},
		{"generate", "--config", path},
	} {
		t.Run(args[0], func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			code, _, stderr := runCLI(append(args, "--out", out)...)
			if code == 0 || !strings.Contains(stderr, "execution.base_fee_per_gas exceeds uint256") {
				t.Errorf("exit = %d, stderr = %q", code, stderr)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("expected no output directory, stat returned %v", err)
			}
		})
	}
}

func TestGenerateRejectsAllocConflictBeforeCreatingOutput(t *testing.T) {
	const addr = "00000000219ab540356cbb839cbe05303d7705fa"
	for _, tc := range []struct {
		source, extra string
	}{
		{"execution.prefund", "  prefund: {0x" + strings.ToUpper(addr) + ": '42'}"},
		{"execution.contracts", "consensus:\n  deposit_contract_address: '0x" + addr + "'"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			dir := t.TempDir()
			config := filepath.Join(dir, "genesis.yaml")
			input := "execution:\n  alloc: {" + addr + ": {balance: 0}}\n" + tc.extra + "\n"
			if err := os.WriteFile(config, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "out")
			code, _, stderr := runCLI("generate", "--config", config, "--out", out)
			if code == 0 || !strings.Contains(stderr, "execution.alloc") || !strings.Contains(stderr, tc.source) || !strings.Contains(strings.ToLower(stderr), addr) {
				t.Fatalf("unexpected generate result %d: %s", code, stderr)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("invalid config created output directory: stat returned %v", err)
			}
		})
	}
}

func TestAllDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	start := uint64(time.Now().Unix()) + 60
	if code, _, stderr := runCLI("all", "--validator-count", "1"); code != 0 {
		t.Fatal(stderr)
	}
	cfg := readInitConfig(t, "devnet")
	m := readManifest(t, "devnet")
	if cfg.Consensus.Fork != "gloas" || m.Fork != "gloas" || m.StateVersion != "gloas" {
		t.Fatalf("template fork = %q, manifest fork = %q, state = %q", cfg.Consensus.Fork, m.Fork, m.StateVersion)
	}
	if cfg.Network.GenesisTime != 0 || cfg.Consensus.Mnemonic != "" || !m.GeneratedMnemonic || m.GenesisTime < start || m.GenesisTime > uint64(time.Now().Unix())+60 {
		t.Fatal("unexpected template or resolved defaults")
	}
}

func TestAllRejectsInvalidInput(t *testing.T) {
	out := filepath.Join(t.TempDir(), "devnet")
	if code, _, stderr := runCLI("all", "--out", out, "--chain-id", "0"); code == 0 || !strings.Contains(stderr, "network.chain_id") {
		t.Fatalf("unexpected result: %d %s", code, stderr)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("unexpected output directory: %v", err)
	}
}

func TestAllRejectsNonemptyDirectory(t *testing.T) {
	out := t.TempDir()
	path := filepath.Join(out, ".existing")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI("all", "--out", out); code == 0 || !strings.Contains(stderr, "choose a new or empty") {
		t.Fatalf("unexpected result: %d %s", code, stderr)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 1 || entries[0].Name() != ".existing" {
		t.Fatalf("unexpected entries: %v, %v", entries, err)
	}
}

func readManifest(t *testing.T, dir string) artifacts.Manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest artifacts.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func TestRunInitWritesDefaultConfigOnly(t *testing.T) {
	outDir := t.TempDir()
	code, stdout, stderr := runCLI("init", "--out", outDir)
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "genesis.yaml") {
		t.Fatalf("stdout = %q", stdout)
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "genesis.yaml" || entries[0].IsDir() {
		t.Fatalf("unexpected init outputs: %#v", entries)
	}
	for _, relPath := range []string{
		"execution",
		"consensus",
		"validators",
		"manifest.json",
	} {
		if _, err := os.Stat(filepath.Join(outDir, relPath)); !os.IsNotExist(err) {
			t.Fatalf("init created unexpected %s: %v", relPath, err)
		}
	}

	cfg := readInitConfig(t, outDir)
	if cfg.Network.Name != appconfig.DefaultNetworkName {
		t.Fatalf("network name = %q", cfg.Network.Name)
	}
	if cfg.Network.ChainID != appconfig.DefaultChainID {
		t.Fatalf("chain id = %d", cfg.Network.ChainID)
	}
	if cfg.Network.GenesisTime != 0 {
		t.Fatalf("genesis time = %d", cfg.Network.GenesisTime)
	}
	if cfg.Execution.GasLimit != appconfig.DefaultGasLimit {
		t.Fatalf("gas limit = %d", cfg.Execution.GasLimit)
	}
	if cfg.Execution.ExtraData != "0x" {
		t.Fatalf("extra data = %q", cfg.Execution.ExtraData)
	}
	if cfg.Execution.BaseFeePerGas != appconfig.DefaultBaseFeePerGas {
		t.Fatalf("base fee per gas = %q", cfg.Execution.BaseFeePerGas)
	}
	if len(cfg.Execution.Contracts) != 1 || cfg.Execution.Contracts[0] != appconfig.ExecutionContractsProfileSystem {
		t.Fatalf("execution contracts = %#v", cfg.Execution.Contracts)
	}
	if len(cfg.Execution.Prefund) != 0 {
		t.Fatalf("prefund len = %d", len(cfg.Execution.Prefund))
	}
	if cfg.Consensus.Fork != appconfig.DefaultFork {
		t.Fatalf("fork = %q", cfg.Consensus.Fork)
	}
	if cfg.Consensus.PresetBase != appconfig.DefaultPresetBase {
		t.Fatalf("preset base = %q", cfg.Consensus.PresetBase)
	}
	if cfg.Consensus.ValidatorCount != appconfig.DefaultValidatorCount {
		t.Fatalf("validator count = %d", cfg.Consensus.ValidatorCount)
	}
	if cfg.Consensus.ValidatorBalanceGwei != appconfig.DefaultValidatorBalanceGwei {
		t.Fatalf("validator balance = %d", cfg.Consensus.ValidatorBalanceGwei)
	}
	if cfg.Consensus.Mnemonic != "" {
		t.Fatalf("mnemonic = %q", cfg.Consensus.Mnemonic)
	}
	if cfg.Consensus.WithdrawalAddress != appconfig.DefaultWithdrawalAddress {
		t.Fatalf("withdrawal address = %q", cfg.Consensus.WithdrawalAddress)
	}
	if cfg.Consensus.WithdrawalPrefix != appconfig.DefaultWithdrawalPrefix {
		t.Fatalf("withdrawal prefix = %q", cfg.Consensus.WithdrawalPrefix)
	}
	if cfg.Consensus.DepositContractAddress != appconfig.DefaultDepositContractAddress {
		t.Fatalf("deposit contract address = %q", cfg.Consensus.DepositContractAddress)
	}
	if !cfg.OutputJSONEnabled() {
		t.Fatal("expected output_json default to true")
	}
	if stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestRunInitFlagOverrides(t *testing.T) {
	outDir := t.TempDir()
	mnemonic := "legal winner thank year wave sausage worth useful legal winner thank yellow"
	code, _, stderr := runCLI(
		"init",
		"--out", outDir,
		"--network-name", "customnet",
		"--chain-id", "4242",
		"--genesis-time", "1700000100",
		"--gas-limit", "123456",
		"--base-fee-per-gas", "42",
		"--execution-contracts", "system,utils",
		"--prefund", " 0x1000000000000000000000000000000000000002=10, 0x1000000000000000000000000000000000000003=20 ",
		"--fork", "deneb",
		"--preset-base", "minimal",
		"--validator-count", "4",
		"--validator-balance-gwei", "12345",
		"--mnemonic", mnemonic,
		"--withdrawal-address", "0x1000000000000000000000000000000000000004",
		"--withdrawal-prefix", "0x01",
		"--deposit-contract-address", "0x1000000000000000000000000000000000000005",
		"--output-json=false",
	)
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, stderr)
	}

	cfg := readInitConfig(t, outDir)
	if cfg.Network.Name != "customnet" ||
		cfg.Network.ChainID != 4242 ||
		cfg.Network.GenesisTime != 1_700_000_100 ||
		cfg.Execution.GasLimit != 123456 ||
		cfg.Execution.BaseFeePerGas != "42" ||
		cfg.Consensus.Fork != "deneb" ||
		cfg.Consensus.PresetBase != "minimal" ||
		cfg.Consensus.ValidatorCount != 4 ||
		cfg.Consensus.ValidatorBalanceGwei != 12345 ||
		cfg.Consensus.Mnemonic != mnemonic ||
		cfg.Consensus.WithdrawalAddress != "0x1000000000000000000000000000000000000004" ||
		cfg.Consensus.WithdrawalPrefix != "0x01" ||
		cfg.Consensus.DepositContractAddress != "0x1000000000000000000000000000000000000005" {
		t.Fatalf("unexpected config: %#v", cfg)
	}
	if len(cfg.Execution.Prefund) != 2 {
		t.Fatalf("prefund len = %d", len(cfg.Execution.Prefund))
	}
	if cfg.Execution.Prefund["0x1000000000000000000000000000000000000002"] != "10" {
		t.Fatalf("prefund = %#v", cfg.Execution.Prefund)
	}
	if cfg.Execution.Prefund["0x1000000000000000000000000000000000000003"] != "20" {
		t.Fatalf("prefund = %#v", cfg.Execution.Prefund)
	}
	if len(cfg.Execution.Contracts) != 2 ||
		cfg.Execution.Contracts[0] != appconfig.ExecutionContractsProfileSystem ||
		cfg.Execution.Contracts[1] != appconfig.ExecutionContractsProfileUtils {
		t.Fatalf("execution contracts = %#v", cfg.Execution.Contracts)
	}
	if cfg.OutputJSONEnabled() {
		t.Fatal("expected output_json=false")
	}
}

func TestRunInitExecutionContractProfiles(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []string
	}{
		{
			name:  "system",
			value: "system",
			want:  []string{appconfig.ExecutionContractsProfileSystem},
		},
		{
			name:  "utils",
			value: "utils",
			want:  []string{appconfig.ExecutionContractsProfileUtils},
		},
		{
			name:  "all",
			value: "all",
			want:  []string{appconfig.ExecutionContractsProfileAll},
		},
		{
			name:  "none",
			value: "none",
			want:  nil,
		},
		{
			name:  "comma separated",
			value: "system,utils",
			want: []string{
				appconfig.ExecutionContractsProfileSystem,
				appconfig.ExecutionContractsProfileUtils,
			},
		},
		{
			name:  "normalized",
			value: " System , Utils ",
			want: []string{
				appconfig.ExecutionContractsProfileSystem,
				appconfig.ExecutionContractsProfileUtils,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outDir := t.TempDir()
			code, _, stderr := runCLI("init", "--out", outDir, "--execution-contracts", tt.value)
			if code != 0 {
				t.Fatalf("exit code %d, stderr: %s", code, stderr)
			}

			cfg := readInitConfig(t, outDir)
			if len(cfg.Execution.Contracts) != len(tt.want) {
				t.Fatalf("execution contracts = %#v, want %#v", cfg.Execution.Contracts, tt.want)
			}
			for i := range tt.want {
				if cfg.Execution.Contracts[i] != tt.want[i] {
					t.Fatalf("execution contracts = %#v, want %#v", cfg.Execution.Contracts, tt.want)
				}
			}
		})
	}
}

func TestRunInitOverwriteProtection(t *testing.T) {
	outDir := t.TempDir()
	configPath := filepath.Join(outDir, "genesis.yaml")
	if err := os.WriteFile(configPath, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runCLI("init", "--out", outDir)
	if code == 0 {
		t.Fatal("expected init to fail without --force")
	}
	if !strings.Contains(stderr, "already exists") {
		t.Fatalf("stderr = %q", stderr)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original\n" {
		t.Fatalf("file was overwritten: %q", string(data))
	}

	code, _, stderr = runCLI("init", "--out", outDir, "--force", "--consensus-param", "SECONDS_PER_SLOT=4", "--consensus-param", "SECONDS_PER_SLOT=5")
	if code == 0 || !strings.Contains(stderr, "duplicate consensus.params.SECONDS_PER_SLOT") {
		t.Fatalf("duplicate override: %d %s", code, stderr)
	}
	data, err = os.ReadFile(configPath)
	if err != nil || string(data) != "original\n" {
		t.Fatalf("invalid override changed template: %q, %v", data, err)
	}

	code, _, stderr = runCLI("init", "--out", outDir, "--network-name", "forced", "--force")
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, stderr)
	}
	cfg := readInitConfig(t, outDir)
	if cfg.Network.Name != "forced" {
		t.Fatalf("network name = %q", cfg.Network.Name)
	}
}

func TestRunInitValidationErrors(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{
			name: "duplicate fork epoch", args: []string{"--fork-epoch", "gloas=4", "--fork-epoch", "GLOAS=5"}, wantStderr: "duplicate consensus.fork_epochs.gloas",
		}, {
			name: "Gloas already active by default", args: []string{"--fork-epoch", "gloas=4"}, wantStderr: "gloas is already active at genesis",
		}, {
			name: "BPO after default Gloas", args: []string{"--bpo1", "epoch=1"}, wantStderr: "cannot activate after gloas at epoch 0",
		}, {
			name: "duplicate BPO field", args: []string{"--bpo1", "epoch=0", "--bpo1", "epoch=4"}, wantStderr: "duplicate epoch",
		}, {
			name: "missing BPO epoch", args: []string{"--bpo2", "max=24"}, wantStderr: "bpo2.epoch is required",
		}, {
			name: "invalid BPO override", args: []string{"--bpo2", "epoch=0,max=12"}, wantStderr: "target 14 exceeds max 12",
		}, {
			name: "BPO is not a versioned fork", args: []string{"--fork-epoch", "bpo1=2"}, wantStderr: "unknown consensus.fork_epochs",
		}, {
			name:       "unknown timing preset",
			args:       []string{"--preset-base", "Minimal", "--consensus-param", "SECONDS_PER_SLOT=4"},
			wantStderr: "consensus.preset_base",
		},
		{
			name:       "bad fork",
			args:       []string{"--fork", "notafork"},
			wantStderr: "unsupported",
		},
		{
			name:       "malformed prefund",
			args:       []string{"--prefund", "0x1000000000000000000000000000000000000001"},
			wantStderr: "ADDRESS=AMOUNT",
		},
		{
			name:       "invalid prefund address",
			args:       []string{"--prefund", "0x1234=1"},
			wantStderr: "not a valid Ethereum address",
		},
		{
			name: "duplicate prefund address",
			args: []string{
				"--prefund", "0x1000000000000000000000000000000000000002=1",
				"--prefund", "0x1000000000000000000000000000000000000002=2",
			},
			wantStderr: "duplicate prefund address",
		},
		{
			name:       "unsupported execution contracts profile",
			args:       []string{"--execution-contracts", "custom"},
			wantStderr: "unsupported profile",
		},
		{
			name:       "duplicate execution contracts profile",
			args:       []string{"--execution-contracts", "system,System"},
			wantStderr: "duplicate profile",
		},
		{
			name:       "none combined with execution contracts profile",
			args:       []string{"--execution-contracts", "none,system"},
			wantStderr: "cannot be combined",
		},
		{
			name:       "all combined with execution contracts profile",
			args:       []string{"--execution-contracts", "all,utils"},
			wantStderr: "cannot be combined",
		},
		{
			name:       "invalid withdrawal address",
			args:       []string{"--withdrawal-address", "0x1234"},
			wantStderr: "consensus.withdrawal_address",
		},
		{
			name:       "invalid deposit contract address",
			args:       []string{"--deposit-contract-address", "0x1234"},
			wantStderr: "consensus.deposit_contract_address",
		},
		{
			name:       "invalid withdrawal prefix",
			args:       []string{"--withdrawal-prefix", "0x1234"},
			wantStderr: "consensus.withdrawal_prefix",
		},
		{
			name:       "zero chain ID",
			args:       []string{"--chain-id", "0"},
			wantStderr: "network.chain_id",
		},
		{
			name:       "zero gas limit",
			args:       []string{"--gas-limit", "0"},
			wantStderr: "execution.gas_limit",
		},
		{
			name:       "zero validator count",
			args:       []string{"--validator-count", "0"},
			wantStderr: "consensus.validator_count",
		},
		{
			name:       "zero validator balance",
			args:       []string{"--validator-balance-gwei", "0"},
			wantStderr: "consensus.validator_balance_gwei",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outDir := t.TempDir()
			args := append([]string{"init", "--out", outDir}, tt.args...)
			code, _, stderr := runCLI(args...)
			if code == 0 {
				t.Fatal("expected non-zero exit code")
			}
			if !strings.Contains(stderr, tt.wantStderr) {
				t.Fatalf("stderr = %q, want %q", stderr, tt.wantStderr)
			}
			if _, err := os.Stat(filepath.Join(outDir, "genesis.yaml")); !os.IsNotExist(err) {
				t.Fatalf("genesis.yaml should not be written: %v", err)
			}
		})
	}
}

func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func readInitConfig(t *testing.T, outDir string) appconfig.Config {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(outDir, "genesis.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg appconfig.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}
