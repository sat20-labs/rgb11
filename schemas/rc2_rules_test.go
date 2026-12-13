package schemas

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestOfficialBFABurnRules(t *testing.T) {
	script, err := scriptForBFA()
	if err != nil {
		t.Fatal(err)
	}
	if script.genesis.present || len(script.libs) != 3 || len(script.transitions) != 6 {
		t.Fatal("unexpected BFA canonical script plan")
	}
	for _, id := range []uint64{8012, 8014, 8016} {
		if site, ok := script.transitions[id]; !ok || site.present {
			t.Fatalf("expected explicit canonical BFA validator None for %d", id)
		}
	}
	amount := func(n uint64) []decodedGlobal {
		return []decodedGlobal{{raw: binary.LittleEndian.AppendUint64(nil, n)}}
	}
	burn := uint64(8010)
	for _, tc := range []struct {
		name    string
		globals map[uint64][]decodedGlobal
		input   []uint64
		valid   bool
	}{
		{"whole allocation", map[uint64][]decodedGlobal{2015: amount(100)}, []uint64{100}, true},
		{"absent zero state", nil, nil, true},
		{"explicit zero", map[uint64][]decodedGlobal{2015: amount(0)}, nil, false},
		{"absent nonzero state", nil, []uint64{100}, false},
		{"partial burn", map[uint64][]decodedGlobal{2015: amount(10)}, []uint64{100}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims, err := validateOfficialScript(scriptForBFA, script.schemaID, &burn, operationScriptState{
				globals: tc.globals, inputAmounts: map[uint64][]uint64{ownedAsset: tc.input},
			})
			if len(claims) != 0 || (tc.valid && err != nil) || (!tc.valid && !errors.Is(err, ErrSchemaScript)) {
				t.Fatalf("expected valid=%v and no claims, got %v, claims=%v", tc.valid, err, claims)
			}
		})
	}
}

func TestOfficialBFAMintClaims(t *testing.T) {
	script, err := scriptForBFA()
	if err != nil {
		t.Fatal(err)
	}
	mint := uint64(8013)
	op, witness := [32]byte{1, 2}, [32]byte{3, 4}
	metadata := map[uint64][]byte{1003: binary.LittleEndian.AppendUint64(nil, 20)}
	for _, tc := range []struct {
		name     string
		amounts  []uint64
		metadata map[uint64][]byte
		witness  [32]byte
		before   uint64
		valid    bool
	}{
		{"matched", []uint64{50}, metadata, witness, 20, true},
		{"zero beforeBlock is still a present bound", []uint64{50}, map[uint64][]byte{1003: make([]byte, 8)}, witness, 0, true},
		{"wrong amount", []uint64{51}, metadata, witness, 0, false},
		{"explicit zero output", []uint64{50, 0}, metadata, witness, 0, false},
		{"missing beforeBlock", []uint64{50}, nil, witness, 0, false},
		{"missing witness", []uint64{50}, metadata, [32]byte{}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims, err := validateOfficialScript(scriptForBFA, script.schemaID, &mint, operationScriptState{
				globals: map[uint64][]decodedGlobal{2010: {{raw: binary.LittleEndian.AppendUint64(nil, 50)}}},
				outputs: map[uint64]decodedOwned{ownedAsset: {amounts: tc.amounts}}, metadata: tc.metadata,
				opID: op, witnessTxID: tc.witness,
			})
			if tc.valid {
				want := LockClaim{OperationID: op, WitnessTxID: witness, Amount: 50, BeforeBlock: tc.before}
				if err != nil || len(claims) != 1 || claims[0] != want {
					t.Fatalf("expected once, exact and still pending %+v, got %v (%v)", want, claims, err)
				}
			} else if !errors.Is(err, ErrSchemaScript) || len(claims) != 0 {
				t.Fatalf("expected script failure without claims, got %v (%v)", claims, err)
			}
		})
	}
}
