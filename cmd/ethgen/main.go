package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/islishude/eth-genesis-generator/internal/artifacts"
	appconfig "github.com/islishude/eth-genesis-generator/internal/config"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	cmd := newCommand(stdout, stderr)
	args, err := parseFlagArgs(cmd, args)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if err := cmd.Run(context.Background(), append([]string{cmd.Name}, args...)); err != nil {
		if msg := err.Error(); msg != "" {
			_, _ = fmt.Fprintln(stderr, msg)
		}
		if exitErr, ok := err.(interface{ ExitCode() int }); ok {
			return exitErr.ExitCode()
		}
		return 1
	}
	return 0
}

// Preserve v2's flag syntax and stop at the first positional argument.
// v3 otherwise accepts empty boolean values and parses flags after positionals.
func parseFlagArgs(cmd *cli.Command, args []string) ([]string, error) {
	flags := flag.NewFlagSet(cmd.Name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var help, version bool
	flags.BoolVar(&help, "help", false, "")
	flags.BoolVar(&help, "h", false, "")
	if len(cmd.Commands) != 0 {
		flags.BoolVar(&version, "version", false, "")
		flags.BoolVar(&version, "v", false, "")
	}
	for _, option := range cmd.Flags {
		for _, name := range option.Names() {
			if _, ok := option.(*cli.BoolFlag); ok {
				flags.Bool(name, false, "")
			} else {
				flags.String(name, "", "")
			}
		}
	}
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	flagCount := len(args) - flags.NArg()
	flagArgs := args[:flagCount:flagCount]
	subcommand := cmd.Command(flags.Arg(0))
	if help || version || subcommand == nil {
		return flagArgs, nil
	}
	subArgs, err := parseFlagArgs(subcommand, flags.Args()[1:])
	if err != nil {
		return nil, err
	}
	return append(append(flagArgs, flags.Arg(0)), subArgs...), nil
}

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

func newCommand(stdout, stderr io.Writer) *cli.Command {
	return &cli.Command{
		Name:            "ethgen",
		Version:         buildVersion(),
		Usage:           "Generate local Ethereum PoS devnet genesis artifacts",
		Writer:          stdout,
		ErrWriter:       stderr,
		HideHelpCommand: true,
		// Let run report errors and return the exit code to main.
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if err := cli.ShowRootCommandHelp(cmd); err != nil {
				return err
			}
			return cli.Exit("", 2)
		},
		Commands: []*cli.Command{
			{
				Name:  "all",
				Usage: "Write genesis.yaml and generate all artifacts in a new or empty directory",
				Flags: configFlags("new or empty directory for genesis.yaml and artifacts"),
				Action: func(_ context.Context, cmd *cli.Command) error {
					now := time.Now()
					path, err := writeConfig(cmd, stdout, true, now)
					if err != nil {
						return err
					}
					return runGenerate(path, cmd.String("out"), stdout, now)
				},
			},
			{
				Name:  "init",
				Usage: "Write a configurable genesis.yaml template",
				Flags: append(configFlags("directory to write genesis.yaml into"), &cli.BoolFlag{
					Name: "force", Usage: "overwrite an existing genesis.yaml",
				}),
				Action: func(_ context.Context, cmd *cli.Command) error {
					_, err := writeConfig(cmd, stdout, false, time.Now())
					return err
				},
			},
			{
				Name:  "generate",
				Usage: "Generate all genesis artifacts from genesis.yaml",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "config",
						Usage:    "path to genesis.yaml",
						Required: true,
					},
					&cli.StringFlag{
						Name:  "out",
						Usage: "directory to write generated artifacts into",
						Value: "./artifacts",
					},
				},
				Action: func(_ context.Context, cmd *cli.Command) error {
					return runGenerate(cmd.String("config"), cmd.String("out"), stdout, time.Now())
				},
			},
		},
	}
}

