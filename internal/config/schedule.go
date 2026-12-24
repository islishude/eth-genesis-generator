package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/params"
	"go.yaml.in/yaml/v4"
)

// ForkEpochs contains explicitly scheduled post-genesis upgrades.
type ForkEpochs map[string]uint64

func (e ForkEpochs) Add(name, raw string) error {
	name = strings.ToLower(name)
	if _, exists := e[name]; exists {
		return fmt.Errorf("duplicate consensus.fork_epochs.%s", name)
	}
	epoch, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("consensus.fork_epochs.%s: %w", name, err)
	}
	e[name] = epoch
	return nil
}

func (e *ForkEpochs) UnmarshalYAML(n *yaml.Node) error {
	parsed := make(ForkEpochs)
	if err := decodeDecimalMapping(n, "consensus.fork_epochs", parsed.Add); err != nil {
		return err
	}
	*e = parsed
	return nil
}

// ForkSchedule contains active and scheduled forks.
type ForkSchedule map[string]ForkActivation

// ForkActivation uses epoch and timestamp zero for forks active at genesis.
type ForkActivation struct {
	Epoch, Timestamp uint64
	BlobConfig       *params.BlobConfig // Set only for blob-parameter-only forks.
}

func (s ForkSchedule) Timestamp(fork string) *uint64 {
	activation, ok := s[fork]
	if !ok {
		return nil
	}
	return &activation.Timestamp
}

// ResolveForkSchedule aligns the two layers at the first slot of each scheduled epoch.
func (c *Config) ResolveForkSchedule() (ForkSchedule, error) {
	active, ok := ForkIndex(c.Consensus.Fork)
	if !ok {
		return nil, fmt.Errorf("consensus.fork %q is unsupported; supported forks: %s", c.Consensus.Fork, strings.Join(forkOrder, ", "))
	}
	timing, err := c.Consensus.ResolveTiming()
	if err != nil {
		return nil, err
	}
	slotsPerEpoch := uint64(32)
	if c.Consensus.PresetBase == "minimal" {
		slotsPerEpoch = 8
	}
	epochSeconds := slotsPerEpoch * timing.SecondsPerSlot // ResolveTiming bounds seconds to MaxUint64 / 1000.
	epochs := c.Consensus.ForkEpochs
	for name := range epochs {
		idx, ok := ForkIndex(name)
		if !ok || name != forkOrder[idx] {
			return nil, fmt.Errorf("unknown consensus.fork_epochs key %q", name)
		}
		if idx <= active {
			return nil, fmt.Errorf("consensus.fork_epochs.%s is already active at genesis", name)
		}
	}
	schedule := make(ForkSchedule)
	var previous uint64
	for i, name := range forkOrder {
		if i <= active {
			schedule[name] = ForkActivation{}
			continue
		}
		epoch, scheduled := epochs[name]
		if !scheduled {
			continue
		}
		if _, ok := schedule[forkOrder[i-1]]; !ok {
			return nil, fmt.Errorf("consensus.fork_epochs.%s requires scheduling %s", name, forkOrder[i-1])
		}
		if epoch <= previous || epoch == math.MaxUint64 {
			return nil, fmt.Errorf("consensus.fork_epochs.%s must be greater than %d and below the far future epoch", name, previous)
		}
		activation, err := c.activation(epoch, epochSeconds)
		if err != nil {
			return nil, fmt.Errorf("consensus.fork_epochs.%s: %w", name, err)
		}
		schedule[name] = activation
		previous = epoch
	}
	if err := c.resolveBlobForks(schedule, epochSeconds); err != nil {
		return nil, err
	}
	return schedule, nil
}

func (c *Config) activation(epoch, epochSeconds uint64) (ForkActivation, error) {
	if epoch == 0 {
		return ForkActivation{}, nil
	}
	if epoch > (math.MaxUint64-c.Network.GenesisTime)/epochSeconds {
		return ForkActivation{}, fmt.Errorf("epoch %d overflows the activation timestamp", epoch)
	}
	return ForkActivation{Epoch: epoch, Timestamp: c.Network.GenesisTime + epoch*epochSeconds}, nil
}
