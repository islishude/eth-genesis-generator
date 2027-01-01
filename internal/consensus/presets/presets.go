// Package presets provides the consensus-specs constants used to construct
// and encode genesis. Network settings stay in the generated config.yaml.
package presets

import (
	"embed"
	"fmt"

	dynssz "github.com/pk910/dynamic-ssz"
	"go.yaml.in/yaml/v4"
)

//go:embed mainnet.yaml minimal.yaml
var files embed.FS

// Values contains a fresh set of preset constants for one network.
type Values map[string]uint64

func Load(name string) (Values, error) {
	data, err := files.ReadFile(name + ".yaml")
	if err != nil {
		return nil, fmt.Errorf("load consensus preset %q: %w", name, err)
	}
	var values Values
	if err := yaml.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("decode consensus preset %q: %w", name, err)
	}
	return values, nil
}

// Codec keeps vector lengths and list limits local to this operation.
func (v Values) Codec() *dynssz.DynSsz {
	specs := make(map[string]any, len(v))
	for key, value := range v {
		specs[key] = value
	}
	return dynssz.NewDynSsz(specs)
}
