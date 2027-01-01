package consensus

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"github.com/ethpandaops/go-eth2-client/spec"
	"github.com/ethpandaops/go-eth2-client/spec/all"
	"github.com/ethpandaops/go-eth2-client/spec/altair"
	"github.com/ethpandaops/go-eth2-client/spec/phase0"
	blst "github.com/supranational/blst/bindings/go"

	"github.com/islishude/eth-genesis-generator/internal/consensus/presets"
)

// The remaining three bytes of each domain type are zero.
const (
	domainProposer      byte = 0x00
	domainAttester      byte = 0x01
	domainSyncCommittee byte = 0x07
	domainPTCAttester   byte = 0x0c
)

// At genesis every RANDAO mix is the EL genesis hash. All validators in
// ethgen's single group are active and have the same effective balance.
type genesisDuties struct {
	mix        phase0.Root
	count      uint64
	rounds     uint64
	slots      uint64
	lookahead  uint64
	balance    uint64
	maxBalance uint64
}

func initializeDuties(state *all.BeaconState, preset presets.Values) error {
	d := genesisDuties{
		mix:        state.RANDAOMixes[0],
		count:      uint64(len(state.Validators)),
		rounds:     preset["SHUFFLE_ROUND_COUNT"],
		slots:      preset["SLOTS_PER_EPOCH"],
		lookahead:  preset["MIN_SEED_LOOKAHEAD"] + 1,
		balance:    uint64(state.Validators[0].EffectiveBalance),
		maxBalance: preset["MAX_EFFECTIVE_BALANCE_ELECTRA"],
	}
	committee, err := d.syncCommittee(state.Validators, preset["SYNC_COMMITTEE_SIZE"])
	if err != nil {
		return err
	}
	state.CurrentSyncCommittee = committee
	state.NextSyncCommittee = committee
	if state.Version >= spec.DataVersionFulu {
		state.ProposerLookahead = d.proposers()
	}
	if state.Version == spec.DataVersionGloas {
		state.PTCWindow = d.ptcWindow(preset["PTC_SIZE"])
	}
	return nil
}

func (d genesisDuties) seed(domain byte, epoch uint64) [32]byte {
	var input [44]byte
	input[0] = domain
	binary.LittleEndian.PutUint64(input[4:12], epoch)
	copy(input[12:], d.mix[:])
	return sha256.Sum256(input[:])
}

func hashWithIndex(seed [32]byte, index uint64) [32]byte {
	return sha256.Sum256(binary.LittleEndian.AppendUint64(seed[:], index))
}

// shuffledIndex implements the Phase0 swap-or-not permutation. Only a
// single position is needed for each proposer, even on large devnets.
func (d genesisDuties) shuffledIndex(seed [32]byte, position uint64) phase0.ValidatorIndex {
	var input [37]byte
	copy(input[:], seed[:])
	for round := range d.rounds {
		input[32] = byte(round)
		digest := sha256.Sum256(input[:33])
		pivot := binary.LittleEndian.Uint64(digest[:8]) % d.count
		flip := (pivot + d.count - position) % d.count
		high := max(flip, position)
		binary.LittleEndian.PutUint32(input[33:], uint32(high/256))
		bits := sha256.Sum256(input[:])
		if bits[high%256/8]&(1<<(high%8)) != 0 {
			position = flip
		}
	}
	return phase0.ValidatorIndex(position)
}

func (d genesisDuties) syncCommittee(validators []*all.Validator, size uint64) (*altair.SyncCommittee, error) {
	// Direct genesis uses epoch zero and the original 32 ETH threshold,
	// including on Electra and later. Every active candidate passes it.
	seed := d.seed(domainSyncCommittee, 0)
	committee := &altair.SyncCommittee{Pubkeys: make([]phase0.BLSPubKey, size)}
	raw := make([][]byte, size)
	for i := range size {
		if i < d.count {
			index := d.shuffledIndex(seed, i)
			committee.Pubkeys[i] = phase0.BLSPubKey(validators[index].PublicKey)
		} else {
			committee.Pubkeys[i] = committee.Pubkeys[i%d.count]
		}
		// Duplicates count toward the aggregate on small networks.
		raw[i] = committee.Pubkeys[i][:]
	}
	var aggregate blst.P1Aggregate
	if !aggregate.AggregateCompressed(raw, true) {
		return nil, fmt.Errorf("aggregate sync committee public keys")
	}
	committee.AggregatePubkey = phase0.BLSPubKey(aggregate.ToAffine().Compress())
	return committee, nil
}

// sample returns accepted positions in the candidate sequence. The group
// has uniform weight, so the proposer permutation can be applied after
// sampling. PTC candidates are already in shuffled committee order.
func (d genesisDuties) sample(seed [32]byte, count uint64, out []phase0.ValidatorIndex) {
	for batch := uint64(0); len(out) > 0; batch++ {
		random := hashWithIndex(seed, batch)
		for i := range uint64(16) {
			draw := binary.LittleEndian.Uint16(random[2*i:])
			if d.balance*65535 >= d.maxBalance*uint64(draw) {
				out[0] = phase0.ValidatorIndex((16*batch + i) % count)
				out = out[1:]
				if len(out) == 0 {
					return
				}
			}
		}
	}
}

func (d genesisDuties) proposers() []phase0.ValidatorIndex {
	out := make([]phase0.ValidatorIndex, d.slots*d.lookahead)
	for slot := range d.slots * d.lookahead {
		seed := hashWithIndex(d.seed(domainProposer, slot/d.slots), slot)
		d.sample(seed, d.count, out[slot:slot+1])
		out[slot] = d.shuffledIndex(seed, uint64(out[slot]))
	}
	return out
}

func (d genesisDuties) ptcWindow(size uint64) [][]phase0.ValidatorIndex {
	// The first epoch is the empty previous-epoch placeholder.
	window := make([][]phase0.ValidatorIndex, d.slots*(1+d.lookahead))
	for i := range window {
		window[i] = make([]phase0.ValidatorIndex, size)
	}
	for epoch := range d.lookahead {
		attester := d.seed(domainAttester, epoch)
		ptc := d.seed(domainPTCAttester, epoch)
		for i := range d.slots {
			// Concatenating all committees for a slot gives a contiguous
			// slice of the epoch permutation, independent of committee count.
			start, end := d.count*i/d.slots, d.count*(i+1)/d.slots
			if start == end {
				continue // Preserve zero indices for slots with no candidates.
			}
			slot := epoch*d.slots + i
			members := window[d.slots+slot]
			d.sample(hashWithIndex(ptc, slot), end-start, members)
			candidates := make([]phase0.ValidatorIndex, end-start)
			for j := range end - start {
				candidates[j] = d.shuffledIndex(attester, start+j)
			}
			for j, position := range members {
				members[j] = candidates[position]
			}
		}
	}
	return window
}
