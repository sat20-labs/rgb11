package schemas

import (
	"math"
	"testing"

	"github.com/sat20-labs/rgb11/strict_types"
)

// These tests cover the Go translation of the frozen rc1 VM rules. They do
// not replace the official schema/consignment differential gate.
func TestRC1BurnRules(t *testing.T) {
	amount := func(n uint64) []decodedGlobal {
		return []decodedGlobal{{decoded: strict_types.Value{Kind: strict_types.ValueNumber, Unsigned: &n}}}
	}
	for _, tc := range []struct {
		name          string
		globals       map[uint64][]decodedGlobal
		input, output uint64
		valid         bool
	}{
		{"burn", map[uint64][]decodedGlobal{2015: amount(10)}, 100, 90, true},
		{"absent zero state", nil, 0, 0, true},
		{"explicit zero", map[uint64][]decodedGlobal{2015: amount(0)}, 0, 0, false},
		{"pure transfer", nil, 100, 100, false},
		{"overflow", map[uint64][]decodedGlobal{2015: amount(1)}, 0, math.MaxUint64, false},
		{"wrong amount", map[uint64][]decodedGlobal{2015: amount(11)}, 100, 90, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateBurn(tc.globals, 2015, tc.input, tc.output); (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestRC1BFATransferRights(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		mintIn, mintOut, linkIn, linkOut uint64
		valid                            bool
	}{
		{"normal holder", 0, 0, 0, 0, true},
		{"split mint rights", 1, 2, 0, 0, true},
		{"create mint right", 0, 1, 0, 0, false},
		{"lose mint right", 2, 1, 0, 0, false},
		{"preserve link", 0, 0, 1, 1, true},
		{"create link", 0, 0, 0, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outputs := map[uint64]decodedOwned{4000: {sum: 100}, 4013: {count: tc.mintOut}, 4012: {count: tc.linkOut}}
			err := validateTransitionScript(BFA, 10000, strict_types.Value{}, [32]byte{}, TransitionContext{}, nil, nil, map[uint64]uint64{4013: tc.mintIn, 4012: tc.linkIn}, map[uint64]uint64{4000: 100}, nil, outputs)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestRC1BFAMintRules(t *testing.T) {
	issued := uint64(50)
	globals := map[uint64][]decodedGlobal{2010: {{decoded: strict_types.Value{Kind: strict_types.ValueNumber, Unsigned: &issued}}}}
	for _, tc := range []struct {
		name     string
		amount   uint64
		metadata map[uint64]uint64
		valid    bool
	}{
		{"matched", 50, map[uint64]uint64{1003: 20}, true},
		{"wrong amount", 51, map[uint64]uint64{1003: 20}, false},
		{"missing afterBlock", 50, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTransitionScript(BFA, 8013, strict_types.Value{}, [32]byte{}, TransitionContext{}, tc.metadata, globals, nil, nil, nil, map[uint64]decodedOwned{4000: {sum: tc.amount}})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}
