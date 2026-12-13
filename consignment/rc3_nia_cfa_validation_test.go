package consignment

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// These tests exercise the public consignment validation entrypoints with
// byte-pinned rc.3 NIA/CFA consignments. The resolver is deliberately a local
// test double: it verifies call ordering only, and makes no live-chain claim.
// The independent direct VM/oracle checks remain in rc3_nia_vm_test.go.
func TestRC3OfficialNIAValidationEntrypoints(t *testing.T) {
	c := rc3LoadNIAValidationFixture(t)
	resolver := rc3NewNIAValidationResolver(t, c, false)

	pending, err := c.ValidateDeterministic()
	if err != nil || pending == nil || len(pending.Witnesses()) != len(resolver.witnessOrder) || c.ConsensusValid {
		t.Fatalf("deterministic NIA validation: pending=%v err=%v", pending != nil, err)
	}
	if len(resolver.events) != 0 {
		t.Fatalf("deterministic validation unexpectedly used the network resolver: %v", resolver.events)
	}

	report, err := c.Validate(resolver)
	if err != nil {
		t.Fatalf("normal NIA validation: %v", err)
	}
	if !report.ConsensusValid || report.Transitions != 3 {
		t.Fatalf("unexpected NIA validation result: valid=%t transitions=%d", report.ConsensusValid, report.Transitions)
	}
	rc3AssertNIAResolverOrder(t, resolver, len(report.CurrentStates))
}

func TestRC3OfficialCFAValidationEntrypoints(t *testing.T) {
	c := rc3LoadCFAValidationFixture(t, "rc3/cfa_transfer.rgb",
		"046ff9161dc1b6fd9b239d0c9bd9d3d3984594ccc105d5b22e7e97fedbf12b02")

	t.Run("deterministic", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, false)
		pending, err := c.ValidateDeterministic()
		if err != nil || pending == nil || len(pending.Witnesses()) != 1 || c.ConsensusValid {
			t.Fatalf("deterministic CFA validation: pending=%v err=%v", pending != nil, err)
		}
		if len(resolver.events) != 0 {
			t.Fatalf("deterministic validation unexpectedly used the network resolver: %v", resolver.events)
		}
	})

	t.Run("normal", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, false)
		report, err := c.Validate(resolver)
		if err != nil {
			t.Fatalf("normal CFA validation: %v", err)
		}
		if !report.ConsensusValid || report.Transitions != 1 || len(report.CurrentStates) != 1 ||
			report.CurrentStates[0].State.Amount != 40_000 {
			t.Fatalf("unexpected CFA projection: valid=%t transitions=%d states=%+v",
				report.ConsensusValid, report.Transitions, report.CurrentStates)
		}
		rc3AssertNIAResolverOrder(t, resolver, 1)
	})

	t.Run("history", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, false)
		if err := c.ValidateHistory(resolver); err != nil {
			t.Fatalf("CFA history validation: %v", err)
		}
		rc3AssertNIAResolverOrder(t, resolver, 0)
	})

	t.Run("history_report", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, false)
		report, err := c.ValidateHistoryReport(resolver)
		if err != nil {
			t.Fatalf("CFA history report: %v", err)
		}
		if len(report.CurrentStates) != 0 {
			t.Fatalf("history report exposed current spendable states: %+v", report.CurrentStates)
		}
		rc3AssertNIAResolverOrder(t, resolver, 0)
	})

	t.Run("prepared", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, true)
		report, err := c.ValidatePrepared(resolver)
		if err != nil {
			t.Fatalf("prepared CFA validation: %v", err)
		}
		if !report.PreparedValid || report.ConsensusValid || report.PreparedWitnesses != 1 ||
			len(report.CurrentStates) != 1 || report.CurrentStates[0].State.Amount != 40_000 {
			t.Fatalf("unexpected prepared CFA result: %+v", report)
		}
		rc3AssertNIAResolverOrder(t, resolver, 1)
	})

	t.Run("prepared_history_report", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, true)
		report, err := c.ValidatePreparedHistoryReport(resolver)
		if err != nil {
			t.Fatalf("prepared CFA history report: %v", err)
		}
		if len(report.CurrentStates) != 0 || len(report.PreparedStates) != 1 {
			t.Fatalf("unexpected prepared history projection: current=%d prepared=%d",
				len(report.CurrentStates), len(report.PreparedStates))
		}
		rc3AssertNIAResolverOrder(t, resolver, 0)
	})
}

