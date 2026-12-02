package config

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"go.yaml.in/yaml/v4"
)

func TestAccountAllocYAML(t *testing.T) {
	const address = "00000000219ab540356cbb839cbe05303d7705fa"
	var cfg Config
	input := `execution:
  alloc:
    "00000000219ab540356cbb839cbe05303d7705fa":
      balance: "0x0"
      nonce: "0x1"
      code: ""
    "0x1000000000000000000000000000000000000002":
      balance: 18446744073709551617000000000000000001
      nonce: 18446744073709551615
      code: 0x6000
      storage:
        0x01: 0x002a
`
	if err := yaml.Unmarshal([]byte(input), &cfg); err != nil {
		t.Fatal(err)
	}
	check := func(alloc AccountAlloc) {
		t.Helper()
		empty := alloc[common.HexToAddress(address)]
		if empty.Balance == nil || empty.Balance.Sign() != 0 || empty.Nonce != 1 || len(empty.Code) != 0 {
			t.Fatalf("unexpected empty-code account: %+v", empty)
		}
		account := alloc[common.HexToAddress("0x1000000000000000000000000000000000000002")]
		if account.Balance == nil || account.Balance.String() != "18446744073709551617000000000000000001" ||
			account.Nonce != math.MaxUint64 || !bytes.Equal(account.Code, []byte{0x60, 0}) ||
			account.Storage[common.Hash{31: 1}] != (common.Hash{31: 42}) {
			t.Fatalf("unexpected contract: %+v", account)
		}
	}
	check(cfg.Execution.Alloc)
	rendered, err := RenderInitYAML(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip Config
	if err := yaml.Unmarshal([]byte(rendered), &roundTrip); err != nil {
		t.Fatal(err)
	}
	check(roundTrip.Execution.Alloc)
}

func TestAccountAllocRejectsInvalidState(t *testing.T) {
	const addr = "00000000219ab540356cbb839cbe05303d7705fa"
	for _, tc := range []struct{ name, input, want string }{
		{"short address", "abcd: {balance: 1}", "20-byte"},
		{"missing balance", addr + ": {code: '0x'}", "balance"},
		{"signed hex balance", addr + ": {balance: 0x+1}", "balance"},
		{"signed zero balance", addr + ": {balance: '-0'}", "balance"},
		{"unknown account field", addr + ": {balance: 1, storge: {0x01: 0x02}}", "storge"},
		{"null storage key", addr + ": {balance: 1, storage: {null: 0x01}}", "storage key"},
		{"aliased duplicate slot", addr + ": {balance: 1, storage: {&slot '0x01': 0x01, *slot: 0x02}}", "duplicate storage slot"},
		{"negative balance", addr + ": {balance: -1}", "balance"},
		{"overflow balance", addr + ": {balance: 0x1" + strings.Repeat("0", 64) + "}", "balance"},
		{"invalid balance", addr + ": {balance: 2e6}", "balance"},
		{"negative nonce", addr + ": {balance: 0, nonce: -1}", "nonce"},
		{"overflow nonce", addr + ": {balance: 0, nonce: 18446744073709551616}", "nonce"},
		{"odd code", addr + ": {balance: 0, code: 0x1}", "code"},
		{"unprefixed code", addr + ": {balance: 0, code: '6000'}", "code"},
		{"storage key", addr + ": {balance: 0, storage: {0x0: 0x00}}", "storage key"},
		{"storage value", addr + ": {balance: 0, storage: {0x00: 0xzz}}", "storage["},
		{"large slot", addr + ": {balance: 0, storage: {0x" + strings.Repeat("00", 33) + ": 0x01}}", "32 bytes"},
		{"duplicate slot", addr + ": {balance: 0, storage: {0x00: 0x01, 0000: 0x02}}", "duplicate storage slot"},
		{"repeated address", fmt.Sprintf("%s: {balance: 0}\n%s: {balance: 1}", addr, addr), "duplicate address"},
		{"aliased address", fmt.Sprintf("&addr %s: {balance: 0}\n*addr: {balance: 1}", addr), "duplicate address"},
		{"equivalent addresses", fmt.Sprintf("%s: {balance: 0}\n0x%s: {balance: 1}", addr, strings.ToUpper(addr)), "duplicate address"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var alloc AccountAlloc
			err := yaml.Unmarshal([]byte(tc.input), &alloc)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
