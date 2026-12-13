package consignment

import (
	"bytes"
	"encoding/hex"
	"errors"
	"github.com/sat20-labs/rgb11/strict_types"
	"os"
	"testing"

	"github.com/btcsuite/btcd/wire"
)

type vectorResolver struct {
	chainNet       []byte
	raw            []byte
	txid           [32]byte
	prev           Outpoint
	archived       bool
	unknownWitness bool
	unknown        bool
	currentSpent   bool
	prevUnspent    bool
}

func (r vectorResolver) CheckRGB11ChainNet(value strict_types.Value) error {
	if len(r.chainNet) == 0 || !bytes.Equal(r.chainNet, value.Encoded) {
		return errors.New("fixture chain-network mismatch")
	}
	return nil
}

func fixtureChainNet(t *testing.T, c *Container) []byte {
	t.Helper()
	g, ok := c.Value.Field("genesis")
	n, nok := g.Field("chainNet")
	if !ok || !nok || len(n.Encoded) == 0 {
		t.Fatal("fixture chain-network missing")
	}
	return append([]byte(nil), n.Encoded...)
}

func (r vectorResolver) ResolveRGB11Witness(txid [32]byte) (WitnessEvidence, error) {
	if txid != r.txid {
		return WitnessEvidence{}, errors.New("unexpected witness")
	}
	state := WitnessTentative
	if r.archived {
		state = WitnessArchived
	} else if r.unknownWitness {
		state = WitnessUnknown
	}
	return WitnessEvidence{RawTx: r.raw, State: state}, nil
}

func (r vectorResolver) ResolveRGB11Outpoint(outpoint Outpoint) (OutpointEvidence, error) {
	if r.unknown {
		return OutpointEvidence{}, nil
	}
	if outpoint == r.prev {
		return OutpointEvidence{Known: true, Exists: true, Spent: !r.prevUnspent}, nil
	}
	if outpoint.TxID == r.txid {
		return OutpointEvidence{Known: true, Exists: true, Spent: r.currentSpent}, nil
	}
	return OutpointEvidence{}, nil
}

func TestValidateOfficialNIATransferEndToEnd(t *testing.T) {
	container, resolver := loadValidationVector(t)
	report, err := container.Validate(resolver)
	if err != nil {
		t.Fatal(err)
	}
	if !report.ConsensusValid || !container.ConsensusValid || report.Bundles != 1 || report.Transitions != 1 ||
		report.Anchors != 1 || report.PendingWitnesses != 1 || len(report.CurrentStates) != 1 {
		t.Fatalf("unexpected validation report: %+v", report)
	}
	if state := report.CurrentStates[0]; state.State.Class != "fungible" || state.State.Amount != 100000 ||
		state.Outpoint.TxID != resolver.txid || state.CarrierBinding.CommitmentMethod != "opret1st" {
		t.Fatalf("unexpected projected state: %+v", state)
	}
}

func TestValidateRejectsReorgedWitness(t *testing.T) {
	container, resolver := loadValidationVector(t)
	resolver.archived = true
	if _, err := container.Validate(resolver); !errors.Is(err, ErrWitnessArchived) {
		t.Fatalf("expected archived witness rejection, got %v", err)
	}
}

func TestValidateRejectsUnknownWitness(t *testing.T) {
	container, resolver := loadValidationVector(t)
	resolver.unknownWitness = true
	resolver.prevUnspent = true
	if _, err := container.Validate(resolver); !errors.Is(err, ErrWitnessUnresolved) {
		t.Fatalf("expected unknown witness rejection, got %v", err)
	}
}

func TestValidatePreparedAcceptsEmbeddedUnbroadcastWitness(t *testing.T) {
	container, resolver := loadValidationVector(t)
	resolver.unknownWitness = true
	resolver.prevUnspent = true
	report, err := container.ValidatePrepared(resolver)
	if err != nil {
		t.Fatal(err)
	}
	if report.ConsensusValid || !report.PreparedValid || report.PreparedWitnesses != 1 ||
		len(report.CurrentStates) != 1 {
		t.Fatalf("unexpected prepared validation report: %+v", report)
	}
	state := report.CurrentStates[0]
	if state.Outpoint.TxID != resolver.txid || state.OutputValue <= 0 {
		t.Fatalf("prepared state lacks embedded witness output: %+v", state)
	}
}

