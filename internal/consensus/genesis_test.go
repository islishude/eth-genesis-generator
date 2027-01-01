package consensus

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/all"

	"github.com/islishude/eth-genesis-generator/internal/config"
	"github.com/islishude/eth-genesis-generator/internal/consensus/presets"
	"github.com/islishude/eth-genesis-generator/internal/execution"
	"github.com/islishude/eth-genesis-generator/internal/keystores"
)

// These SHA-256 digests are from the files written by the reference CLI
// at 60510e733db2ae0fdfdc0f0da4e822348193d270. JSON includes the trailing
// newline. Reproduce them with the fixed inputs below before changing them.
func TestGenesisCompatibility(t *testing.T) {
	var cfg config.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Network.GenesisTime = 1_700_000_100
	// Derive once for all forks. BLS credentials also need the parent key.
	cfg.Consensus.WithdrawalPrefix = "0x00"
	const mnemonic = "legal winner thank year wave sausage worth useful legal winner thank yellow"
	dir := t.TempDir()
	path := filepath.Join(dir, "mnemonics.yaml")
	if err := os.WriteFile(path, []byte(RenderMnemonics(&cfg, mnemonic)), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, err := keystores.Generate(path, dir, "test-password")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("genesis alias", func(t *testing.T) {
		checkGenesisAlias(t, keys.PublicKeys[:1])
	})
	for _, tc := range []struct {
		preset, fork string
		count        uint64
		prefix       string
		eth          uint64
		ssz, json    string
	}{
		{"minimal", "phase0", 64, "0x02", 32,
			"213847ff8ed9d4fb12aed7d64b970ebef6aa537464d4d1eae66cc28499f9a13e",
			"b4a378f1ceff8579e2b49297ed5f3210ea471c4463ac0e1cf68a6f0247f4c1d6"},
		{"minimal", "altair", 64, "0x02", 32,
			"c7dff03a98779af97f5298332998431a382069520d6401bba16f750295354185",
			"7754f5a5b56ea40dd30c906f979f0fc9a63a9583d7b7bec1103951b0ff0f53ec"},
		{"minimal", "bellatrix", 64, "0x02", 32,
			"6433763ba87606206810c1ad941679d5a5765bc7605dae9036c79d7afc5e0ca4",
			"f0f6ef3e1024a1227a7a5a8e3d0ee21c1ed2456f68c2f2cae54d2ce429d42a10"},
		{"minimal", "capella", 64, "0x02", 32,
			"820c2697610d183560d05ba4982c2ecae838509c130e26f0462e3f8d435c059c",
			"40002399fe480705f88b82fd2eb425377650acaa8285659f9d0d80ba573fd143"},
		{"minimal", "deneb", 64, "0x02", 32,
			"da6fab49d0689270cbbfe5cd15dbdea2802c3449ce15adaf88be7462acc26d12",
			"724c56d1ce6450ebfd9654803f4640d04416876efedc5dfa1c2b3d3868ddeaad"},
		{"minimal", "electra", 64, "0x02", 32,
			"d61c4dcdef785df49fd221fd6f9eaa6a2f1c34167efa37331f3530872f583cbe",
			"0a9a9c45c3290847b0ad063c57f22216675054a07a3861835427b2b964ec08f4"},
		{"minimal", "fulu", 64, "0x02", 32,
			"f753d3a6e3e4ca26109e4adad485a6ad6c7262db241cc05f2709ffb1ae108e4b",
			"e2c59016f10ff08e4e4612835e3829caca0c23fe0812cb9d497f405e42e9c0fc"},
		{"minimal", "gloas", 64, "0x02", 32,
			"85f585018844ee9deca6efe9f620d8687a2d1cccb79b60014f36363223cbf98e",
			"a0b60306859571885fdc649f5572a5bc50df57ce2c1e10d299656c89bded9b17"},
		{"mainnet", "phase0", 64, "0x02", 32,
			"8a856afe6c220c3c98eade65b28de19349c633a941b3bd2a4cefe38b9cc57cb3",
			"a4e2c06361708d538ff2c876e3e92d92659b429f2bf377e206bc3b1244fc354b"},
		{"mainnet", "altair", 64, "0x02", 32,
			"02511029b8bc90bc6fbdfe95ca1b4c75e73a24d279003dae3ab3a9afeb9fe198",
			"768acdf0eb671162c0a050bf32270b939255767ce24e0df6bc4e8cb6cdfacaef"},
		{"mainnet", "bellatrix", 64, "0x02", 32,
			"b97093cd17d2afa3943b460fc80412a23a9f2815fcb184dbc66fb4300d764808",
			"75ece9f5ec17a142d725f50ba7d3f999dce86ca34cb8c11fc8f76936583bf0bf"},
		{"mainnet", "capella", 64, "0x02", 32,
			"39607fff3f91ed0883b133d8b41bc53699bdd328c36eca96500d49f0f7b3e27a",
			"c648ab6a05c80b644a685fab9931bd4a0c1b2f4b47cff1e8d604a64e1d874512"},
		{"mainnet", "deneb", 64, "0x02", 32,
			"b13648fb5a16c95b15dd8ae07395c02d6e8cb415ca841067540b2639ffe26927",
			"fc6ec7adeebe7cd6af2ea061336200269ec54106a4858d714a7da1afcb0a1e3f"},
		{"mainnet", "electra", 64, "0x02", 32,
			"666cdf4505751e6979f3841c14da1f3fb033ecfe310d237c68cc6adc0b7a5ff0",
			"db99b872a8a095fa6f3f5eaf38174a956df0627776c1213ec39359e4cfc9b655"},
		{"mainnet", "fulu", 64, "0x02", 32,
			"92e1214e986feb085a18a289bc9f2e1821f2d81cc2475c7179643daff52e198d",
			"2672d02db02d5346b9c05fd913cbcef88c2bc3438c200e5678b22cea83eaf632"},
		{"mainnet", "gloas", 64, "0x02", 32,
			"041f934040d3ac712e3193f7c2edf88b54e4f73f3518bca10659d8db823c691e",
			"d5b8f2f3bd4c79e29ea661d43687b9dd130d9b5fd7907158f08a233aa4625175"},
		{"minimal", "fulu", 7, "0x00", 32,
			"31e5be7f2fe3bd18c832b92d622008e26a4903bca0b3168eea519792234e418f",
			"692d0e38c2a220cd1b0d4043a5a0590495a0b688e61a5c3e5aab310db1e22208"},
		{"minimal", "fulu", 35, "0x01", 64,
			"a02b8ac08757f1e34ec0e271f614097548ff2da810c353c591c663ac0ce2fab2",
			"47855cbc13c2a2da6a93e96c792eaa773984dcb55b95c1363bf48641505e47f0"},
		{"minimal", "fulu", 33, "0x02", 2100,
			"7577df2467d0bf22c58f2e46d1b04f452f93795f68b52204eabefa2fc7c1c8de",
			"32303357a54b956d49761fa7d61d0c629d357c07a539504af5c6f041b3857e8d"},
		{"minimal", "gloas", 7, "0x00", 32,
			"3df7f03cb47d4969f65ea85155e3109f114cd1ff8964a9846fa54ea66eb18ba1",
			"0cc72864b2c2a6b35b4194662c49cda99025b5bbfe5fbe1dc0b186a2d330eb28"},
		{"minimal", "gloas", 35, "0x01", 64,
			"40d6f46a73078d417dc19c167aac3650de11a9b22dc9e72f536aa5f5c5e09e4f",
			"3d190e13d40facba43b94e7703391d5cb2d8f930a23499f4623d4f98cd57b64f"},
		{"minimal", "gloas", 33, "0x02", 2100,
			"16cc58ba06a54e61a0f1bbb89ce95e17e630bad92be0777f164655a8d3aa999f",
			"99cd9883fb1c5ea644e1c2c3a62c6a0f631b2a9091b8527c04ee058fc2ea63ea"},
		{"minimal", "phase0", 1, "0x02", 31,
			"a101cdcb5f8e9b299bdf96bb318ec23ca917b7b009be015953ad0205342acaa0",
			"489bafccdbbce0479ff39ae0bb3f7092f535cf51e50666eee74fadaba854fcf8"},
	} {
		t.Run(fmt.Sprintf("%s/%s/%d", tc.preset, tc.fork, tc.count), func(t *testing.T) {
			c := cfg
			c.Consensus.PresetBase = tc.preset
			c.Consensus.Fork = tc.fork
			c.Consensus.ValidatorCount = tc.count
			c.Consensus.WithdrawalPrefix = tc.prefix
			c.Consensus.ValidatorBalanceGwei = tc.eth * 1_000_000_000
			el, err := execution.BuildGenesis(&c)
			if err != nil {
				t.Fatal(err)
			}
			public := keys.PublicKeys[:tc.count]
			result, err := BuildGenesis(el, &c, public)
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(result.SSZ)); got != tc.ssz {
				t.Errorf("genesis.ssz SHA-256 = %s, want %s", got, tc.ssz)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(append(result.JSON, '\n'))); got != tc.json {
				t.Errorf("genesis.json SHA-256 = %s, want %s", got, tc.json)
			}
			checkGenesisSSZ(t, &c, el.ToBlock().Hash(), public, result)
		})
	}
}