func configFlags(outUsage string) []cli.Flag {
	flags := []cli.Flag{
		&cli.StringFlag{
			Name:  "out",
			Usage: outUsage,
			Value: "./devnet",
		},
		&cli.StringFlag{
			Name:  "network-name",
			Usage: "network name to write into genesis.yaml",
			Value: appconfig.DefaultNetworkName,
		},
		&cli.Uint64Flag{
			Name:  "chain-id",
			Usage: "execution and deposit chain ID",
			Value: appconfig.DefaultChainID,
		},
		&cli.Uint64Flag{
			Name:  "genesis-time",
			Usage: "Unix genesis timestamp; 0 means generate uses current time + 60 seconds",
			Value: 0,
		},
		&cli.Uint64Flag{
			Name:  "gas-limit",
			Usage: "execution genesis gas limit",
			Value: appconfig.DefaultGasLimit,
		},
		&cli.StringFlag{
			Name:  "base-fee-per-gas",
			Usage: "execution genesis base fee in wei per gas (decimal uint256)",
			Value: appconfig.DefaultBaseFeePerGas,
		},
		&cli.StringFlag{
			Name:  "execution-contracts",
			Value: appconfig.ExecutionContractsProfileSystem,
			Usage: fmt.Sprintf("execution contract predeploy profiles; comma-separated supported profiles: %s", appconfig.SupportedExecutionContractProfiles()),
		},
		&cli.StringSliceFlag{
			Name:   "prefund",
			Usage:  "prefunded execution account as ADDRESS=AMOUNT; repeatable",
			Config: cli.StringConfig{TrimSpace: true},
		},
		&cli.StringSliceFlag{
			Name:   "fork-epoch",
			Usage:  "post-genesis upgrade as FORK=EPOCH; repeatable",
			Config: cli.StringConfig{TrimSpace: true},
		},
		&cli.StringSliceFlag{
			Name:   "consensus-param",
			Usage:  "consensus time parameter as KEY=VALUE; repeatable",
			Config: cli.StringConfig{TrimSpace: true},
		},
		&cli.StringFlag{
			Name:  "fork",
			Usage: fmt.Sprintf("consensus fork activated at genesis; supported: %s", joinForks()),
			Value: appconfig.DefaultFork,
		},
		&cli.StringFlag{
			Name:  "preset-base",
			Usage: "consensus preset base",
			Value: appconfig.DefaultPresetBase,
		},
		&cli.Uint64Flag{
			Name:  "validator-count",
			Usage: "number of pre-filled validators",
			Value: appconfig.DefaultValidatorCount,
		},
		&cli.Uint64Flag{
			Name:  "validator-balance-gwei",
			Usage: "initial validator balance in gwei",
			Value: appconfig.DefaultValidatorBalanceGwei,
		},
		&cli.StringFlag{
			Name:  "mnemonic",
			Usage: "validator mnemonic; empty means generate a new 24-word mnemonic during generate",
			Value: "",
		},
		&cli.StringFlag{
			Name:  "withdrawal-address",
			Usage: "validator withdrawal Ethereum address",
			Value: appconfig.DefaultWithdrawalAddress,
		},
		&cli.StringFlag{
			Name:  "withdrawal-prefix",
			Usage: "one-byte 0x-prefixed withdrawal credential prefix",
			Value: appconfig.DefaultWithdrawalPrefix,
		},
		&cli.StringFlag{
			Name:  "deposit-contract-address",
			Usage: "deposit contract Ethereum address",
			Value: appconfig.DefaultDepositContractAddress,
		},
		&cli.BoolFlag{
			Name:  "output-json",
			Usage: "write consensus/genesis.json during generate",
			Value: true,
		},
	}
	for _, name := range appconfig.SupportedBlobForks() {
		flags = append(flags, &cli.StringSliceFlag{
			Name:   name,
			Usage:  "blob fork as epoch=N[,target=N][,max=N][,base_fee_update_fraction=N] (epoch 0 activates at genesis)",
			Config: cli.StringConfig{TrimSpace: true},
		})
	}
	return flags
}

func parseAssignments(cmd *cli.Command, flag, form string, add func(string, string) error) error {
	for _, entry := range cmd.StringSlice(flag) {
		name, raw, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			return fmt.Errorf("%s %q must be %s", flag, entry, form)
		}
		if err := add(name, raw); err != nil {
			return err
		}
	}
	return nil
}

