package execution

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"slices"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"

	appconfig "github.com/islishude/eth-genesis-generator/internal/config"
)

// BuildGenesis constructs a geth core.Genesis with execution forks aligned to the consensus schedule.
func BuildGenesis(cfg *appconfig.Config) (*core.Genesis, error) {
	baseFee, err := appconfig.ParseBigInt(cfg.Execution.BaseFeePerGas)
	if err != nil {
		return nil, err
	}
	extraData, err := appconfig.DecodeHexBytes(cfg.Execution.ExtraData)
	if err != nil {
		return nil, err
	}

	schedule, err := cfg.ResolveForkSchedule()
	if err != nil {
		return nil, err
	}
	chain := buildChainConfig(cfg, schedule)
	alloc, err := buildAlloc(cfg)
	if err != nil {
		return nil, err
	}

	genesis := &core.Genesis{
		Config:     chain,
		Nonce:      0,
		Timestamp:  cfg.Network.GenesisTime,
		ExtraData:  extraData,
		GasLimit:   cfg.Execution.GasLimit,
		Difficulty: big.NewInt(0),
		Mixhash:    common.Hash{},
		Coinbase:   common.Address{},
		Alloc:      alloc,
		BaseFee:    baseFee,
	}
	if chain.IsCancun(big.NewInt(0), genesis.Timestamp) {
		genesis.BlobGasUsed = new(uint64(0))
		genesis.ExcessBlobGas = new(uint64(0))
	}
	return genesis, nil
}

// MarshalGenesis renders a geth genesis in the canonical indented JSON form.
func MarshalGenesis(genesis *core.Genesis) ([]byte, error) {
	return json.MarshalIndent(genesis, "", "  ")
}

func buildAlloc(cfg *appconfig.Config) (types.GenesisAlloc, error) {
	alloc := make(types.GenesisAlloc, len(cfg.Execution.Prefund)+len(cfg.Execution.Alloc))
	if err := addContractProfiles(alloc, cfg); err != nil {
		return nil, err
	}

	for _, address := range slices.SortedFunc(maps.Keys(cfg.Execution.Alloc), common.Address.Cmp) {
		if _, exists := alloc[address]; exists {
			return nil, fmt.Errorf("execution.alloc[%s] conflicts with a predeploy selected by execution.contracts", address)
		}
		alloc[address] = cfg.Execution.Alloc[address]
	}

	for _, address := range slices.Sorted(maps.Keys(cfg.Execution.Prefund)) {
		addr, balance, err := cfg.Execution.PrefundAccount(address)
		if err != nil {
			return nil, err
		}
		account := alloc[addr]
		account.Balance = balance
		alloc[addr] = account
	}
	return alloc, nil
}

func buildChainConfig(cfg *appconfig.Config, schedule appconfig.ForkSchedule) *params.ChainConfig {
	return &params.ChainConfig{
		ChainID: new(big.Int).SetUint64(cfg.Network.ChainID),
		// Historical execution forks activate at block 0 for a post-merge devnet.
		HomesteadBlock:          big.NewInt(0),
		DAOForkBlock:            nil,
		DAOForkSupport:          false,
		EIP150Block:             big.NewInt(0),
		EIP155Block:             big.NewInt(0),
		EIP158Block:             big.NewInt(0),
		EIP170Block:             big.NewInt(0),
		ByzantiumBlock:          big.NewInt(0),
		ConstantinopleBlock:     big.NewInt(0),
		PetersburgBlock:         big.NewInt(0),
		IstanbulBlock:           big.NewInt(0),
		MuirGlacierBlock:        big.NewInt(0),
		BerlinBlock:             big.NewInt(0),
		LondonBlock:             big.NewInt(0),
		ArrowGlacierBlock:       big.NewInt(0),
		GrayGlacierBlock:        big.NewInt(0),
		MergeNetsplitBlock:      big.NewInt(0),
		TerminalTotalDifficulty: big.NewInt(0),
		ShanghaiTime:            schedule.Timestamp("capella"),
		CancunTime:              schedule.Timestamp("deneb"),
		PragueTime:              schedule.Timestamp("electra"),
		OsakaTime:               schedule.Timestamp("fulu"),
		BPO1Time:                schedule.Timestamp("bpo1"),
		BPO2Time:                schedule.Timestamp("bpo2"),
		AmsterdamTime:           schedule.Timestamp("gloas"),
		DepositContractAddress:  common.HexToAddress(cfg.Consensus.DepositContractAddress),
		Ethash:                  nil,
		BlobScheduleConfig: &params.BlobScheduleConfig{
			Cancun: params.DefaultCancunBlobConfig,
			Prague: params.DefaultPragueBlobConfig,
			BPO1:   schedule["bpo1"].BlobConfig,
			BPO2:   schedule["bpo2"].BlobConfig,
		},
	}
}