func checkGenesisSSZ(t *testing.T, cfg *config.Config, hash common.Hash, keys []keystores.PublicKeys, result *GenesisResult) {
	t.Helper()
	values, err := presets.Load(cfg.Consensus.PresetBase)
	if err != nil {
		t.Fatal(err)
	}
	codec := values.Codec()
	version, err := spec.DataVersionFromString(cfg.Consensus.Fork)
	if err != nil {
		t.Fatal(err)
	}
	decoded := &all.BeaconState{Version: version}
	if err := decoded.UnmarshalSSZDyn(codec, result.SSZ); err != nil {
		t.Fatal(err)
	}
	if decoded.GenesisTime != cfg.Network.GenesisTime || common.BytesToHash(decoded.ETH1Data.BlockHash) != hash {
		t.Fatal("genesis time or execution block hash mismatch")
	}
	if len(decoded.Validators) != len(keys) || common.Hash(decoded.GenesisValidatorsRoot) != result.GenesisValidatorsRoot {
		t.Fatal("validator registry mismatch")
	}
	for i, v := range decoded.Validators {
		if v.PublicKey != keys[i].Signing {
			t.Fatalf("validator %d signing key differs from keystore", i)
		}
	}
	root := func(state *all.BeaconState) [32]byte {
		t.Helper()
		view, err := state.ToView()
		if err != nil {
			t.Fatal(err)
		}
		r, err := codec.HashTreeRoot(view)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if got, want := root(decoded), root(result.State); got != want {
		t.Fatalf("decoded root %x differs from generated root %x", got, want)
	}
}

func TestGenesisRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name, fork, prefix string
		balance, count     uint64
		want               string
	}{
		{"low balance", "fulu", "0x02", 31, 1, "no active validators"},
		{"builder only", "gloas", "0xb0", 32, 1, "no active validators"},
		{"missing withdrawal key", "gloas", "0x00", 32, 1, "missing withdrawal public key"},
		{"wrong number of keys", "gloas", "0x02", 32, 2, "1 public keys for 2 validators"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var c config.Config
			c.ApplyDefaults(time.Unix(1_700_000_000, 0))
			c.Consensus.PresetBase = "minimal"
			c.Consensus.Fork = tc.fork
			c.Consensus.ValidatorCount = tc.count
			c.Consensus.ValidatorBalanceGwei = tc.balance * 1_000_000_000
			c.Consensus.WithdrawalPrefix = tc.prefix
			el, err := execution.BuildGenesis(&c)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := BuildGenesis(el, &c, []keystores.PublicKeys{{}}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func checkGenesisAlias(t *testing.T, keys []keystores.PublicKeys) {
	t.Helper()
	var cfg config.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	cfg.Consensus.PresetBase = "minimal"
	cfg.Consensus.Fork = "genesis"
	cfg.Consensus.ForkVersions = map[string]string{"genesis": "0x00112233"}
	cfg.Consensus.ValidatorCount = 1
	cfg.Consensus.OutputJSON = new(false)
	el, err := execution.BuildGenesis(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := BuildGenesis(el, &cfg, keys)
	if err != nil {
		t.Fatal(err)
	}
	version := [4]byte{0, 0x11, 0x22, 0x33}
	if got.StateVersion != "phase0" || got.GenesisForkVersion != version ||
		got.State.Fork.CurrentVersion != version || got.State.Fork.PreviousVersion != version {
		t.Fatalf("unexpected genesis identity %s, %x, %v", got.StateVersion, got.GenesisForkVersion, got.State.Fork)
	}
	if got.JSON != nil {
		t.Fatal("unexpected JSON for SSZ-only generation")
	}
}

func TestGenesisRejectsTimeMismatch(t *testing.T) {
	var cfg config.Config
	cfg.ApplyDefaults(time.Unix(1_700_000_000, 0))
	el, err := execution.BuildGenesis(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	el.Timestamp++
	if _, err := BuildGenesis(el, &cfg, nil); err == nil || !strings.Contains(err.Error(), "genesis time") {
		t.Fatalf("expected a genesis time mismatch, got %v", err)
	}
}
