package execution

import (
	"bytes"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"

	appconfig "github.com/islishude/eth-genesis-generator/internal/config"
)

func TestBuildGenesisActivatesAmsterdamByDefault(t *testing.T) {
	var cfg appconfig.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Network.GenesisTime = 1_700_000_100
	cfg.Execution.Prefund["0x1000000000000000000000000000000000000001"] = "1000"

	genesis, err := BuildGenesis(&cfg)
	if err != nil {
		t.Fatal(err)
	}

	if genesis.Config.OsakaTime == nil || *genesis.Config.OsakaTime != 0 {
		t.Fatalf("osaka time = %v", genesis.Config.OsakaTime)
	}
	if genesis.Config.AmsterdamTime == nil || *genesis.Config.AmsterdamTime != 0 {
		t.Fatalf("amsterdam time = %v", genesis.Config.AmsterdamTime)
	}
	block := genesis.ToBlock()
	if block.BlobGasUsed() == nil || block.ExcessBlobGas() == nil {
		t.Fatal("expected blob gas fields on genesis block")
	}
	if block.BaseFee() == nil {
		t.Fatal("expected base fee")
	}

	data, err := MarshalGenesis(genesis)
	if err != nil {
		t.Fatal(err)
	}
	var decoded core.Genesis
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Config.ChainID.Uint64() != cfg.Network.ChainID {
		t.Fatalf("decoded chain id = %d", decoded.Config.ChainID.Uint64())
	}
	if activation := decoded.Config.EIP170Block; activation == nil || activation.Sign() != 0 || decoded.Config.EIP170Time != nil {
		t.Fatalf("decoded EIP-170 block = %v, time = %v, want block 0 only", activation, decoded.Config.EIP170Time)
	}
}

