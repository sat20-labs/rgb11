package consignment

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sat20-labs/rgb11/seals"
	"github.com/sat20-labs/rgb11/strict_types"
)

func TestRC2BeneficiaryMatching(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		name := "revealed"
		if hidden {
			name = "concealed"
		}
		t.Run(name, func(t *testing.T) {
			c, resolver := loadBfaOracle(t, "bfa-history")
			graph := seals.NewWitnessBlindSeal(1, 102)
			secret, err := graph.Conceal()
			if err != nil {
				t.Fatal(err)
			}
			witnesses := unwrapPointer(fieldPointer(&c.Value, "bundles"))
			witness := witnesses.Items[1].Clone()
			if hidden {
				bundle := fieldPointer(&witness, "bundle")
				known := unwrapPointer(fieldPointer(bundle, "knownTransitions"))
				transition := fieldPointer(&known.Items[0], "transition")
				assignments := unwrapPointer(fieldPointer(transition, "assignments"))
				typed := assignments.Entries[0].Value.Unwrap()
				item := &unwrapPointer(typed.Inner).Items[0]
				*fieldPointer(item, "seal") = strict_types.Value{
					Kind: strict_types.ValueUnion, Name: "concealed", Tag: 1,
					Inner: &strict_types.Value{Kind: strict_types.ValueBytes, Raw: secret[:]},
				}
			}
			witnesses.Items = witnesses.Items[:1]
			key := [32]byte(secret)
			built, err := BuildTransfer(c, witness, [][32]byte{key})
			if err != nil {
				t.Fatal(err)
			}
			unselected, err := BuildTransfer(c, witness, nil)
			if err != nil || !bytes.Equal(unselected.Value.Encoded, built.Value.Encoded) {
				t.Fatalf("beneficiary selection changed the strict consignment: %v", err)
			}
			if err := built.ValidateHistory(resolver); err != nil {
				t.Fatal(err)
			}
			outpoint := Outpoint{TxID: resolver.transfer, Vout: 1}
			match, err := built.AssignmentsTo([][32]byte{key}, []Outpoint{outpoint})
			if err != nil || len(match) != 1 || match[0].Revealed == hidden ||
				match[0].WitnessTxID != resolver.transfer {
				t.Fatalf("beneficiary match: %+v, %v", match, err)
			}
			byPoint, err := built.AssignmentsTo(nil, []Outpoint{outpoint})
			if err != nil || (len(byPoint) == 1) == hidden {
				t.Fatalf("outpoint match: %+v, %v", byPoint, err)
			}
			spent, err := built.SpentOpouts()
			if err != nil || len(spent) != 2 {
				t.Fatalf("spent opouts: %+v, %v", spent, err)
			}
			if _, consumed := spent[match[0].Reference]; consumed {
				t.Fatal("receiving allocation is marked spent by its own bundle")
			}
			key[0] ^= 1
			if _, err := BuildTransfer(c, witness, [][32]byte{key}); !errors.Is(err, ErrBuildConsignment) {
				t.Fatalf("unmatched beneficiary accepted: %v", err)
			}
		})
	}
}

func TestRC2GenesisAssignment(t *testing.T) {
	c, resolver := loadValidationVector(t)
	matches, err := c.AssignmentsTo(nil, []Outpoint{resolver.prev})
	if err != nil || len(matches) != 1 || !matches[0].Revealed || matches[0].WitnessTxID != ([32]byte{}) {
		t.Fatalf("genesis assignment: %+v %v", matches, err)
	}
	outpoint, _, relative, err := assignmentOutpoint(matches[0].Seal, [32]byte{})
	if err != nil || relative || outpoint != resolver.prev {
		t.Fatalf("genesis seal: %+v %v", outpoint, err)
	}
}
