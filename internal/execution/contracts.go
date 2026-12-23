package execution

import (
	"bytes"
	"crypto/sha256"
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

type predeploy struct {
	address common.Address
	code    []byte
	storage map[common.Hash]common.Hash
}

func systemContracts(depositAddress common.Address) []predeploy {
	// Geth supplies both the runtimes and constructor storage (EIP-8483).
	alloc := core.SystemContractAllocs()
	delete(alloc, params.DeterministicFactoryAddress) // Bundled with utils.

	contracts := []predeploy{{depositAddress, validatorDepositCode, depositContractStorage()}}
	for _, address := range slices.SortedFunc(maps.Keys(alloc), common.Address.Cmp) {
		account := alloc[address]
		contracts = append(contracts, predeploy{address, account.Code, account.Storage})
	}
	return contracts
}

// The deposit contract's constructor initializes zero_hashes[1..31].
// The array starts at storage slot 33, after the branch array and deposit count.
func depositContractStorage() map[common.Hash]common.Hash {
	storage := make(map[common.Hash]common.Hash, 31)
	var hash common.Hash
	for level := byte(1); level < 32; level++ {
		var children [64]byte
		copy(children[:32], hash[:])
		copy(children[32:], hash[:])
		hash = sha256.Sum256(children[:])
		storage[common.Hash{31: 33 + level}] = hash
	}
	return storage
}

var utilityContracts = []predeploy{
	{params.DeterministicFactoryAddress, params.DeterministicFactoryCode, nil},
	{erc1820RegistryAddress, erc1820RegistryCode, nil},
	{create2DeployerAddress, create2DeployerCode, nil},
	{createXAddress, createXCode, nil},
	{multicall3Address, multicall3Code, nil},
	{permit2Address, permit2Code, nil},
}

func addContractProfiles(alloc types.GenesisAlloc, cfg *appconfig.Config) error {
	for _, profile := range cfg.Execution.Contracts {
		var contracts []predeploy
		switch profile {
		case appconfig.ExecutionContractsProfileSystem, appconfig.ExecutionContractsProfileAll:
			contracts = systemContracts(common.HexToAddress(cfg.Consensus.DepositContractAddress))
			if profile == appconfig.ExecutionContractsProfileAll {
				contracts = append(contracts, utilityContracts...)
			}
		case appconfig.ExecutionContractsProfileUtils:
			contracts = utilityContracts
		case appconfig.ExecutionContractsProfileNone:
			continue
		default:
			return fmt.Errorf("execution.contracts has unsupported profile %q", profile)
		}
		for _, contract := range contracts {
			if _, exists := alloc[contract.address]; exists {
				return fmt.Errorf("execution.contracts profile %q: bundled contract address %s conflicts with another selected contract", profile, contract.address)
			}
			alloc[contract.address] = types.Account{Nonce: 1, Balance: new(big.Int), Code: bytes.Clone(contract.code), Storage: contract.storage}
		}
	}
	return nil
}

// HasGenesisDepositContract checks the runtime code at the configured deposit address.
func HasGenesisDepositContract(genesis *core.Genesis) bool {
	return bytes.Equal(genesis.Alloc[genesis.Config.DepositContractAddress].Code, validatorDepositCode)
}
