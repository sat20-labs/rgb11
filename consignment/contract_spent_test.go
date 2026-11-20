package consignment

import (
	"errors"
	"os"
	"testing"
)

func TestContractSpentGenesis(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc11/nia-example.rgba")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		evidence    OutpointEvidence
		resolverErr error
		transfer    bool
		want        error
		states      int
	}{
		{name: "unspent", evidence: OutpointEvidence{Known: true, Exists: true}, states: 1},
		{name: "spent", evidence: OutpointEvidence{Known: true, Exists: true, Spent: true}},
		{name: "unknown", evidence: OutpointEvidence{Exists: true, Spent: true}, want: ErrOutpointUnknown},
		{name: "missing", evidence: OutpointEvidence{Known: true, Spent: true}, want: ErrOutpointUnknown},
		{name: "resolver_error", evidence: OutpointEvidence{Known: true, Exists: true, Spent: true}, resolverErr: errors.New("offline"), want: ErrOutpointUnknown},
		{name: "transfer", transfer: true, evidence: OutpointEvidence{Known: true, Exists: true, Spent: true}, want: ErrOutpointSpend},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, e := DecodeArmor(string(raw))
			if e != nil {
				t.Fatal(e)
			}
			if tc.transfer {
				unwrapPointer(fieldPointer(&c.Value, "transfer")).Name = "true"
				unwrapPointer(fieldPointer(&c.Value, "transfer")).Tag = 1
			}
			v, e := c.Validate(sideResolver{vectorResolver: vectorResolver{chainNet: fixtureChainNet(t, c)}, evidence: tc.evidence, err: tc.resolverErr})
			if !errors.Is(e, tc.want) {
				t.Fatalf("error=%v, want=%v", e, tc.want)
			}
			if e == nil && (!v.ConsensusValid || len(v.CurrentStates) != tc.states) {
				t.Fatalf("valid=%v states=%d, want %d", v.ConsensusValid, len(v.CurrentStates), tc.states)
			}
		})
	}
}

func TestContractWithBundleHistory(t *testing.T) {
	c, resolver := loadValidationVector(t)
	unwrapPointer(fieldPointer(&c.Value, "transfer")).Name = "false"
	unwrapPointer(fieldPointer(&c.Value, "transfer")).Tag = 0
	resolver.currentSpent = true
	if err := c.ValidateHistory(resolver); err != nil {
		t.Fatalf("contract history: %v", err)
	}
	if _, err := c.Validate(resolver); !errors.Is(err, ErrOutpointSpend) {
		t.Fatalf("spent contract history accepted for projection: %v", err)
	}
}
