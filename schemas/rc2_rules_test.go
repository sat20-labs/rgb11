package schemas

import (
	"testing"

	"github.com/sat20-labs/rgb11/strict_types"
)

// These tests cover the Go translation of the frozen rc2 VM rules. They do
// not replace the official schema/consignment differential gate.
func TestRC2BurnRules(t *testing.T) {
	amount := func(n uint64) []decodedGlobal {
		return []decodedGlobal{{decoded: strict_types.Value{Kind: strict_types.ValueNumber, Unsigned: &n}}}
	}
	for _, tc := range []struct {
		name    string
		globals map[uint64][]decodedGlobal
		input   uint64
		valid   bool
	}{
		{"whole allocation", map[uint64][]decodedGlobal{2015: amount(100)}, 100, true},
		{"absent zero state", nil, 0, true},
		{"explicit zero", map[uint64][]decodedGlobal{2015: amount(0)}, 0, false},
		{"absent nonzero state", nil, 100, false},
		{"partial burn", map[uint64][]decodedGlobal{2015: amount(10)}, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateBurn(tc.globals, 2015, tc.input); (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestRC2BFAMintRules(t *testing.T) {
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
		{"missing beforeBlock", 50, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTransitionScript(BFA, 8013, strict_types.Value{}, [32]byte{}, TransitionContext{}, tc.metadata, globals, nil, nil, map[uint64]decodedOwned{4000: {sum: tc.amount}})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}
