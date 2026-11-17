package consignment

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sat20-labs/rgb11/seals"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Change only disclosure form in the pinned official BFA history. Operation,
// bundle and Bitcoin commitments stay fixed; armor is canonically re-encoded.
func rc1TerminalPair(t *testing.T, assignmentHidden, terminalHidden bool) (*Container, *bfaOracleResolver, [32]byte) {
	t.Helper()
	c, resolver := loadBfaOracle(t, "bfa-history")
	terminals := unwrapPointer(fieldPointer(&c.Value, "terminals"))
	terminal := &unwrapPointer(&terminals.Entries[0].Value).Items[0]
	if terminal.Name != "revealed" || terminal.Inner == nil {
		t.Fatal("official fixture must provide a revealed terminal")
	}
	graph, err := seals.DecodeGraphBlindSeal(terminal.Inner.Encoded)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := graph.Conceal()
	if err != nil {
		t.Fatal(err)
	}
	secretValue := strict_types.Value{Kind: strict_types.ValueBytes, Raw: secret[:]}
	concealed := strict_types.Value{Kind: strict_types.ValueUnion, Name: "concealed", Tag: 1, Inner: &secretValue}
	if terminalHidden {
		*terminal = concealed.Clone()
	}
	if assignmentHidden {
		bundles := unwrapPointer(fieldPointer(&c.Value, "bundles"))
		bundle := fieldPointer(&bundles.Items[len(bundles.Items)-1], "bundle")
		known := unwrapPointer(fieldPointer(bundle, "knownTransitions"))
		transition := fieldPointer(&known.Items[0], "transition")
		assignments := unwrapPointer(fieldPointer(transition, "assignments"))
		typed := assignments.Entries[0].Value.Unwrap()
		items := unwrapPointer(typed.Inner)
		*fieldPointer(&items.Items[0], "seal") = concealed.Clone()
	}
	armor, err := EncodeArmor(c.Value)
	if err != nil {
		t.Fatal(err)
	}
	c, err = DecodeArmor(armor)
	if err != nil {
		t.Fatal(err)
	}
	return c, resolver, [32]byte(secret)
}

func TestRC1TerminalForms(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		assignmentHidden, terminalHidden bool
	}{
		{name: "revealed"},
		{name: "concealed", assignmentHidden: true, terminalHidden: true},
		{name: "concealed_terminal_only", terminalHidden: true},
		{name: "revealed_terminal_only", assignmentHidden: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, resolver, _ := rc1TerminalPair(t, tc.assignmentHidden, tc.terminalHidden)
			_, deterministicErr := c.ValidateDeterministic()
			historyErr := c.ValidateHistory(resolver)
			if tc.assignmentHidden != tc.terminalHidden {
				if !errors.Is(deterministicErr, ErrTerminalMismatch) || !errors.Is(historyErr, ErrTerminalMismatch) {
					t.Fatalf("cross-form terminal accepted: deterministic=%v history=%v", deterministicErr, historyErr)
				}
			} else if deterministicErr != nil || historyErr != nil {
				t.Fatalf("matching terminal rejected: deterministic=%v history=%v", deterministicErr, historyErr)
			}
		})
	}
}

func TestRC1BuildTerminals(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		name := "revealed"
		if hidden {
			name = "concealed"
		}
		t.Run(name, func(t *testing.T) {
			c, resolver, secret := rc1TerminalPair(t, hidden, hidden)
			want := append([]byte(nil), c.Armor.Data...)
			bundles := unwrapPointer(fieldPointer(&c.Value, "bundles"))
			witness := bundles.Items[len(bundles.Items)-1].Clone()
			bundles.Items = bundles.Items[:len(bundles.Items)-1]
			built, err := BuildTransfer(c, witness, [][32]byte{secret})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(built.Value.Encoded, want) {
				t.Fatal("builder changed the actual terminal form or unrelated history")
			}
			if err := built.ValidateHistory(resolver); err != nil {
				t.Fatal(err)
			}
			secret[0] ^= 1
			if _, err := BuildTransfer(c, witness, [][32]byte{secret}); !errors.Is(err, ErrBuildConsignment) {
				t.Fatalf("unmatched terminal selector accepted: %v", err)
			}
			unselected, err := BuildTransfer(c, witness, nil)
			if err != nil {
				t.Fatal(err)
			}
			terminals, _ := unselected.Value.Field("terminals")
			if len(terminals.Unwrap().Entries) != 0 {
				t.Fatal("builder selected unrequested outputs")
			}
		})
	}
}
