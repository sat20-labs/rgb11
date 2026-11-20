package operations_test

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/anchors"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/seals"
	"github.com/sat20-labs/rgb11/strict_types"
)

func rc2Transfer(t *testing.T, revealed bool) (strict_types.Value, []operations.TransitionInput) {
	t.Helper()
	contract := decodeBuilder32(t, "934bec6bace308b61f9ebbbadee9ee26fa99d88549e7394437394532488936ec")
	seal := seals.NewWitnessBlindSeal(1, 0x0102030405060708)
	out := operations.TransitionOutput{AssignmentType: 4000, Class: "fungible", Amount: 100000}
	if revealed {
		out.RevealedSeal = &seal
	} else {
		secret, err := seal.Conceal()
		if err != nil {
			t.Fatal(err)
		}
		out.SecretSeal = [32]byte(secret)
	}
	inputs := []operations.TransitionInput{{OperationID: contract, AssignmentType: 4000}}
	v, _, err := operations.BuildTransition(operations.TransitionSpec{ContractID: contract, Nonce: 42, TransitionType: 10000, Inputs: inputs, Outputs: []operations.TransitionOutput{out}})
	if err != nil {
		t.Fatal(err)
	}
	return v, inputs
}

func TestRC2AssignmentDisclosure(t *testing.T) {
	legacy, err := strict_types.RC11Registry()
	if err != nil {
		t.Fatal(err)
	}
	var disclosures [][]byte
	for _, revealed := range []bool{false, true} {
		v, _ := rc2Transfer(t, revealed)
		// The new struct and old union have the same bytes and operation identity.
		old, err := legacy.Decode("RGBCommit", "Transition", v.Encoded)
		if err != nil {
			t.Fatal(err)
		}
		nowID, err := operations.CommitTransition(v)
		if err != nil {
			t.Fatal(err)
		}
		oldID, err := operations.CommitTransition(old)
		if err != nil {
			t.Fatal(err)
		}
		if nowID.OperationID != oldID.OperationID {
			t.Fatal("assignment representation changed operation ID")
		}
		got, err := operations.EncodeDisclose(v)
		if err != nil {
			t.Fatal(err)
		}
		want, err := operations.EncodeDisclose(old)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatal("assignment representation changed disclosure")
		}
		disclosures = append(disclosures, got)
	}
	if bytes.Equal(disclosures[0], disclosures[1]) {
		t.Fatal("revealing a seal must change disclosure")
	}
}

func TestRC2FullWitnessEncoding(t *testing.T) {
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(&wire.TxIn{PreviousOutPoint: wire.OutPoint{Index: 3}, SignatureScript: []byte{0x51}, Sequence: 4, Witness: wire.TxWitness{[]byte{5}, []byte{6, 7}}})
	tx.AddTxOut(&wire.TxOut{Value: 8, PkScript: []byte{0x51}})
	tx.LockTime = 9
	// Strict lengths are u32, not Bitcoin CompactSize; this is independently
	// specified from the transaction fields above.
	const txHex = "0200000001000000000000000000000000000000000000000000000000000000000000000000000003000000010000005104000000020000000100000005020000000607010000000800000000000000010000005109000000"
	raw, err := operations.StrictBitcoinTx(tx)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(raw) != txHex {
		t.Fatalf("wrong strict Bitcoin transaction: %x", raw)
	}
	transition, inputs := rc2Transfer(t, false)
	bundle, _, err := operations.BuildBundle(inputs, transition)
	if err != nil {
		t.Fatal(err)
	}
	witness, err := operations.BuildOpretWitnessBundleWithTx(tx, bundle, anchors.MPCProof{})
	if err != nil {
		t.Fatal(err)
	}
	want := txHex + "00" + "00000000" + "0000" + "00" + "02" + hex.EncodeToString(bundle.Encoded)
	if hex.EncodeToString(witness.Encoded) != want {
		t.Fatalf("wrong V1 witness bytes: %x", witness.Encoded)
	}
	if _, ok := witness.Field("tx"); !ok {
		t.Fatal("V1 witness lacks full tx")
	}
	if _, ok := witness.Field("pubWitness"); ok {
		t.Fatal("V1 witness retained legacy witness union")
	}
	spv, ok := witness.Field("spvProof")
	if !ok || spv.Unwrap().Name != "none" {
		t.Fatal("expected absent optional SPV")
	}
	// The txid-only entry point is explicitly legacy: it must not masquerade
	// as a V1 witness with sufficient transaction data.
	old, err := operations.BuildOpretWitnessBundle([32]byte(tx.TxHash()), bundle, anchors.MPCProof{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := old.Field("pubWitness"); !ok {
		t.Fatal("legacy witness lacks pubWitness")
	}
	if _, ok := old.Field("tx"); ok {
		t.Fatal("legacy witness masquerades as V1")
	}
}

func TestRC2MultiAssignment(t *testing.T) {
	contract := decodeBuilder32(t, "934bec6bace308b61f9ebbbadee9ee26fa99d88549e7394437394532488936ec")
	first := seals.NewWitnessBlindSeal(1, 0x0102030405060708)
	duplicate := seals.NewWitnessBlindSeal(256, 7)
	var hidden [32]byte
	for i := range hidden {
		hidden[i] = 1
	}
	value, commitment, err := operations.BuildTransition(operations.TransitionSpec{
		ContractID: contract, Nonce: 43, TransitionType: 10000,
		Inputs: []operations.TransitionInput{{OperationID: contract, AssignmentType: 4000}},
		Outputs: []operations.TransitionOutput{
			{AssignmentType: 4000, Class: "fungible", Amount: 10, SecretSeal: hidden},
			{AssignmentType: 4000, Class: "fungible", Amount: 20, RevealedSeal: &duplicate},
			{AssignmentType: 4000, Class: "fungible", Amount: 30, RevealedSeal: &first},
			{AssignmentType: 4000, Class: "fungible", Amount: 99_940, RevealedSeal: &duplicate},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(value.Encoded); got != rc2Vector(t, "nia_multi_transition_hex") {
		t.Fatalf("multi-assignment strict bytes differ from Rust: %s", got)
	}
	if got := hex.EncodeToString(commitment.OperationID[:]); got != rc2Vector(t, "nia_multi_transition_id") {
		t.Fatalf("multi-assignment operation id differs from Rust: %s", got)
	}
}
