package config

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/ethereum/go-ethereum/params"
	"go.yaml.in/yaml/v4"
)

// BlobSchedule contains only the BPO forks requested by the user.
type BlobSchedule map[string]BlobParams

// BlobParams keeps explicit zeroes distinct from omitted fields.
type BlobParams map[string]uint64

var blobFields = []string{"epoch", "target", "max", "base_fee_update_fraction"}

var blobDefaults = map[string]*params.BlobConfig{
	"bpo1": params.DefaultBPO1BlobConfig,
	"bpo2": params.DefaultBPO2BlobConfig,
}

// SupportedBlobForks returns the BPO names accepted by the CLI and YAML config.
func SupportedBlobForks() []string {
	return slices.Sorted(maps.Keys(blobDefaults))
}

// Names lists the enabled forks in BPO1, BPO2 order, regardless of input order.
func (s BlobSchedule) Names() []string {
	return slices.Sorted(maps.Keys(s))
}

func (s *BlobSchedule) UnmarshalYAML(n *yaml.Node) error {
	parsed := make(BlobSchedule)
	err := decodeNamedMapping(n, "consensus.blob_schedule", func(name string, entry *yaml.Node) error {
		if _, exists := parsed[name]; exists {
			return fmt.Errorf("duplicate consensus.blob_schedule.%s", name)
		}
		fields := make(BlobParams)
		if err := decodeDecimalMapping(entry, "entry", fields.Add); err != nil {
			return fmt.Errorf("consensus.blob_schedule.%s: %w", name, err)
		}
		parsed[name] = fields
		return nil
	})
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// Add parses a decimal field from either a CLI assignment or a YAML entry.
func (p BlobParams) Add(key, raw string) error {
	if _, ok := p[key]; ok {
		return fmt.Errorf("duplicate %s", key)
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	p[key] = value
	return nil
}

func (p BlobParams) resolve(defaults *params.BlobConfig) (*params.BlobConfig, error) {
	for key := range p {
		if !slices.Contains(blobFields, key) {
			return nil, fmt.Errorf("unknown field %q", key)
		}
	}
	value := func(key string, fallback uint64) uint64 {
		if v, ok := p[key]; ok {
			return v
		}
		return fallback
	}
	target := value("target", uint64(defaults.Target))
	maxBlobs := value("max", uint64(defaults.Max))
	fraction := value("base_fee_update_fraction", defaults.UpdateFraction)
	// Both supported presets set MAX_BLOB_COMMITMENTS_PER_BLOCK to 4096.
	if maxBlobs == 0 || maxBlobs > 4096 {
		return nil, fmt.Errorf("max must be between 1 and 4096, got %d", maxBlobs)
	}
	if target > maxBlobs {
		return nil, fmt.Errorf("target %d exceeds max %d", target, maxBlobs)
	}
	if fraction == 0 {
		return nil, fmt.Errorf("base_fee_update_fraction must be positive")
	}
	return &params.BlobConfig{Target: int(target), Max: int(maxBlobs), UpdateFraction: fraction}, nil
}

func (c *Config) resolveBlobForks(schedule ForkSchedule, epochSeconds uint64) error {
	for _, name := range c.Consensus.BlobSchedule.Names() {
		defaults, ok := blobDefaults[name]
		if !ok {
			return fmt.Errorf("unknown consensus.blob_schedule key %q", name)
		}
		fields := c.Consensus.BlobSchedule[name]
		epoch, ok := fields["epoch"]
		if !ok {
			return fmt.Errorf("consensus.blob_schedule.%s.epoch is required", name)
		}
		if fulu, ok := schedule["fulu"]; !ok || epoch < fulu.Epoch {
			return fmt.Errorf("consensus.blob_schedule.%s requires fulu at or before epoch %d", name, epoch)
		}
		if gloas, ok := schedule["gloas"]; ok && epoch > gloas.Epoch {
			return fmt.Errorf("consensus.blob_schedule.%s cannot activate after gloas at epoch %d", name, gloas.Epoch)
		}
		if first, ok := schedule["bpo1"]; ok && epoch <= first.Epoch {
			return fmt.Errorf("consensus.blob_schedule.bpo2.epoch must be greater than bpo1 epoch %d", first.Epoch)
		}
		activation, err := c.activation(epoch, epochSeconds)
		if err != nil {
			return fmt.Errorf("consensus.blob_schedule.%s: %w", name, err)
		}
		activation.BlobConfig, err = fields.resolve(defaults)
		if err != nil {
			return fmt.Errorf("consensus.blob_schedule.%s: %w", name, err)
		}
		schedule[name] = activation
	}
	return nil
}
