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
	var docs []map[string]yaml.Node
	if err := yaml.Load(data, &docs, yaml.WithAllDocuments()); err != nil {
		return nil, err
	}
	if len(docs) != 1 || len(docs[0]) == 0 {
		return nil, fmt.Errorf("expected one nonempty config mapping")
	}
	return mapping(docs[0])
}

func mapping(nodes map[string]yaml.Node) (fields, error) {
	result := make(fields, len(nodes))
	for key, node := range nodes {
		v, err := value(&node)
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
		var nodes map[string]yaml.Node
		if err := node.Decode(&nodes); err != nil {
			return "", err
		}
		m, err := mapping(nodes)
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
