// Command specdiff compares a directory of upstream configs with the pinned
// release. Only the scheduled workflow downloads files.
package main

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

const version = "v1.7.3"

//go:embed testdata/*/configs/*.yaml
var snapshots embed.FS

var presets = []string{"mainnet", "minimal"}

func baseline(preset string) (fields, error) {
	return readConfig(snapshots, "testdata/"+version+"/configs/"+preset+".yaml")
}

func readConfig(configs fs.FS, name string) (fields, error) {
	data, err := fs.ReadFile(configs, name)
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func compare(configs fs.FS) ([]string, error) {
	var changes []string
	var errs []error
	for _, preset := range presets {
		before, err := baseline(preset)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", version, preset, err))
			continue
		}
		after, err := readConfig(configs, preset+".yaml")
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", preset, err))
			continue
		}
		changes = append(changes, diff(preset, before, after)...)
	}
	return changes, errors.Join(errs...)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: specdiff <configs-directory>")
		os.Exit(2)
	}
	os.Exit(run(os.DirFS(os.Args[1]), os.Stdout, os.Stderr))
}

func run(configs fs.FS, stdout, stderr io.Writer) int {
	_, _ = fmt.Fprintln(stdout, "Comparing mainnet and minimal against ethereum/consensus-specs", version)
	changes, err := compare(configs)
	for _, change := range changes {
		_, _ = fmt.Fprintln(stdout, change)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	if len(changes) != 0 {
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "No configuration changes.")
	return 0
}
