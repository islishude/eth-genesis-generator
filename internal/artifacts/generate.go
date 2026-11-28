package artifacts

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	bip39 "github.com/tyler-smith/go-bip39"

	appconfig "github.com/islishude/eth-genesis-generator/internal/config"
	"github.com/islishude/eth-genesis-generator/internal/consensus"
	"github.com/islishude/eth-genesis-generator/internal/execution"
	"github.com/islishude/eth-genesis-generator/internal/keystores"
)

// Generate writes all genesis artifacts into outDir and returns their manifest metadata.
func Generate(cfg *appconfig.Config, outDir string, now time.Time) (*Manifest, error) {
	clConfigBytes, err := consensus.RenderConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("render consensus config: %w", err)
	}
	if err := ensureDirs(outDir); err != nil {
		return nil, err
	}

	mnemonic := cfg.Consensus.Mnemonic
	generatedMnemonic := false
	if mnemonic == "" {
		var err error
		mnemonic, err = generateMnemonic()
		if err != nil {
			return nil, err
		}
		generatedMnemonic = true
	}

	elGenesis, err := execution.BuildGenesis(cfg)
	if err != nil {
		return nil, fmt.Errorf("build execution genesis: %w", err)
	}
	elBytes, err := execution.MarshalGenesis(elGenesis)
	if err != nil {
		return nil, fmt.Errorf("marshal execution genesis: %w", err)
	}
	elBytes = append(elBytes, '\n')

	mnemonicsBytes := consensus.RenderMnemonics(cfg, mnemonic)

	paths := map[string][]byte{
		"execution/genesis.json":    elBytes,
		"consensus/config.yaml":     []byte(clConfigBytes),
		"validators/mnemonics.yaml": []byte(mnemonicsBytes),
	}
	for relPath, data := range paths {
		// Start private because validators/mnemonics.yaml contains secret material.
		if err := os.WriteFile(filepath.Join(outDir, filepath.FromSlash(relPath)), data, 0o600); err != nil {
			return nil, fmt.Errorf("write %s: %w", relPath, err)
		}
	}
	// Public artifacts are relaxed after writing; the mnemonic file intentionally stays 0600.
	if err := os.Chmod(filepath.Join(outDir, "execution", "genesis.json"), 0o644); err != nil {
		return nil, err
	}
	if err := os.Chmod(filepath.Join(outDir, "consensus", "config.yaml"), 0o644); err != nil {
		return nil, err
	}

	keystorePassword, err := keystores.GeneratePassword()
	if err != nil {
		return nil, fmt.Errorf("generate validator keystore password: %w", err)
	}
	keystoreResult, err := keystores.Generate(
		filepath.Join(outDir, "validators", "mnemonics.yaml"),
		outDir,
		keystorePassword,
	)
	if err != nil {
		return nil, fmt.Errorf("generate validator keystores: %w", err)
	}

	genesisResult, err := consensus.BuildGenesis(
		elGenesis,
		filepath.Join(outDir, "consensus", "config.yaml"),
		filepath.Join(outDir, "validators", "mnemonics.yaml"),
		cfg.OutputJSONEnabled(),
	)
	if err != nil {
		return nil, err
	}

	artifactPaths := []string{
		"execution/genesis.json",
		"consensus/config.yaml",
		"consensus/genesis.ssz",
		"validators/mnemonics.yaml",
		keystoreResult.PasswordPath,
	}
	artifactPaths = append(artifactPaths, keystoreResult.KeystorePaths...)

	if err := os.WriteFile(filepath.Join(outDir, "consensus", "genesis.ssz"), genesisResult.SSZ, 0o644); err != nil {
		return nil, fmt.Errorf("write consensus/genesis.ssz: %w", err)
	}
	var jsonData []byte
	if cfg.OutputJSONEnabled() {
		jsonData = append(genesisResult.JSON, '\n')
	}
	hasDepositContract, err := execution.HasGenesisDepositContract(elGenesis)
	if err != nil {
		return nil, err
	}
	var depositBlock []byte
	if hasDepositContract {
		depositBlock = []byte("0\n")
	}
	for path, data := range map[string][]byte{
		"consensus/genesis.json":               jsonData,
		"consensus/deposit_contract_block.txt": depositBlock,
	} {
		if err := writeOptionalArtifact(filepath.Join(outDir, path), data); err != nil {
			return nil, err
		}
		if data != nil {
			artifactPaths = append(artifactPaths, path)
		}
	}

	hashes, err := hashFiles(outDir, artifactPaths)
	if err != nil {
		return nil, err
	}

	manifest := &Manifest{
		NetworkName:            cfg.Network.Name,
		ChainID:                cfg.Network.ChainID,
		Fork:                   cfg.Consensus.Fork,
		GenesisTime:            cfg.Network.GenesisTime,
		ExecutionGenesisHash:   elGenesis.ToBlock().Hash().Hex(),
		GenesisValidatorsRoot:  genesisResult.GenesisValidatorsRoot.Hex(),
		GenesisForkVersion:     fmt.Sprintf("0x%x", genesisResult.GenesisForkVersion),
		StateVersion:           genesisResult.StateVersion,
		ValidatorCount:         uint64(genesisResult.Validators),
		ValidatorKeystoreCount: uint64(len(keystoreResult.KeystorePaths)),
		GeneratedMnemonic:      generatedMnemonic,
		GeneratedAtUnix:        now.Unix(),
		ArtifactHashes:         hashes,
	}

	if err := writeManifest(filepath.Join(outDir, "manifest.json"), manifest); err != nil {
		return nil, fmt.Errorf("write manifest.json: %w", err)
	}

	return manifest, nil
}

// A nil payload removes a generated file left over from an earlier invocation.
func writeOptionalArtifact(path string, data []byte) error {
	if data == nil {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	return os.Chmod(path, 0o644)
}

func generateMnemonic() (string, error) {
	entropy, err := bip39.NewEntropy(256)
	if err != nil {
		return "", err
	}
	return bip39.NewMnemonic(entropy)
}