func TestValidatePreparedRejectsUnavailableConsumedOutpoint(t *testing.T) {
	container, resolver := loadValidationVector(t)
	resolver.unknownWitness = true
	resolver.unknown = true
	resolver.prevUnspent = true
	if _, err := container.ValidatePrepared(resolver); !errors.Is(err, ErrOutpointUnknown) {
		t.Fatalf("expected unavailable prepared input rejection, got %v", err)
	}
}

func TestValidateRejectsUnknownSpendState(t *testing.T) {
	container, resolver := loadValidationVector(t)
	resolver.unknown = true
	if _, err := container.Validate(resolver); !errors.Is(err, ErrOutpointUnknown) {
		t.Fatalf("expected unknown outpoint rejection, got %v", err)
	}
}

func TestValidateRejectsSpentCurrentStateWithoutSpendingTxID(t *testing.T) {
	container, resolver := loadValidationVector(t)
	resolver.currentSpent = true
	if _, err := container.Validate(resolver); !errors.Is(err, ErrOutpointSpend) {
		t.Fatalf("expected spent current state rejection, got %v", err)
	}
}

func TestTxSpendsRequiresExpectedInput(t *testing.T) {
	_, resolver := loadValidationVector(t)
	tx := wire.NewMsgTx(wire.TxVersion)
	if err := tx.Deserialize(bytes.NewReader(resolver.raw)); err != nil {
		t.Fatal(err)
	}
	if !txSpends(tx, resolver.prev) {
		t.Fatal("expected witness to spend RGB11 state outpoint")
	}
	resolver.prev.Vout++
	if txSpends(tx, resolver.prev) {
		t.Fatal("witness must not close a different RGB11 state outpoint")
	}
}

func loadValidationVector(t *testing.T) (*Container, vectorResolver) {
	t.Helper()
	armored, err := os.ReadFile("../testvectors/rc11/nia-transfer.rgba")
	if err != nil {
		t.Fatal(err)
	}
	container, err := DecodeArmor(string(armored))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString("0200000001c568200c10c4ca3c351108bffc3d1e4238f94d94c06d28b6cd91a1b15b5d29140100000000fdffffff020000000000000000226a208bef6db012dbd42088e5af8ac1df536ff8de140e82fe34a0bbb3e13b912b55b322020000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	bundles, _ := container.Value.Field("bundles")
	witnessTx, ok := bundles.Unwrap().Items[0].Field("tx")
	if !ok {
		t.Fatal("v1 witness transaction missing")
	}
	tx, err := txFromStrictValue(witnessTx.Unwrap())
	if err != nil {
		t.Fatal(err)
	}
	txid := hashArray(tx.TxHash())
	prev := Outpoint{TxID: [32]byte(tx.TxIn[0].PreviousOutPoint.Hash), Vout: tx.TxIn[0].PreviousOutPoint.Index}
	return container, vectorResolver{raw: raw, txid: txid, prev: prev, chainNet: fixtureChainNet(t, container)}
}

// rgb-consensus 0.11.2-rc.3 seals::txout::witness::test::
// null_seal_is_never_closed, exercised locally without a chain resolver.
func TestRC3NullSealNeverClosed(t *testing.T) {
	null := Outpoint{Vout: wire.MaxPrevOutIndex}
	zeroTxIDOnly := Outpoint{Vout: 0}
	maxVoutOnly := Outpoint{TxID: [32]byte{1}, Vout: wire.MaxPrevOutIndex}
	witness := func(inputs ...Outpoint) *wire.MsgTx {
		tx := wire.NewMsgTx(2)
		for _, input := range inputs {
			prev := wire.OutPoint{Hash: input.TxID, Index: input.Vout}
			tx.AddTxIn(wire.NewTxIn(&prev, nil, nil))
		}
		return tx
	}
	for _, test := range []struct {
		name   string
		tx     *wire.MsgTx
		target Outpoint
		want   bool
	}{
		{"coinbase-null-prevout", witness(null), null, false},
		{"other-witness-null-prevout", witness(maxVoutOnly, null), null, false},
		{"zero-txid-only", witness(zeroTxIDOnly), zeroTxIDOnly, true},
		{"max-vout-only", witness(maxVoutOnly), maxVoutOnly, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := txSpends(test.tx, test.target); got != test.want {
				t.Fatalf("witness closed seal = %t, want %t", got, test.want)
			}
		})
	}
}
