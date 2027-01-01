package consensus

import (
	"crypto/sha256"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/all"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	dynssz "github.com/pk910/dynamic-ssz"
	"github.com/pk910/dynamic-ssz/hasher"

	"github.com/islishude/eth-genesis-generator/internal/config"
	"github.com/islishude/eth-genesis-generator/internal/consensus/presets"
	"github.com/islishude/eth-genesis-generator/internal/keystores"
)

func initializeValidators(state *all.BeaconState, cfg config.ConsensusConfig, keys []keystores.PublicKeys, preset presets.Values, codec *dynssz.DynSsz) error {
	if len(keys) == 0 || uint64(len(keys)) != cfg.ValidatorCount {
		return fmt.Errorf("got %d public keys for %d validators", len(keys), cfg.ValidatorCount)
	}
	prefix, err := config.DecodeHexBytes(cfg.WithdrawalPrefix)
	if err != nil || len(prefix) != 1 {
		return fmt.Errorf("invalid withdrawal prefix %q", cfg.WithdrawalPrefix)
	}
	// All keys belong to a single group. A Gloas builder-only group
	// cannot provide a sync committee or any proposers.
	if state.Version == spec.DataVersionGloas && prefix[0] == 0xb0 {
		return fmt.Errorf("no active validators at genesis")
	}
	limit := preset["MAX_EFFECTIVE_BALANCE"]
	if state.Version >= spec.DataVersionElectra && prefix[0] == 0x02 {
		limit = preset["MAX_EFFECTIVE_BALANCE_ELECTRA"]
	}
	effective := min(cfg.ValidatorBalanceGwei, limit)
	var activation phase0.Epoch
	if effective < preset["MIN_ACTIVATION_BALANCE"] {
		if state.Version != spec.DataVersionPhase0 {
			return fmt.Errorf("no active validators at genesis")
		}
		activation = phase0.Epoch(farFutureEpoch)
	}

	address := common.HexToAddress(cfg.WithdrawalAddress)
	state.Validators = make([]*all.Validator, len(keys))
	state.Balances = make([]phase0.Gwei, len(keys))
	h := hasher.NewHasher()
	for i, key := range keys {
		var credentials [32]byte
		if prefix[0] == 0 {
			if key.Withdrawal == [48]byte{} {
				return fmt.Errorf("missing withdrawal public key for validator %d", i)
			}
			credentials = sha256.Sum256(key.Withdrawal[:])
		} else {
			copy(credentials[12:], address[:])
		}
		credentials[0] = prefix[0]
		validator := &all.Validator{
			Version:                    state.Version,
			PublicKey:                  all.PubKey(key.Signing),
			WithdrawalCredentials:      credentials[:],
			EffectiveBalance:           phase0.Gwei(effective),
			ActivationEligibilityEpoch: activation,
			ActivationEpoch:            activation,
			ExitEpoch:                  phase0.Epoch(farFutureEpoch),
			WithdrawableEpoch:          phase0.Epoch(farFutureEpoch),
		}
		if err := validator.HashTreeRootWithDyn(codec, h); err != nil {
			return fmt.Errorf("hash validator %d: %w", i, err)
		}
		state.Validators[i] = validator
		state.Balances[i] = phase0.Gwei(cfg.ValidatorBalanceGwei)
	}
	// Direct Gloas genesis commits to a ProgressiveList. A chain that
	// upgrades to Gloas later retains its original bounded-list root.
	if state.Version == spec.DataVersionGloas {
		h.MerkleizeProgressiveWithMixin(0, uint64(len(keys)))
	} else {
		h.MerkleizeWithMixin(0, uint64(len(keys)), preset["VALIDATOR_REGISTRY_LIMIT"])
	}
	state.GenesisValidatorsRoot, err = h.HashRoot()
	return err
}