func TestBuildGenesisBaseFeeLimit(t *testing.T) {
	limit := new(big.Int).Lsh(big.NewInt(1), 256)
	maxFee := new(big.Int).Sub(limit, big.NewInt(1))
	cfg := appconfig.DefaultInitConfig()
	cfg.Network.GenesisTime = 1_700_000_100
	cfg.Execution.BaseFeePerGas = maxFee.String()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	genesis, err := BuildGenesis(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if genesis.BaseFee.Cmp(maxFee) != 0 {
		t.Fatalf("base fee = %v, want %v", genesis.BaseFee, maxFee)
	}

	cfg.Execution.BaseFeePerGas = limit.String()
	if _, err := BuildGenesis(cfg); err == nil || !strings.Contains(err.Error(), "execution.base_fee_per_gas") {
		t.Fatalf("expected base fee overflow, got %v", err)
	}
}

func TestBuildGenesisAddsSystemContracts(t *testing.T) {
	var cfg appconfig.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Execution.Contracts = []string{appconfig.ExecutionContractsProfileSystem}

	genesis, err := BuildGenesis(&cfg)
	if err != nil {
		t.Fatal(err)
	}

	deposit := genesis.Alloc[common.HexToAddress(appconfig.DefaultDepositContractAddress)]
	if len(deposit.Code) == 0 {
		t.Fatal("expected deposit contract code")
	}
	if len(deposit.Storage) == 0 {
		t.Fatal("expected deposit contract storage")
	}
	if deposit.Nonce != 1 {
		t.Fatalf("deposit nonce = %d", deposit.Nonce)
	}
	if deposit.Balance == nil || deposit.Balance.Sign() != 0 {
		t.Fatalf("deposit balance = %v", deposit.Balance)
	}

	beaconRoots := genesis.Alloc[common.HexToAddress("0x000F3df6D732807Ef1319fB7B8bB8522d0Beac02")]
	if len(beaconRoots.Code) == 0 || beaconRoots.Nonce != 1 {
		t.Fatalf("beacon roots account = %#v", beaconRoots)
	}
	if _, ok := genesis.Alloc[common.HexToAddress("0x4e59b44847b379578588920ca78fbf26c0b4956c")]; ok {
		t.Fatal("utils contract should not be included by system profile")
	}
}

func TestBuildGenesisAddsUtilsContracts(t *testing.T) {
	var cfg appconfig.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Execution.Contracts = []string{appconfig.ExecutionContractsProfileUtils}

	genesis, err := BuildGenesis(&cfg)
	if err != nil {
		t.Fatal(err)
	}

	deployer := genesis.Alloc[common.HexToAddress("0x4e59b44847b379578588920ca78fbf26c0b4956c")]
	if len(deployer.Code) == 0 || deployer.Nonce != 1 {
		t.Fatalf("deterministic create2 deployer account = %#v", deployer)
	}
	if _, ok := genesis.Alloc[common.HexToAddress("0x000F3df6D732807Ef1319fB7B8bB8522d0Beac02")]; ok {
		t.Fatal("system contract should not be included by utils profile")
	}
}

func TestBuildGenesisPrefundPreservesContractAccountData(t *testing.T) {
	var cfg appconfig.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Execution.Contracts = []string{appconfig.ExecutionContractsProfileSystem}
	cfg.Execution.Prefund[appconfig.DefaultDepositContractAddress] = "123"

	genesis, err := BuildGenesis(&cfg)
	if err != nil {
		t.Fatal(err)
	}

	deposit := genesis.Alloc[common.HexToAddress(appconfig.DefaultDepositContractAddress)]
	if deposit.Balance.Cmp(big.NewInt(123)) != 0 {
		t.Fatalf("deposit balance = %s", deposit.Balance)
	}
	if len(deposit.Code) == 0 {
		t.Fatal("expected prefund to preserve deposit contract code")
	}
	if len(deposit.Storage) == 0 {
		t.Fatal("expected prefund to preserve deposit contract storage")
	}
	if deposit.Nonce != 1 {
		t.Fatalf("deposit nonce = %d", deposit.Nonce)
	}
}

func TestBuildGenesisMapsDepositContractToConfiguredAddress(t *testing.T) {
	var cfg appconfig.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Execution.Contracts = []string{appconfig.ExecutionContractsProfileSystem}
	cfg.Consensus.DepositContractAddress = "0x1000000000000000000000000000000000000005"

	genesis, err := BuildGenesis(&cfg)
	if err != nil {
		t.Fatal(err)
	}

	target := common.HexToAddress(cfg.Consensus.DepositContractAddress)
	if genesis.Config.DepositContractAddress != target {
		t.Fatalf("chain config deposit address = %s", genesis.Config.DepositContractAddress)
	}
	deposit := genesis.Alloc[target]
	if len(deposit.Code) == 0 || len(deposit.Storage) == 0 {
		t.Fatalf("configured deposit account = %#v", deposit)
	}
	if _, ok := genesis.Alloc[common.HexToAddress(appconfig.DefaultDepositContractAddress)]; ok {
		t.Fatal("default deposit address should not be allocated when deposit address is customized")
	}
}

func TestAmsterdamScheduleAndContractProfiles(t *testing.T) {
	for _, tc := range []struct {
		name, fork    string
		epochs        appconfig.ForkEpochs
		amsterdamTime *uint64
	}{
		{"unscheduled", "fulu", nil, nil},
		{"epoch4", "fulu", appconfig.ForkEpochs{"gloas": 4}, new(uint64(1_700_000_060 + 4*32*12))},
		{"genesis", "gloas", nil, new(uint64(0))},
	} {
		for _, profile := range []string{"none", "utils", "system", "all"} {
			t.Run(tc.name+"/"+profile, func(t *testing.T) {
				var cfg appconfig.Config
				cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
				cfg.Consensus.Fork = tc.fork
				cfg.Consensus.ForkEpochs = tc.epochs
				cfg.Execution.Contracts = []string{profile}
				genesis, err := BuildGenesis(&cfg)
				if err != nil {
					t.Fatal(err)
				}
				if got := genesis.Config.AmsterdamTime; (got == nil) != (tc.amsterdamTime == nil) || (got != nil && *got != *tc.amsterdamTime) {
					t.Fatal("unexpected Amsterdam activation time")
				}
				header := genesis.ToBlock().Header()
				if tc.fork == "gloas" && (header.SlotNumber == nil || *header.SlotNumber != 0 || header.BlockAccessListHash == nil || *header.BlockAccessListHash != types.EmptyBlockAccessListHash) {
					t.Fatal("incorrect Amsterdam genesis header")
				}
				want := profile == "system" || profile == "all"
				for address, code := range map[common.Address][]byte{
					params.BuilderDepositAddress:          params.BuilderDepositCode,
					params.BuilderExitAddress:             params.BuilderExitCode,
					params.ValidatorPQRegistrationAddress: params.ValidatorPQRegistrationCode,
					params.BuilderPQRegistrationAddress:   params.BuilderPQRegistrationCode,
				} {
					account, ok := genesis.Alloc[address]
					if ok != want || (ok && (account.Nonce != 1 || !bytes.Equal(account.Code, code))) {
						t.Fatalf("unexpected system contract at %s for %s", address, profile)
					}
				}
				if want {
					excess := common.HexToHash("0xfffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffe")
					for _, address := range []common.Address{params.ValidatorPQRegistrationAddress, params.BuilderPQRegistrationAddress} {
						if got := genesis.Alloc[address].Storage[common.Hash{}]; got != excess {
							t.Fatalf("registration excess at %s = %s, want %s", address, got, excess)
						}
					}
				}
			})
		}
	}
}

func TestEarlyGenesisForkSchedule(t *testing.T) {
	cfg := appconfig.DefaultInitConfig()
	cfg.ApplyDefaults(time.Unix(1700000000, 0))
	cfg.Consensus.Fork = "phase0"
	cfg.Consensus.ForkEpochs = appconfig.ForkEpochs{"altair": 1, "bellatrix": 2, "capella": 3, "deneb": 4, "electra": 5, "fulu": 6}
	genesis, err := BuildGenesis(cfg)
	if err != nil {
		t.Fatal(err)
	}
	chain := genesis.Config
	for i, activation := range []*uint64{chain.ShanghaiTime, chain.CancunTime, chain.PragueTime, chain.OsakaTime} {
		want := uint64(1700000060) + (uint64(i)+3)*384
		if activation == nil || *activation != want {
			t.Fatalf("EL fork %d should activate at %d", i, want)
		}
	}
	header := genesis.ToBlock().Header()
	if chain.AmsterdamTime != nil || chain.TerminalTotalDifficulty.Sign() != 0 || genesis.BlobGasUsed != nil || genesis.ExcessBlobGas != nil || header.WithdrawalsHash != nil || header.RequestsHash != nil {
		t.Fatal("unexpected post-genesis fork fields on phase0 genesis")
	}
	cfg.Consensus.Fork = "deneb"
	cfg.Consensus.ForkEpochs = nil
	genesis, err = BuildGenesis(cfg)
	if err != nil {
		t.Fatal(err)
	}
	header = genesis.ToBlock().Header()
	if genesis.Config.PragueTime != nil || genesis.Config.OsakaTime != nil || header.WithdrawalsHash == nil || header.BlobGasUsed == nil || header.RequestsHash != nil {
		t.Fatal("expected Cancun genesis without later forks")
	}
}

func TestBuildGenesisCustomAccountConflicts(t *testing.T) {
	deposit := common.HexToAddress("0x10000000000000000000000000000000000000ab")
	for _, tc := range []struct {
		profile  string
		address  common.Address
		prefund  bool
		conflict string
	}{
		{"system", params.BeaconRootsAddress, false, "execution.contracts"},
		{"system", deposit, false, "execution.contracts"},
		{"utils", params.DeterministicFactoryAddress, false, "execution.contracts"},
		{"all", params.DeterministicFactoryAddress, false, "execution.contracts"},
		{"none", deposit, true, "execution.prefund"},
		{"utils", deposit, false, ""},
		{"system", params.DeterministicFactoryAddress, false, ""},
		{"none", params.BeaconRootsAddress, false, ""},
	} {
		cfg := appconfig.DefaultInitConfig()
		cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
		cfg.Execution.Contracts = []string{tc.profile}
		cfg.Consensus.DepositContractAddress = deposit.Hex()
		cfg.Execution.Alloc = appconfig.AccountAlloc{tc.address: {Balance: big.NewInt(2), Nonce: 3}}
		if tc.prefund {
			cfg.Execution.Prefund[strings.ToLower(tc.address.Hex())] = "42"
		}
		g, err := BuildGenesis(cfg)
		if tc.conflict != "" {
			if err == nil || !strings.Contains(err.Error(), tc.address.Hex()) || !strings.Contains(err.Error(), "execution.alloc") || !strings.Contains(err.Error(), tc.conflict) {
				t.Errorf("profile %s: got %v, want conflict with %s for %s", tc.profile, err, tc.conflict, tc.address)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if a := g.Alloc[tc.address]; a.Balance == nil || a.Balance.Cmp(big.NewInt(2)) != 0 || a.Nonce != 3 {
			t.Errorf("profile %s: unexpected account %+v", tc.profile, a)
		}
	}
}
