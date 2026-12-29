package consensus

import (
	"fmt"
	"strings"

	appconfig "github.com/islishude/eth-genesis-generator/internal/config"
)

const farFutureEpoch = uint64(^uint64(0))

type chainSpecValues struct {
	MinPerEpochChurnLimit                uint64
	MaxPerEpochActivationChurnLimit      uint64
	MinPerEpochChurnLimitElectra         uint64
	MaxPerEpochActivationExitChurnLimit  uint64
	ChurnLimitQuotientGloas              uint64
	ConsolidationChurnLimitQuotient      uint64
	MaxPerEpochActivationChurnLimitGloas uint64
}

// RenderConfig renders the consensus config.yaml consumed by eth-beacon-genesis and clients.
func RenderConfig(cfg *appconfig.Config) (string, error) {
	schedule, err := cfg.ResolveForkSchedule()
	if err != nil {
		return "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "PRESET_BASE: %q\n", cfg.Consensus.PresetBase)
	fmt.Fprintf(&b, "CONFIG_NAME: %q\n\n", cfg.Network.Name)

	fmt.Fprintln(&b, "# Transition")
	fmt.Fprintln(&b, "TERMINAL_TOTAL_DIFFICULTY: 0")
	fmt.Fprintln(&b, "TERMINAL_BLOCK_HASH: 0x0000000000000000000000000000000000000000000000000000000000000000")
	fmt.Fprintf(&b, "TERMINAL_BLOCK_HASH_ACTIVATION_EPOCH: %d\n\n", farFutureEpoch)

	fmt.Fprintln(&b, "# Genesis")
	fmt.Fprintf(&b, "MIN_GENESIS_ACTIVE_VALIDATOR_COUNT: %d\n", cfg.Consensus.ValidatorCount)
	fmt.Fprintf(&b, "MIN_GENESIS_TIME: %d\n", cfg.Network.GenesisTime)
	fmt.Fprintf(
		&b,
		"GENESIS_FORK_VERSION: %s\n",
		appconfig.ForkVersion(cfg.Network.ChainID, "phase0", cfg.Consensus.ForkVersions),
	)
	fmt.Fprintln(&b, "GENESIS_DELAY: 0")
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, "# Forking")
	for _, fork := range appconfig.SupportedForks() {
		if fork == "phase0" {
			continue
		}
		epoch := farFutureEpoch
		if activation, ok := schedule[fork]; ok {
			epoch = activation.Epoch
		}
		fmt.Fprintf(&b, "%s: %s\n", appconfig.ForkVersionField(fork), appconfig.ForkVersion(cfg.Network.ChainID, fork, cfg.Consensus.ForkVersions))
		fmt.Fprintf(&b, "%s: %d\n", appconfig.ForkEpochField(fork), epoch)
	}

	timing, err := cfg.Consensus.ResolveTiming()
	if err != nil {
		return "", err
	}
	fmt.Fprintln(&b, "# Time parameters")
	for _, param := range timing.Parameters {
		fmt.Fprintf(&b, "%s: %d\n", param.Name, param.Value)
	}
	fmt.Fprintln(&b)
	writeChainSpec(&b, cfg, timing)

	fmt.Fprintln(&b, "# Scheduling")
	if len(cfg.Consensus.BlobSchedule) == 0 {
		fmt.Fprintln(&b, "BLOB_SCHEDULE: []")
	} else {
		fmt.Fprintln(&b, "BLOB_SCHEDULE:")
		for _, name := range cfg.Consensus.BlobSchedule.Names() {
			fork := schedule[name]
			fmt.Fprintf(&b, "  - EPOCH: %d\n    MAX_BLOBS_PER_BLOCK: %d\n", fork.Epoch, fork.BlobConfig.Max)
		}
	}
	// A local execution genesis has no public network gas limit upgrades.
	fmt.Fprintln(&b, "GAS_LIMIT_SCHEDULE: []")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "# Fast confirmation rule")
	fmt.Fprintln(&b, "CONFIRMATION_BYZANTINE_THRESHOLD: 25")

	return b.String(), nil
}

