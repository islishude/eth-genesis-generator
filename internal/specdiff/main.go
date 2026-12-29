// Command specdiff compares a directory of upstream configs with the pinned
// release. Only the scheduled workflow downloads files.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
)

const version = "v1.7.3"

//go:embed testdata/*/configs/*.yaml
var snapshots embed.FS

var presets = []string{"mainnet", "minimal"}

func baseline(preset string) (fields, error) {
	data, err := snapshots.ReadFile("testdata/" + version + "/configs/" + preset + ".yaml")
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func compare(configs fs.FS) ([]string, error) {
	var changes []string
	for _, preset := range presets {
		before, err := baseline(preset)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", version, preset, err)
		}
		data, err := fs.ReadFile(configs, preset+".yaml")
		if err != nil {
			return nil, err
		}
		after, err := parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", preset, err)
		}
		changes = append(changes, diff(preset, before, after)...)
	}
	return changes, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: specdiff <configs-directory>")
		os.Exit(2)
	}
	fmt.Println("Comparing mainnet and minimal against ethereum/consensus-specs", version)
	changes, err := compare(os.DirFS(os.Args[1]))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if len(changes) == 0 {
		fmt.Println("No configuration changes.")
		return
	}
	for _, change := range changes {
		fmt.Println(change)
	}
	os.Exit(1)
}
