package operations_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/seals"
)

func TestBuildConfidentialTransitionMatchesRust(t *testing.T) {
	contract := decodeBuilder32(t, "934bec6bace308b61f9ebbbadee9ee26fa99d88549e7394437394532488936ec")
	seal, err := seals.NewWitnessBlindSeal(1, 0x0102030405060708).Conceal()
	if err != nil {
		t.Fatal(err)
	}
	value, commitment, err := operations.BuildTransition(operations.TransitionSpec{
		ContractID: contract, Nonce: 42, TransitionType: 10000,
		Inputs:  []operations.TransitionInput{{OperationID: contract, AssignmentType: 4000}},
		Outputs: []operations.TransitionOutput{{AssignmentType: 4000, Class: "fungible", Amount: 100_000, SecretSeal: [32]byte(seal)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	expected := rc2Vector(t, "nia_confidential_transition_strict_hex")
	if got := hex.EncodeToString(value.Encoded); got != expected {
		t.Fatalf("transition strict encoding = %s, want %s", got, expected)
	}
	if got, want := hex.EncodeToString(commitment.OperationID[:]), rc2Vector(t, "nia_transition_id"); got != want {
		t.Fatalf("transition id = %s, want %s", got, want)
	}
}

func TestBuildRevealedTransitionMatchesRust(t *testing.T) {
	contract := decodeBuilder32(t, "934bec6bace308b61f9ebbbadee9ee26fa99d88549e7394437394532488936ec")
	seal := seals.NewWitnessBlindSeal(1, 0x0102030405060708)
	value, commitment, err := operations.BuildTransition(operations.TransitionSpec{
		ContractID: contract, Nonce: 42, TransitionType: 10000,
		Inputs:  []operations.TransitionInput{{OperationID: contract, AssignmentType: 4000}},
		Outputs: []operations.TransitionOutput{{AssignmentType: 4000, Class: "fungible", Amount: 100_000, RevealedSeal: &seal}},
	})
	if err != nil {
		t.Fatal(err)
	}
	expected := rc2Vector(t, "nia_transition_strict_hex")
	if got := hex.EncodeToString(value.Encoded); got != expected {
		t.Fatalf("transition strict encoding = %s, want %s", got, expected)
	}
	if got, want := hex.EncodeToString(commitment.OperationID[:]), rc2Vector(t, "nia_transition_id"); got != want {
		t.Fatalf("transition id = %s, want %s", got, want)
	}
}

func decodeBuilder32(t *testing.T, value string) [32]byte {
	t.Helper()
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		t.Fatal(err)
	}
	var out [32]byte
	copy(out[:], raw)
	return out
}

func rc2Vector(t *testing.T, key string) string {
	t.Helper()
	raw, err := os.ReadFile("../testvectors/rc4/core.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Vectors map[string]string `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	value, ok := corpus.Vectors[key]
	if !ok || value == "" {
		t.Fatalf("official rc2 oracle lacks %s", key)
	}
	return value
}

func TestRC3NullSealTransitionBuilder(t *testing.T) {
	zeroTxID := [32]byte{}
	nonzeroTxID := [32]byte{1}
	null := seals.GraphBlindSeal{TxID: &zeroTxID, Vout: math.MaxUint32}
	witness := seals.NewWitnessBlindSeal(math.MaxUint32, 0)
	concealed, err := null.Conceal()
	if err != nil {
		t.Fatal(err)
	}
	contract := decodeBuilder32(t, "934bec6bace308b61f9ebbbadee9ee26fa99d88549e7394437394532488936ec")
	build := func(output operations.TransitionOutput) (bool, error) {
		value, _, err := operations.BuildTransition(operations.TransitionSpec{
			ContractID: contract, Nonce: 42, TransitionType: 10000,
			Inputs:  []operations.TransitionInput{{OperationID: contract, AssignmentType: 4000}},
			Outputs: []operations.TransitionOutput{output},
		})
		return len(value.Encoded) != 0, err
	}
	for _, class := range []string{"declarative", "fungible", "structured"} {
		t.Run("reject-"+class, func(t *testing.T) {
			built, err := build(operations.TransitionOutput{AssignmentType: 4000, Class: class, Amount: 1, RevealedSeal: &null})
			if built || !errors.Is(err, operations.ErrBuildTransition) {
				t.Fatalf("explicit null seal: produced transition = %t, err = %v; want ErrBuildTransition", built, err)
			}
		})
	}
	// The official builder only inspects revealed concrete outpoints.
	for _, test := range []struct {
		name      string
		seal      *seals.GraphBlindSeal
		concealed [32]byte
	}{
		{"zero-txid-only", &seals.GraphBlindSeal{TxID: &zeroTxID, Vout: 0}, [32]byte{}},
		{"max-vout-only", &seals.GraphBlindSeal{TxID: &nonzeroTxID, Vout: math.MaxUint32}, [32]byte{}},
		{"unresolved-witness-txid", &witness, [32]byte{}},
		{"concealed-seal", nil, [32]byte(concealed)},
	} {
		t.Run(test.name, func(t *testing.T) {
			built, err := build(operations.TransitionOutput{
				AssignmentType: 4000, Class: "fungible", Amount: 1, RevealedSeal: test.seal, SecretSeal: test.concealed,
			})
			if !built || err != nil {
				t.Fatalf("other seal: produced transition = %t, err = %v; want a committed transition", built, err)
			}
		})
	}
}