func writeConfig(cmd *cli.Command, stdout io.Writer, requireEmpty bool, now time.Time) (string, error) {
	cfg := appconfig.DefaultInitConfig()
	cfg.Network.Name = cmd.String("network-name")
	cfg.Network.ChainID = cmd.Uint64("chain-id")
	cfg.Network.GenesisTime = cmd.Uint64("genesis-time")
	cfg.Execution.GasLimit = cmd.Uint64("gas-limit")
	cfg.Execution.BaseFeePerGas = cmd.String("base-fee-per-gas")
	cfg.Consensus.Fork = cmd.String("fork")
	cfg.Consensus.PresetBase = cmd.String("preset-base")
	cfg.Consensus.ValidatorCount = cmd.Uint64("validator-count")
	cfg.Consensus.ValidatorBalanceGwei = cmd.Uint64("validator-balance-gwei")
	cfg.Consensus.Mnemonic = cmd.String("mnemonic")
	cfg.Consensus.WithdrawalAddress = cmd.String("withdrawal-address")
	cfg.Consensus.WithdrawalPrefix = cmd.String("withdrawal-prefix")
	cfg.Consensus.DepositContractAddress = cmd.String("deposit-contract-address")
	cfg.Consensus.OutputJSON = new(cmd.Bool("output-json"))

	if cmd.IsSet("fork-epoch") {
		cfg.Consensus.ForkEpochs = make(appconfig.ForkEpochs)
		if err := parseAssignments(cmd, "fork-epoch", "FORK=EPOCH", cfg.Consensus.ForkEpochs.Add); err != nil {
			return "", err
		}
	}
	cfg.Consensus.BlobSchedule = make(appconfig.BlobSchedule)
	for _, name := range appconfig.SupportedBlobForks() {
		if !cmd.IsSet(name) {
			continue
		}
		fields := make(appconfig.BlobParams)
		if err := parseAssignments(cmd, name, "KEY=VALUE", fields.Add); err != nil {
			return "", fmt.Errorf("--%s: %w", name, err)
		}
		cfg.Consensus.BlobSchedule[name] = fields
	}
	if cmd.IsSet("consensus-param") {
		cfg.Consensus.Params = make(appconfig.ConsensusParams)
		if err := parseAssignments(cmd, "consensus-param", "KEY=VALUE", cfg.Consensus.Params.Add); err != nil {
			return "", err
		}
	}
	if cmd.IsSet("execution-contracts") {
		contracts, err := appconfig.ParseExecutionContractProfiles(cmd.String("execution-contracts"))
		if err != nil {
			return "", err
		}
		cfg.Execution.Contracts = contracts
	}
	if cmd.IsSet("prefund") {
		prefund, err := appconfig.ParsePrefundEntries(cmd.StringSlice("prefund"))
		if err != nil {
			return "", err
		}
		cfg.Execution.Prefund = prefund
	}
	if err := cfg.ValidateInit(now); err != nil {
		return "", err
	}

	path, err := appconfig.WriteInitConfig(cfg, cmd.String("out"), cmd.Bool("force"), requireEmpty)
	if err != nil {
		return "", err
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", path)
	return path, nil
}

// runGenerate loads a config file and writes all genesis artifacts.
func runGenerate(path, out string, stdout io.Writer, now time.Time) error {
	cfg, err := appconfig.LoadFile(path, now)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	manifest, err := artifacts.Generate(cfg, out, now)
	if err != nil {
		return fmt.Errorf("generate artifacts: %w", err)
	}

	_, _ = fmt.Fprintf(stdout, "wrote artifacts to %s\n", out)
	_, _ = fmt.Fprintf(stdout, "execution genesis hash: %s\n", manifest.ExecutionGenesisHash)
	_, _ = fmt.Fprintf(stdout, "consensus state version: %s\n", manifest.StateVersion)
	_, _ = fmt.Fprintf(stdout, "validators: %d\n", manifest.ValidatorCount)
	_, _ = fmt.Fprintf(stdout, "validator keystores: %d\n", manifest.ValidatorKeystoreCount)
	_, _ = fmt.Fprintf(stdout, "validator keystore password: %s\n", filepath.Join(out, "validators", "keystores", "password.txt"))
	return nil
}

func joinForks() string {
	forks := appconfig.SupportedForks()
	if len(forks) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString(forks[0])
	for _, fork := range forks[1:] {
		out.WriteString(", " + fork)
	}
	return out.String()
}
