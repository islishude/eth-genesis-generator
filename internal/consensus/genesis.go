package consensus

import (
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/all"
	"github.com/ethpandaops/go-eth2-client/spec/altair"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	dynssz "github.com/pk910/dynamic-ssz"

	"github.com/islishude/eth-genesis-generator/internal/config"
	"github.com/islishude/eth-genesis-generator/internal/consensus/presets"
	"github.com/islishude/eth-genesis-generator/internal/keystores"
)

// GenesisResult contains the beacon genesis state and metadata derived from it.
type GenesisResult struct {
	State                 *all.BeaconState
	SSZ                   []byte
	JSON                  []byte
	Validators            int
	StateVersion          string
	ETH1Hash              common.Hash
	GenesisValidatorsRoot common.Hash
	GenesisForkVersion    [4]byte
}

// BuildGenesis uses only the resolved network configuration, the execution
// genesis and public material from the same keys written to the keystores.
func BuildGenesis(el *core.Genesis, cfg *config.Config, keys []keystores.PublicKeys) (*GenesisResult, error) {
	preset, err := presets.Load(cfg.Consensus.PresetBase)
	if err != nil {
		return nil, err
	}
	codec := preset.Codec()
	block := el.ToBlock()
	if block.Time() != cfg.Network.GenesisTime {
		return nil, fmt.Errorf("execution genesis time %d differs from consensus time %d", block.Time(), cfg.Network.GenesisTime)
	}
	state, genesisVersion, err := newState(cfg, preset, block.Hash())
	if err != nil {
		return nil, err
	}
	if err := initializeValidators(state, cfg.Consensus, keys, preset, codec); err != nil {
		return nil, fmt.Errorf("initialize validators: %w", err)
	}
	if state.Version >= spec.DataVersionAltair {
		count := len(state.Validators)
		state.PreviousEpochParticipation = make([]altair.ParticipationFlags, count)
		state.CurrentEpochParticipation = make([]altair.ParticipationFlags, count)
		state.InactivityScores = make([]uint64, count)
		if err := initializeDuties(state, preset); err != nil {
			return nil, fmt.Errorf("initialize validator duties: %w", err)
		}
	}
	if err := initializeExecution(state, block, preset, codec); err != nil {
		return nil, fmt.Errorf("initialize execution fields: %w", err)
	}
	if err := checkExecutionHash(state, block.Hash()); err != nil {
		return nil, err
	}
	return encodeState(state, codec, genesisVersion, cfg.OutputJSONEnabled())
}

// The manifest always identifies the network by its Phase0 version, even
// when the initial state already includes later forks. Scheduled upgrades
// leave the genesis state and its validator registry type unchanged.
func newState(cfg *config.Config, preset presets.Values, hash common.Hash) (*all.BeaconState, phase0.Version, error) {
	forks, err := config.ActiveForks(cfg.Consensus.Fork)
	if err != nil {
		return nil, phase0.Version{}, err
	}
	version, err := spec.DataVersionFromString(forks[len(forks)-1])
	if err != nil || version > spec.DataVersionGloas {
		return nil, phase0.Version{}, fmt.Errorf("unsupported beacon genesis fork %q", cfg.Consensus.Fork)
	}
	var genesisVersion phase0.Version
	fork := new(phase0.Fork)
	for i, name := range forks {
		value := config.ForkVersion(cfg.Network.ChainID, name, cfg.Consensus.ForkVersions)
		raw, err := config.DecodeHexBytes(value)
		if err != nil || len(raw) != len(genesisVersion) {
			return nil, phase0.Version{}, fmt.Errorf("invalid %s fork version %q", name, value)
		}
		if i == 0 {
			genesisVersion = phase0.Version(raw)
			fork.CurrentVersion = genesisVersion
		}
		fork.PreviousVersion, fork.CurrentVersion = fork.CurrentVersion, phase0.Version(raw)
	}

	mixes := make([]phase0.Root, preset["EPOCHS_PER_HISTORICAL_VECTOR"])
	for i := range mixes {
		mixes[i] = phase0.Root(hash)
	}
	history := preset["SLOTS_PER_HISTORICAL_ROOT"]
	return &all.BeaconState{
		Version:                     version,
		GenesisTime:                 cfg.Network.GenesisTime,
		Fork:                        fork,
		ETH1Data:                    &phase0.ETH1Data{BlockHash: hash.Bytes()},
		BlockRoots:                  make([]phase0.Root, history),
		StateRoots:                  make([]phase0.Root, history),
		RANDAOMixes:                 mixes,
		Slashings:                   make([]phase0.Gwei, preset["EPOCHS_PER_SLASHINGS_VECTOR"]),
		JustificationBits:           []byte{0},
		PreviousJustifiedCheckpoint: new(phase0.Checkpoint),
		CurrentJustifiedCheckpoint:  new(phase0.Checkpoint),
		FinalizedCheckpoint:         new(phase0.Checkpoint),
	}, genesisVersion, nil
}

func encodeState(state *all.BeaconState, codec *dynssz.DynSsz, genesisVersion phase0.Version, outputJSON bool) (*GenesisResult, error) {
	// MarshalSSZ without a preset would silently use mainnet vector lengths.
	ssz, err := state.MarshalSSZDyn(codec, nil)
	if err != nil {
		return nil, fmt.Errorf("encode %s beacon state as SSZ: %w", state.Version, err)
	}
	result := &GenesisResult{
		State:                 state,
		StateVersion:          state.Version.String(),
		Validators:            len(state.Validators),
		ETH1Hash:              common.BytesToHash(state.ETH1Data.BlockHash),
		GenesisValidatorsRoot: common.Hash(state.GenesisValidatorsRoot),
		GenesisForkVersion:    genesisVersion,
		SSZ:                   ssz,
	}
	if outputJSON {
		result.JSON, err = state.MarshalJSON()
		if err != nil {
			return nil, fmt.Errorf("encode %s beacon state as JSON: %w", state.Version, err)
		}
	}
	return result, nil
}