func writeChainSpec(b *strings.Builder, cfg *appconfig.Config, timing *appconfig.ResolvedTiming) {
	values := chainSpecForPreset(cfg.Consensus.PresetBase)

	fmt.Fprintln(b, "# Validator cycle")
	fmt.Fprintln(b, "INACTIVITY_SCORE_BIAS: 4")
	fmt.Fprintln(b, "INACTIVITY_SCORE_RECOVERY_RATE: 16")
	fmt.Fprintln(b, "EJECTION_BALANCE: 16000000000")
	fmt.Fprintf(b, "MIN_PER_EPOCH_CHURN_LIMIT: %d\n", values.MinPerEpochChurnLimit)
	fmt.Fprintf(b, "CHURN_LIMIT_QUOTIENT: %d\n", timing.ChurnLimitQuotient)
	fmt.Fprintf(b, "MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT: %d\n", values.MaxPerEpochActivationChurnLimit)
	fmt.Fprintf(b, "MIN_PER_EPOCH_CHURN_LIMIT_ELECTRA: %d\n", values.MinPerEpochChurnLimitElectra)
	fmt.Fprintf(b, "MAX_PER_EPOCH_ACTIVATION_EXIT_CHURN_LIMIT: %d\n", values.MaxPerEpochActivationExitChurnLimit)
	fmt.Fprintf(b, "CHURN_LIMIT_QUOTIENT_GLOAS: %d\n", values.ChurnLimitQuotientGloas)
	fmt.Fprintf(b, "CONSOLIDATION_CHURN_LIMIT_QUOTIENT: %d\n", values.ConsolidationChurnLimitQuotient)
	fmt.Fprintf(b, "MAX_PER_EPOCH_ACTIVATION_CHURN_LIMIT_GLOAS: %d\n\n", values.MaxPerEpochActivationChurnLimitGloas)

	fmt.Fprintln(b, "# Fork choice")
	fmt.Fprintln(b, "PROPOSER_SCORE_BOOST: 40")
	fmt.Fprintln(b, "REORG_HEAD_WEIGHT_THRESHOLD: 20")
	fmt.Fprintln(b, "REORG_PARENT_WEIGHT_THRESHOLD: 160")
	fmt.Fprintln(b, "REORG_MAX_EPOCHS_SINCE_FINALIZATION: 2")
	// EIP-8560 has its own network activation epoch, independent of Gloas.
	fmt.Fprintf(b, "ATTESTER_SLASHINGS_DISABLED_EPOCH: %d\n", farFutureEpoch)
	fmt.Fprintln(b)

	fmt.Fprintln(b, "# Deposit contract")
	fmt.Fprintf(b, "DEPOSIT_CHAIN_ID: %d\n", cfg.Network.ChainID)
	fmt.Fprintf(b, "DEPOSIT_NETWORK_ID: %d\n", cfg.Network.ChainID)
	fmt.Fprintf(b, "DEPOSIT_CONTRACT_ADDRESS: %q\n\n", cfg.Consensus.DepositContractAddress)

	fmt.Fprintln(b, "# Networking")
	fmt.Fprintln(b, "MAX_PAYLOAD_SIZE: 10485760")
	fmt.Fprintln(b, "MAX_REQUEST_BLOCKS: 1024")
	fmt.Fprintln(b, "EPOCHS_PER_SUBNET_SUBSCRIPTION: 256")
	fmt.Fprintf(b, "MIN_EPOCHS_FOR_BLOCK_REQUESTS: %d\n", timing.MinEpochsForBlockRequests)
	fmt.Fprintln(b, "ATTESTATION_PROPAGATION_SLOT_RANGE: 32")
	fmt.Fprintln(b, "MAXIMUM_GOSSIP_CLOCK_DISPARITY: 500")
	fmt.Fprintln(b, "MESSAGE_DOMAIN_INVALID_SNAPPY: 0x00000000")
	fmt.Fprintln(b, "MESSAGE_DOMAIN_VALID_SNAPPY: 0x01000000")
	fmt.Fprintln(b, "SUBNETS_PER_NODE: 2")
	fmt.Fprintln(b, "ATTESTATION_SUBNET_COUNT: 64")
	fmt.Fprintln(b, "ATTESTATION_SUBNET_EXTRA_BITS: 0")
	fmt.Fprintln(b, "ATTESTATION_SUBNET_PREFIX_BITS: 6")
	fmt.Fprintln(b, "MAX_REQUEST_BLOCKS_DENEB: 128")
	fmt.Fprintln(b, "MIN_EPOCHS_FOR_BLOB_SIDECARS_REQUESTS: 4096")
	fmt.Fprintln(b, "BLOB_SIDECAR_SUBNET_COUNT: 6")
	fmt.Fprintln(b, "MAX_BLOBS_PER_BLOCK: 6")
	fmt.Fprintln(b, "MAX_REQUEST_BLOB_SIDECARS: 768")
	fmt.Fprintln(b, "BLOB_SIDECAR_SUBNET_COUNT_ELECTRA: 9")
	fmt.Fprintln(b, "MAX_BLOBS_PER_BLOCK_ELECTRA: 9")
	fmt.Fprintln(b, "MAX_REQUEST_BLOB_SIDECARS_ELECTRA: 1152")
	fmt.Fprintln(b, "NUMBER_OF_CUSTODY_GROUPS: 128")
	fmt.Fprintln(b, "DATA_COLUMN_SIDECAR_SUBNET_COUNT: 128")
	fmt.Fprintln(b, "MAX_REQUEST_DATA_COLUMN_SIDECARS: 16384")
	fmt.Fprintln(b, "SAMPLES_PER_SLOT: 8")
	fmt.Fprintln(b, "CUSTODY_REQUIREMENT: 4")
	fmt.Fprintln(b, "VALIDATOR_CUSTODY_REQUIREMENT: 8")
	fmt.Fprintln(b, "BALANCE_PER_ADDITIONAL_CUSTODY_GROUP: 32000000000")
	fmt.Fprintln(b, "MIN_EPOCHS_FOR_DATA_COLUMN_SIDECARS_REQUESTS: 4096")
	fmt.Fprintln(b, "MAX_REQUEST_PAYLOADS: 128")
	fmt.Fprintln(b, "MIN_TRANSACTION_GAS: 4096")
	fmt.Fprintln(b, "EPOCHS_PER_SHUFFLING_PHASE: 256")
	fmt.Fprintln(b, "PROPOSER_SELECTION_GAP: 2")
	fmt.Fprintln(b, "MAX_REQUEST_INCLUSION_LIST: 16")
	fmt.Fprintln(b, "MAX_BYTES_PER_INCLUSION_LIST: 8192")
	fmt.Fprintln(b)
}

