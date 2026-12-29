package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

type fields map[string]string

func parse(data []byte) (fields, error) {
	// Load one document as nodes so the root mapping's tag survives decoding.
	var doc yaml.Node
	if err := yaml.Load(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected one config mapping")
	}
	result, err := mapping(doc.Content[0])
	if err == nil && len(result) == 0 {
		return nil, fmt.Errorf("expected one nonempty config mapping")
	}
	return result, err
}

func mapping(node *yaml.Node) (fields, error) {
	if tag := node.ShortTag(); tag != "!!map" {
		return nil, fmt.Errorf("unsupported YAML mapping tag %q on line %d", tag, node.Line)
	}
	var nodes map[string]yaml.Node
	if err := node.Decode(&nodes); err != nil {
		return nil, err
	}
	result := make(fields, len(nodes))
	for key, child := range nodes {
		v, err := value(&child)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		result[key] = v
	}
	return result, nil
}

// Keep scalar text intact. Fork versions have significant leading zeros and
// terminal difficulty can exceed uint64. Schedules are keyed by epoch.
func value(node *yaml.Node) (string, error) {
	var parts []string
	switch node.Kind {
	case yaml.ScalarNode:
		switch node.ShortTag() {
		case "!!null":
			// A bare list item must remain distinct from an empty schedule.
			return "null", nil
		case "!!str":
			return strconv.Quote(node.Value), nil
		}
		// An explicit tag can change the meaning of the same scalar text.
		if node.Style&yaml.TaggedStyle != 0 {
			return node.ShortTag() + " " + strconv.Quote(node.Value), nil
		}
		return node.Value, nil
	case yaml.SequenceNode:
		if tag := node.ShortTag(); tag != "!!seq" {
			return "", fmt.Errorf("unsupported YAML sequence tag %q on line %d", tag, node.Line)
		}
		for _, item := range node.Content {
			v, err := value(item)
			if err != nil {
				return "", err
			}
			parts = append(parts, v)
		}
		slices.Sort(parts)
		return "[" + strings.Join(parts, ", ") + "]", nil
	case yaml.MappingNode:
		m, err := mapping(node)
		if err != nil {
			return "", err
		}
		for _, key := range slices.Sorted(maps.Keys(m)) {
			parts = append(parts, strconv.Quote(key)+": "+m[key])
		}
		return "{" + strings.Join(parts, ", ") + "}", nil
	default:
		return "", fmt.Errorf("unsupported YAML node on line %d", node.Line)
	}
}

func diff(preset string, before, after fields) []string {
	keys := maps.Clone(before)
	maps.Copy(keys, after)
	var changes []string
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		old, had := before[key]
		current, has := after[key]
		switch {
		case !had:
			changes = append(changes, fmt.Sprintf("%s added %s = %s", preset, key, current))
		case !has:
			changes = append(changes, fmt.Sprintf("%s removed %s = %s", preset, key, old))
		case old != current:
			changes = append(changes, fmt.Sprintf("%s changed %s = %s -> %s", preset, key, old, current))
		}
	}
	return changes
}
