package consensus

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/all"
	"github.com/ethpandaops/go-eth2-client/spec/altair"
	"github.com/ethpandaops/go-eth2-client/spec/bellatrix"
	"github.com/ethpandaops/go-eth2-client/spec/capella"
	"github.com/ethpandaops/go-eth2-client/spec/gloas"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	"github.com/holiman/uint256"
	dynssz "github.com/pk910/dynamic-ssz"
	"github.com/pk910/dynamic-ssz/hasher"

	"github.com/islishude/eth-genesis-generator/internal/consensus/presets"
)

// The devnet pre-populates the registry without processing deposits. Its
// execution genesis has no transactions or withdrawals. These empty SSZ
// lists have different limits and are distinct from the execution trie roots.
func emptyListRoot(limit uint64) (phase0.Root, error) {
	h := hasher.NewHasher()
	h.MerkleizeWithMixin(0, 0, limit)
	return h.HashRoot()
}

func initializeExecution(state *all.BeaconState, block *types.Block, preset presets.Values, codec *dynssz.DynSsz) error {
	const depositContractTreeDepth = 32
	deposits, err := emptyListRoot(1 << depositContractTreeDepth)
	if err != nil {
		return err
	}
	state.ETH1Data.DepositRoot = deposits

	// The empty beacon body has its own zero ETH1Data. Only its root is
	// stored in the genesis header. The state carries the actual EL hash.
	body := &all.BeaconBlockBody{
		Version:  state.Version,
		ETH1Data: &phase0.ETH1Data{BlockHash: make([]byte, 32)},
	}
	if state.Version >= spec.DataVersionAltair {
		body.SyncAggregate = &altair.SyncAggregate{SyncCommitteeBits: make([]byte, preset["SYNC_COMMITTEE_SIZE"]/8)}
	}
	switch {
	case state.Version == spec.DataVersionGloas:
		if err := initializeBid(state, body, block, preset, codec); err != nil {
			return err
		}
	case state.Version >= spec.DataVersionBellatrix:
		body.ExecutionPayload = &all.ExecutionPayload{Version: state.Version, BaseFeePerGas: new(uint256.Int)}
		if state.Version >= spec.DataVersionElectra {
			body.ExecutionRequests = &all.ExecutionRequests{Version: state.Version}
		}
		state.LatestExecutionPayloadHeader, err = executionHeader(state.Version, block, preset)
		if err != nil {
			return err
		}
	}
	view, err := body.ToView()
	if err != nil {
		return err
	}
	root, err := codec.HashTreeRoot(view)
	if err != nil {
		return fmt.Errorf("hash %s genesis block body: %w", state.Version, err)
	}
	state.LatestBlockHeader = &phase0.BeaconBlockHeader{BodyRoot: root}
	return nil
}

func executionHeader(version spec.DataVersion, block *types.Block, preset presets.Values) (*all.ExecutionPayloadHeader, error) {
	txRoot, err := emptyListRoot(preset["MAX_TRANSACTIONS_PER_PAYLOAD"])
	if err != nil {
		return nil, err
	}
	fee, overflow := uint256.FromBig(block.BaseFee())
	if fee == nil || overflow {
		return nil, fmt.Errorf("invalid execution genesis base fee")
	}
	header := &all.ExecutionPayloadHeader{
		Version:          version,
		ParentHash:       phase0.Hash32(block.ParentHash()),
		FeeRecipient:     bellatrix.ExecutionAddress(block.Coinbase()),
		StateRoot:        phase0.Root(block.Root()),
		ReceiptsRoot:     phase0.Root(block.ReceiptHash()),
		LogsBloom:        block.Bloom(),
		BlockNumber:      block.NumberU64(),
		GasLimit:         block.GasLimit(),
		GasUsed:          block.GasUsed(),
		Timestamp:        block.Time(),
		ExtraData:        block.Extra(),
		BlockHash:        phase0.Hash32(block.Hash()),
		TransactionsRoot: txRoot,
	}
	if block.Withdrawals() != nil {
		header.WithdrawalsRoot, err = emptyListRoot(preset["MAX_WITHDRAWALS_PER_PAYLOAD"])
		if err != nil {
			return nil, err
		}
	}
	if version < spec.DataVersionDeneb {
		header.BaseFeePerGasLE = fee.Bytes32()
		slices.Reverse(header.BaseFeePerGasLE[:])
	} else {
		if block.BlobGasUsed() == nil || block.ExcessBlobGas() == nil {
			return nil, fmt.Errorf("%s requires blob gas fields in the execution genesis", version)
		}
		header.BaseFeePerGas = fee
		header.BlobGasUsed = *block.BlobGasUsed()
		header.ExcessBlobGas = *block.ExcessBlobGas()
	}
	return header, nil
}

func initializeBid(state *all.BeaconState, body *all.BeaconBlockBody, block *types.Block, preset presets.Values, codec *dynssz.DynSsz) error {
	requestsRoot, err := codec.HashTreeRoot(new(gloas.ExecutionRequests))
	if err != nil {
		return fmt.Errorf("hash empty execution requests: %w", err)
	}
	// The first bid builds on the execution genesis, with no new payload.
	state.LatestBlockHash = phase0.Hash32(block.Hash())
	state.LatestExecutionPayloadBid = &all.ExecutionPayloadBid{
		Version:               state.Version,
		ParentBlockHash:       state.LatestBlockHash,
		GasLimit:              block.GasLimit(),
		ExecutionRequestsRoot: requestsRoot,
	}
	body.SignedExecutionPayloadBid = &all.SignedExecutionPayloadBid{
		Version: state.Version, Message: state.LatestExecutionPayloadBid,
	}
	body.ParentExecutionRequests = &all.ExecutionRequests{Version: state.Version}
	state.ExecutionPayloadAvailability = bytes.Repeat([]byte{0xff}, len(state.BlockRoots)/8)
	state.BuilderPendingPayments = make([]*gloas.BuilderPendingPayment, 2*preset["SLOTS_PER_EPOCH"])
	for i := range state.BuilderPendingPayments {
		state.BuilderPendingPayments[i] = &gloas.BuilderPendingPayment{Withdrawal: new(gloas.BuilderPendingWithdrawal)}
	}
	// Preserve empty arrays in the genesis JSON.
	state.Builders = []*all.Builder{}
	state.PayloadExpectedWithdrawals = []*capella.Withdrawal{}
	return nil
}

// Verify all references to the EL genesis before serializing either artifact.
func checkExecutionHash(state *all.BeaconState, hash common.Hash) error {
	if !bytes.Equal(state.ETH1Data.BlockHash, hash[:]) {
		return fmt.Errorf("eth1_data.block_hash differs from execution genesis hash %s", hash)
	}
	switch {
	case state.Version == spec.DataVersionGloas:
		if common.Hash(state.LatestBlockHash) != hash {
			return fmt.Errorf("latest_block_hash differs from execution genesis hash %s", hash)
		}
		bid := state.LatestExecutionPayloadBid
		if bid == nil || common.Hash(bid.ParentBlockHash) != hash {
			return fmt.Errorf("bid parent_block_hash differs from execution genesis hash %s", hash)
		}
	case state.Version >= spec.DataVersionBellatrix:
		header := state.LatestExecutionPayloadHeader
		if header == nil || common.Hash(header.BlockHash) != hash {
			return fmt.Errorf("payload header block_hash differs from execution genesis hash %s", hash)
		}
	}
	return nil
}