func chainSpecForPreset(presetBase string) chainSpecValues {
	// https://github.com/ethereum/consensus-specs/blob/v1.7.3/configs/minimal.yaml
	if strings.EqualFold(presetBase, "minimal") {
		return chainSpecValues{
			MinPerEpochChurnLimit:                2,
			MaxPerEpochActivationChurnLimit:      4,
			MinPerEpochChurnLimitElectra:         64000000000,
			MaxPerEpochActivationExitChurnLimit:  128000000000,
			ChurnLimitQuotientGloas:              16,
			ConsolidationChurnLimitQuotient:      32,
			MaxPerEpochActivationChurnLimitGloas: 128000000000,
		}
	}

	// https://github.com/ethereum/consensus-specs/blob/v1.7.3/configs/mainnet.yaml
	return chainSpecValues{
		MinPerEpochChurnLimit:                4,
		MaxPerEpochActivationChurnLimit:      8,
		MinPerEpochChurnLimitElectra:         128000000000,
		MaxPerEpochActivationExitChurnLimit:  256000000000,
		ChurnLimitQuotientGloas:              32768,
		ConsolidationChurnLimitQuotient:      65536,
		MaxPerEpochActivationChurnLimitGloas: 256000000000,
	}
}

// RenderMnemonics renders validator input for eth-beacon-genesis.
func RenderMnemonics(cfg *appconfig.Config, mnemonic string) string {
	return fmt.Sprintf(`- mnemonic: %q
  start: 0
  count: %d
  balance: %d
  wd_address: %q
  wd_prefix: %q
  status: 0
`, mnemonic, cfg.Consensus.ValidatorCount, cfg.Consensus.ValidatorBalanceGwei, cfg.Consensus.WithdrawalAddress, cfg.Consensus.WithdrawalPrefix)
}
