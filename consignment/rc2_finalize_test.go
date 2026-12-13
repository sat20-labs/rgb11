package consignment

import (
	"bytes"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/strict_types"
)

// These are independent, simulated chain answers for the pinned official
// history. They are not inferred from Container.CurrentStates or its seals.
type bfaFinalResolver struct {
	*bfaOracleResolver
	outpoints map[Outpoint]OutpointEvidence
	wrongNet  bool
	archived  bool
	unknownTx bool
	wrongTx   bool
}

func (r *bfaFinalResolver) CheckRGB11ChainNet(v strict_types.Value) error {
	if r.wrongNet {
		return ErrChainNetUnverified
	}
	return r.bfaOracleResolver.CheckRGB11ChainNet(v)
}
func (r *bfaFinalResolver) ResolveRGB11Witness(id [32]byte) (WitnessEvidence, error) {
	if r.unknownTx {
		return WitnessEvidence{}, ErrWitnessUnresolved
	}
	e, err := r.bfaOracleResolver.ResolveRGB11Witness(id)
	if r.archived {
		e.State = WitnessArchived
	}
	if r.wrongTx && err == nil {
		tx := new(wire.MsgTx)
		if err := tx.Deserialize(bytes.NewReader(e.RawTx)); err != nil {
			return WitnessEvidence{}, err
		}
		tx.LockTime++
		var encoded bytes.Buffer
		if err := tx.Serialize(&encoded); err != nil {
			return WitnessEvidence{}, err
		}
		e.RawTx = encoded.Bytes()
	}
	return e, err
}
func (r *bfaFinalResolver) ResolveRGB11Outpoint(p Outpoint) (OutpointEvidence, error) {
	return r.outpoints[p], nil
}

// Deliberately expose chain capabilities without an external-anchor resolver.
type rc2ChainOnly struct {
	BitcoinResolver
	ChainNetResolver
}

func loadBfaFinal(t *testing.T) (*Container, *bfaFinalResolver, Outpoint) {
	t.Helper()
	c, base := loadBfaOracle(t, "bfa-history")
	point := func(txid string, vout uint32) Outpoint {
		h, err := chainhash.NewHashFromStr(txid)
		if err != nil {
			t.Fatal(err)
		}
		return Outpoint{TxID: [32]byte(*h), Vout: vout}
	}
	// The Rust oracle consumes the first genesis mint right and transfers
	// the minted allocation to output 1. The other mint right remains at 2.
	right := point("14295d5bb1a191cdb6286dc0944df938421e3dfcbf0811353ccac4100c2068c5", 2)
	terminal := Outpoint{TxID: base.transfer, Vout: 1}
	r := &bfaFinalResolver{bfaOracleResolver: base, outpoints: map[Outpoint]OutpointEvidence{
		right:    {Known: true, Exists: true},
		terminal: {Known: true, Exists: true},
	}}
	return c, r, terminal
}

func TestRC2FinalizeLifecycle(t *testing.T) {
	c, r, terminal := loadBfaFinal(t)
	p, err := c.ValidateDeterministic()
	if err != nil {
		t.Fatal(err)
	}
	if c.ConsensusValid || len(p.Witnesses()) != 2 || len(p.Claims()) != 1 {
		t.Fatal("deterministic validation discharged external obligations")
	}

	// Original containers and returned obligation slices remain caller-owned.
	// Mutating their backing storage must not change the pending snapshot.
	c.Value.Fields[0].Name = "changed"
	c.Definition.Schema.Fields[0].Name = "changed"
	witnesses, anchors := p.Witnesses(), p.Claims()
	witnesses[0] = [32]byte{}
	anchors[0].Amount = 0
	if p.Claims()[0] != r.claim || p.Witnesses()[0] == ([32]byte{}) {
		t.Fatal("pending snapshot shares caller-owned obligations")
	}

	report, err := p.Finalize(r, r)
	if err != nil {
		t.Fatal(err)
	}
	if !report.ConsensusValid || report.PreparedValid || c.ConsensusValid ||
		report.Transitions != 2 || report.MinedWitnesses != 2 || len(report.CurrentStates) != 2 {
		t.Fatalf("unexpected finalized result: %+v", report)
	}
	var amount uint64
	for _, state := range report.CurrentStates {
		if state.State.Class == "fungible" {
			if state.Outpoint != terminal {
				t.Fatalf("allocation projected to an unexpected outpoint: %+v", state.Outpoint)
			}
			amount += state.State.Amount
		}
	}
	if amount != 100 {
		t.Fatalf("finalized amount=%d want=100", amount)
	}

	// A previously successful pending object is not a reusable approval.
	// Finalize must consult fresh chain evidence and clear stale validity.
	r.archived = true
	report, err = p.Finalize(r, r)
	if !errors.Is(err, ErrWitnessArchived) || report.ConsensusValid || p.consignment.container.ConsensusValid {
		t.Fatalf("stale finalized state survived reorg: %v", err)
	}
	r.archived = false
	if report, err = p.Finalize(r, r); err != nil || !report.ConsensusValid {
		t.Fatalf("fresh evidence could not revalidate snapshot: %v", err)
	}
}

func TestRC2FinalizeEvidence(t *testing.T) {
	for _, name := range []string{
		"missing_chain", "missing_network", "wrong_network", "unresolved_witness",
		"archived_witness", "mismatched_witness", "missing_anchor", "wrong_anchor", "wrong_chain", "unknown_outpoint",
	} {
		t.Run(name, func(t *testing.T) {
			c, r, terminal := loadBfaFinal(t)
			p, err := c.ValidateDeterministic()
			if err != nil {
				t.Fatal(err)
			}
			var chain BitcoinResolver = rc2ChainOnly{r, r}
			var anchors ClaimResolver = r
			var want error
			switch name {
			case "missing_chain":
				chain, want = nil, ErrWitnessUnresolved
			case "missing_network":
				chain, want = struct{ BitcoinResolver }{r}, ErrChainNetUnverified
			case "wrong_network":
				r.wrongNet, want = true, ErrChainNetUnverified
			case "unresolved_witness":
				r.unknownTx, want = true, ErrWitnessUnresolved
			case "archived_witness":
				r.archived, want = true, ErrWitnessArchived
			case "mismatched_witness":
				r.wrongTx, want = true, ErrWitnessMismatch
			case "missing_anchor":
				anchors, want = nil, ErrClaimsPending
			case "wrong_anchor":
				r.claim.Amount--
				want = ErrClaimUnconfirmed
			case "wrong_chain":
				r.chain, want = 2, ErrClaimChain
			case "unknown_outpoint":
				delete(r.outpoints, terminal)
				want = ErrOutpointUnknown
			}
			report, err := p.Finalize(chain, anchors)
			if !errors.Is(err, want) || report.ConsensusValid || report.PreparedValid ||
				p.consignment.container.ConsensusValid || c.ConsensusValid {
				t.Fatalf("external evidence failure escaped Finalize: want %v, got %v; %+v", want, err, report)
			}
		})
	}
}