func TestRC3OfficialCFAZeroAllocationRejectedByAllValidationEntrypoints(t *testing.T) {
	c := rc3LoadCFAValidationFixture(t, "rc3/cfa_zero.rgb",
		"dcc8e17676b47193b788aa7bf919d83ca1b392e2dc8cad7f9c0f6fc970009abe")

	t.Run("deterministic", func(t *testing.T) {
		if pending, err := c.ValidateDeterministic(); !errors.Is(err, schemas.ErrSchemaScript) || pending != nil {
			t.Fatalf("expected official CFA script rejection, pending=%v err=%v", pending != nil, err)
		}
	})

	t.Run("normal", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, false)
		if _, err := c.Validate(resolver); !errors.Is(err, schemas.ErrSchemaScript) {
			t.Fatalf("expected official CFA script rejection, got %v", err)
		}
		if len(resolver.events) != 0 {
			t.Fatalf("deterministic V1 validation consulted the resolver: %v", resolver.events)
		}
	})

	t.Run("history", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, false)
		if err := c.ValidateHistory(resolver); !errors.Is(err, schemas.ErrSchemaScript) {
			t.Fatalf("expected official CFA script rejection, got %v", err)
		}
		rc3AssertNIAResolverOrder(t, resolver, 0)
	})

	t.Run("history_report", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, false)
		if report, err := c.ValidateHistoryReport(resolver); !errors.Is(err, schemas.ErrSchemaScript) ||
			len(report.HistoricalStates) != 0 || len(report.CurrentStates) != 0 {
			t.Fatalf("expected empty report and official CFA script rejection, report=%+v err=%v", report, err)
		}
		rc3AssertNIAResolverOrder(t, resolver, 0)
	})

	t.Run("prepared", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, true)
		if _, err := c.ValidatePrepared(resolver); !errors.Is(err, schemas.ErrSchemaScript) {
			t.Fatalf("expected official CFA script rejection, got %v", err)
		}
		// Prepared input existence is checked before the script, preserving the
		// pre-existing validation order. Failed script execution must not project
		// outputs or query any additional output outpoints.
		rc3AssertNIAResolverOrder(t, resolver, 1)
	})

	t.Run("prepared_history_report", func(t *testing.T) {
		resolver := rc3NewNIAValidationResolver(t, c, true)
		if report, err := c.ValidatePreparedHistoryReport(resolver); !errors.Is(err, schemas.ErrSchemaScript) ||
			len(report.HistoricalStates) != 0 || len(report.PreparedStates) != 0 || len(report.CurrentStates) != 0 {
			t.Fatalf("expected empty report and official CFA script rejection, report=%+v err=%v", report, err)
		}
		rc3AssertNIAResolverOrder(t, resolver, 0)
	})
}

type rc3NIAValidationResolver struct {
	chainNet     []byte
	witnesses    map[[32]byte][]byte
	witnessOrder [][32]byte
	prepared     bool
	events       []string
}

func rc3NewNIAValidationResolver(t *testing.T, c *Container, prepared bool) *rc3NIAValidationResolver {
	t.Helper()
	r := &rc3NIAValidationResolver{
		chainNet:  fixtureChainNet(t, c),
		witnesses: make(map[[32]byte][]byte),
		prepared:  prepared,
	}
	bundles, ok := c.Value.Field("bundles")
	if !ok || bundles.Unwrap().Kind != strict_types.ValueList {
		t.Fatal("fixture has no witness bundles")
	}
	for _, item := range bundles.Unwrap().Items {
		fields := readWitnessBundle(item.Unwrap())
		witness, ok := fields.publicWitness(item.Unwrap())
		if !ok {
			t.Fatal("fixture bundle has no transaction witness")
		}
		tx, id, _, err := resolvePreparedWitness(witness, nil)
		if err != nil {
			t.Fatalf("decode embedded fixture witness: %v", err)
		}
		var raw bytes.Buffer
		if err := tx.Serialize(&raw); err != nil {
			t.Fatalf("serialize fixture witness: %v", err)
		}
		r.witnesses[id] = append([]byte(nil), raw.Bytes()...)
		r.witnessOrder = append(r.witnessOrder, id)
	}
	return r
}

func (r *rc3NIAValidationResolver) CheckRGB11ChainNet(value strict_types.Value) error {
	r.events = append(r.events, "chain-net")
	if !bytes.Equal(value.Encoded, r.chainNet) {
		return errors.New("fixture chain-network mismatch")
	}
	return nil
}

func (r *rc3NIAValidationResolver) ResolveRGB11Witness(txid [32]byte) (WitnessEvidence, error) {
	r.events = append(r.events, "witness:"+fmt.Sprintf("%x", txid[:4]))
	raw, ok := r.witnesses[txid]
	if !ok {
		return WitnessEvidence{}, errors.New("unexpected fixture witness")
	}
	if r.prepared {
		// This deliberately takes the existing prepared fallback to the exact
		// embedded transaction; it does not represent a live missing witness.
		return WitnessEvidence{State: WitnessUnknown}, nil
	}
	return WitnessEvidence{RawTx: append([]byte(nil), raw...), State: WitnessTentative}, nil
}

func (r *rc3NIAValidationResolver) ResolveRGB11Outpoint(Outpoint) (OutpointEvidence, error) {
	r.events = append(r.events, "outpoint")
	return OutpointEvidence{Known: true, Exists: true}, nil
}

func rc3AssertNIAResolverOrder(t *testing.T, resolver *rc3NIAValidationResolver, outpoints int) {
	t.Helper()
	want := []string{"chain-net"}
	for _, id := range resolver.witnessOrder {
		want = append(want, "witness:"+fmt.Sprintf("%x", id[:4]))
	}
	for i := 0; i < outpoints; i++ {
		want = append(want, "outpoint")
	}
	if !reflect.DeepEqual(resolver.events, want) {
		t.Fatalf("resolver request order changed: got %v want %v", resolver.events, want)
	}
}

func rc3LoadNIAValidationFixture(t *testing.T) *Container {
	t.Helper()
	return rc3LoadCFAValidationFixture(t, "rc3/nia_transfer.rgb",
		"188e4f5b88fa1fb0a4b11da5de9a255f5f60585b748221a66ed838fa870f5792")
}

func rc3LoadCFAValidationFixture(t *testing.T, path, digest string) *Container {
	t.Helper()
	raw, err := os.ReadFile("../testvectors/" + path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
		t.Fatalf("%s SHA-256 changed: got %s want %s", path, got, digest)
	}
	c, err := DecodeFile(raw)
	if err != nil {
		t.Fatalf("decode official %s fixture: %v", path, err)
	}
	if !c.StructuralValid || !c.GenesisValid {
		t.Fatalf("official %s fixture failed structural/genesis validation", path)
	}
	return c
}
