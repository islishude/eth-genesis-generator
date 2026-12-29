package config

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// ConsensusParams holds only the overrides supplied by the user.
type ConsensusParams map[string]uint64

type timeDefault struct {
	name             string
	mainnet, minimal uint64
}

var timeDefaults = []timeDefault{
	{"SECONDS_PER_SLOT", 12, 6},
	{"SLOT_DURATION_MS", 12000, 6000},
	{"SECONDS_PER_ETH1_BLOCK", 14, 14},
	{"MIN_VALIDATOR_WITHDRAWABILITY_DELAY", 256, 256},
	{"SHARD_COMMITTEE_PERIOD", 256, 64},
	{"ETH1_FOLLOW_DISTANCE", 2048, 16},
	{"PROPOSER_REORG_CUTOFF_BPS", 1667, 1667},
	{"ATTESTATION_DUE_BPS", 3333, 3333},
	{"AGGREGATE_DUE_BPS", 6667, 6667},
	{"SYNC_MESSAGE_DUE_BPS", 3333, 3333},
	{"CONTRIBUTION_DUE_BPS", 6667, 6667},
	{"MIN_BUILDER_WITHDRAWABILITY_DELAY", 64, 2},
	{"ATTESTATION_DUE_BPS_GLOAS", 2500, 2500},
	{"AGGREGATE_DUE_BPS_GLOAS", 5000, 5000},
	{"SYNC_MESSAGE_DUE_BPS_GLOAS", 2500, 2500},
	{"CONTRIBUTION_DUE_BPS_GLOAS", 5000, 5000},
	{"PAYLOAD_DUE_BPS", 5000, 5000},
	{"PAYLOAD_ATTESTATION_DUE_BPS", 7500, 7500},
	{"VIEW_FREEZE_CUTOFF_BPS", 7500, 7500},
	{"INCLUSION_LIST_SUBMISSION_DUE_BPS", 6667, 6667},
	{"PROPOSER_INCLUSION_LIST_CUTOFF_BPS", 9167, 9167},
}

// Add parses one decimal override shared by CLI and YAML inputs.
func (p ConsensusParams) Add(name, raw string) error {
	if _, ok := p[name]; ok {
		return fmt.Errorf("duplicate consensus.params.%s", name)
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("consensus.params.%s: %w", name, err)
	}
	p[name] = value
	return nil
}

// UnmarshalYAML reads the scalar text directly to reject lossy numeric coercions.
func (p *ConsensusParams) UnmarshalYAML(n *yaml.Node) error {
	parsed := make(ConsensusParams)
	if err := decodeDecimalMapping(n, "consensus.params", parsed.Add); err != nil {
		return err
	}
	*p = parsed
	return nil
}

// Walk the original keys so null names and duplicates through aliases reach validation.
func decodeNamedMapping(n *yaml.Node, field string, add func(string, *yaml.Node) error) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("%s must be a mapping", field)
	}
	for i := 0; i < len(n.Content); i += 2 {
		key, v := n.Content[i], n.Content[i+1]
		if key.Kind == yaml.AliasNode {
			key = key.Alias
		}
		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
			return fmt.Errorf("%s key on line %d must be a name", field, key.Line)
		}
		if v.Kind == yaml.AliasNode {
			v = v.Alias
		}
		if err := add(key.Value, v); err != nil {
			return err
		}
	}
	return nil
}

func decodeDecimalMapping(n *yaml.Node, field string, add func(string, string) error) error {
	return decodeNamedMapping(n, field, func(key string, v *yaml.Node) error {
		// The YAML resolver labels some plain decimal spellings (such as 08)
		// as floats. Add parses the original digits in base 10 on both paths.
		if v.Kind != yaml.ScalarNode || (v.Style != 0 && v.ShortTag() != "!!int") {
			return fmt.Errorf("%s.%s must be an unsigned decimal integer", field, key)
		}
		return add(key, v.Value)
	})
}

// TimeParameter is one resolved entry in Beacon config order.
type TimeParameter struct {
	Name  string
	Value uint64
}

// ResolvedTiming includes the networking window derived from the withdrawal delay.
type ResolvedTiming struct {
	SecondsPerSlot            uint64
	Parameters                []TimeParameter
	ChurnLimitQuotient        uint64
	MinEpochsForBlockRequests uint64
}

func (p ConsensusParams) validateOverrides() error {
	for name, value := range p {
		if !slices.ContainsFunc(timeDefaults, func(d timeDefault) bool { return d.name == name }) {
			return fmt.Errorf("unknown consensus.params.%s", name)
		}
		if name == "SECONDS_PER_ETH1_BLOCK" && value == 0 {
			return fmt.Errorf("consensus.params.%s must be positive", name)
		}
		if strings.Contains(name, "_BPS") && value > 10000 {
			return fmt.Errorf("consensus.params.%s exceeds 10000 basis points", name)
		}
	}
	return nil
}

// ResolveTiming validates overrides and applies them to the selected preset.
func (c ConsensusConfig) ResolveTiming() (*ResolvedTiming, error) {
	if c.PresetBase != "mainnet" && c.PresetBase != "minimal" {
		return nil, fmt.Errorf("consensus.preset_base must be mainnet or minimal, got %q", c.PresetBase)
	}
	if err := c.Params.validateOverrides(); err != nil {
		return nil, err
	}
	seconds, hasSeconds := c.Params["SECONDS_PER_SLOT"]
	ms, hasMS := c.Params["SLOT_DURATION_MS"]
	if hasSeconds && (seconds == 0 || seconds > math.MaxUint64/1000) {
		return nil, fmt.Errorf("consensus.params.SECONDS_PER_SLOT must be positive and fit in uint64 milliseconds")
	}
	if hasMS && (ms == 0 || ms%1000 != 0) {
		return nil, fmt.Errorf("consensus.params.SLOT_DURATION_MS must be a positive whole number of seconds in milliseconds")
	}
	if hasSeconds && hasMS && seconds*1000 != ms {
		return nil, fmt.Errorf("consensus.params.SECONDS_PER_SLOT and SLOT_DURATION_MS disagree")
	}
	result := &ResolvedTiming{Parameters: make([]TimeParameter, 0, len(timeDefaults)), ChurnLimitQuotient: 65536}
	minimal := c.PresetBase == "minimal"
	if minimal {
		result.ChurnLimitQuotient = 32
	}
	for _, d := range timeDefaults {
		v := d.mainnet
		if minimal {
			v = d.minimal
		}
		if override, ok := c.Params[d.name]; ok {
			v = override
		} else if d.name == "SECONDS_PER_SLOT" && hasMS {
			v = ms / 1000
		} else if d.name == "SLOT_DURATION_MS" && hasSeconds {
			v = seconds * 1000
		}
		if d.name == "SECONDS_PER_SLOT" {
			result.SecondsPerSlot = v
		}
		if d.name == "MIN_VALIDATOR_WITHDRAWABILITY_DELAY" {
			halfChurn := result.ChurnLimitQuotient / 2
			if v > math.MaxUint64-halfChurn {
				return nil, fmt.Errorf("consensus.params.%s overflows MIN_EPOCHS_FOR_BLOCK_REQUESTS", d.name)
			}
			result.MinEpochsForBlockRequests = v + halfChurn
		}
		result.Parameters = append(result.Parameters, TimeParameter{d.name, v})
	}
	return result, nil
}
