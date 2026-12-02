package config

import (
	"cmp"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	gethmath "github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/core/types"
	"go.yaml.in/yaml/v4"
)

// AccountAlloc contains the initial state of user-supplied execution accounts.
type AccountAlloc types.GenesisAlloc

func (a *AccountAlloc) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("execution.alloc must be an address mapping")
	}
	accounts := make(AccountAlloc, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if key.Kind == yaml.AliasNode {
			key = key.Alias
		}
		if key.Kind != yaml.ScalarNode || !common.IsHexAddress(key.Value) {
			return fmt.Errorf("execution.alloc[%q]: expected a 20-byte hex address", key.Value)
		}
		address := common.HexToAddress(key.Value)
		if _, exists := accounts[address]; exists {
			return fmt.Errorf("execution.alloc: duplicate address %s on line %d", address, node.Content[i].Line)
		}
		account, err := decodeAccount(node.Content[i+1])
		if err != nil {
			return fmt.Errorf("execution.alloc[%s]: %w", address, err)
		}
		accounts[address] = account
	}
	*a = accounts
	return nil
}

func decodeAccount(node *yaml.Node) (types.Account, error) {
	// Decode quantities as text so YAML never rounds a balance or rewrites hex bytes.
	var fields struct {
		Balance string
		Nonce   *string
		Code    string
		// Pointer keys preserve null keys and repeated spellings (including aliases)
		// until we can check them as 256-bit storage slots.
		Storage map[*string]*string
	}
	var account types.Account
	if err := node.Load(&fields, yaml.WithKnownFields()); err != nil {
		return account, err
	}
	balance, ok := gethmath.ParseBig256(fields.Balance)
	if fields.Balance == "" || !ok || strings.ContainsAny(fields.Balance, "+-") {
		return account, fmt.Errorf("balance must be an unsigned 256-bit decimal or hex integer")
	}
	account.Balance = balance
	if fields.Nonce != nil {
		nonce, ok := gethmath.ParseUint64(*fields.Nonce)
		if *fields.Nonce == "" || !ok {
			return account, fmt.Errorf("nonce must be an unsigned 64-bit decimal or hex integer")
		}
		account.Nonce = nonce
	}
	if fields.Code != "" {
		code, err := DecodeHexBytes(fields.Code)
		if err != nil {
			return account, fmt.Errorf("code: %w", err)
		}
		account.Code = code
	}
	storage, err := decodeStorage(fields.Storage)
	account.Storage = storage
	return account, err
}

func decodeStorage(words map[*string]*string) (map[common.Hash]common.Hash, error) {
	if len(words) == 0 {
		return nil, nil
	}
	if _, exists := words[nil]; exists {
		return nil, fmt.Errorf("storage key must be a hex word")
	}
	slots := make(map[common.Hash]common.Hash, len(words))
	for _, key := range slices.SortedFunc(maps.Keys(words), func(a, b *string) int { return cmp.Compare(*a, *b) }) {
		slot, err := storageWord(*key)
		if err != nil {
			return nil, fmt.Errorf("storage key %q: %w", *key, err)
		}
		if _, exists := slots[slot]; exists {
			return nil, fmt.Errorf("duplicate storage slot %s", slot)
		}
		if words[key] == nil {
			return nil, fmt.Errorf("storage[%s]: missing value", *key)
		}
		value, err := storageWord(*words[key])
		if err != nil {
			return nil, fmt.Errorf("storage[%s]: %w", *key, err)
		}
		slots[slot] = value
	}
	return slots, nil
}

// Match Geth's storageJSON encoding: up to 32 hex bytes, left-padded to a word.
func storageWord(raw string) (common.Hash, error) {
	digits := strings.TrimPrefix(raw, "0x")
	if len(digits) > common.HashLength*2 {
		return common.Hash{}, fmt.Errorf("storage word exceeds 32 bytes")
	}
	data, err := hex.DecodeString(digits)
	if err != nil {
		return common.Hash{}, err
	}
	return common.BytesToHash(data), nil
}
