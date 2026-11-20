package consignment

import (
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

func TestMergeHistoriesDeduplicatesSharedBundle(t *testing.T) {
	text, err := os.ReadFile("../testvectors/rc11/nia-transfer.rgba")
	if err != nil {
		t.Fatal(err)
	}
	first, err := DecodeArmor(string(text))
	if err != nil {
		t.Fatal(err)
	}
	second, err := DecodeArmor(string(text))
	if err != nil {
		t.Fatal(err)
	}
	merged, err := MergeHistories(first, second)
	if err != nil {
		t.Fatal(err)
	}
	bundles, ok := merged.Value.Field("bundles")
	if !ok || len(bundles.Unwrap().Items) != 1 {
		t.Fatalf("merged bundle count = %d", len(bundles.Unwrap().Items))
	}
	if _, err := EncodeArmor(merged.Value); err != nil {
		t.Fatal(err)
	}
}

func TestMergeHistoriesRejectsDifferentContracts(t *testing.T) {
	transferText, err := os.ReadFile("../testvectors/rc11/nia-transfer.rgba")
	if err != nil {
		t.Fatal(err)
	}
	transfer, err := DecodeArmor(string(transferText))
	if err != nil {
		t.Fatal(err)
	}
	other := *transfer
	other.ContractID = "rgb:different"
	if _, err := MergeHistories(transfer, &other); err == nil {
		t.Fatal("different contracts were merged")
	}
}

func TestSortRevealedParents(t *testing.T) {
	container, _ := loadValidationVector(t)
	genesis, _ := container.Value.Field("genesis")
	contract, err := operations.CommitGenesis(genesis)
	if err != nil {
		t.Fatal(err)
	}
	makeTransition := func(parent [32]byte, index uint16, nonce uint64) (strict_types.Value, [32]byte) {
		t.Helper()
		value, commit, err := operations.BuildTransition(operations.TransitionSpec{
			ContractID: contract.OperationID, Nonce: nonce, TransitionType: 10000,
			Inputs: []operations.TransitionInput{{OperationID: parent, AssignmentType: 4000, Index: index}},
			Outputs: []operations.TransitionOutput{
				{AssignmentType: 4000, Class: "fungible", Amount: 1, SecretSeal: [32]byte{1}},
				{AssignmentType: 4000, Class: "fungible", Amount: 1, SecretSeal: [32]byte{2}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		known := strict_types.Value{Kind: strict_types.ValueStruct, Fields: []strict_types.Field{
			{Name: "transition", Value: value},
		}}
		return known, commit.OperationID
	}
	parent, parentID := makeTransition(contract.OperationID, 0, 1)
	first, firstID := makeTransition(parentID, 0, 2)
	second, secondID := makeTransition(parentID, 1, 3)
	list := strict_types.Value{Kind: strict_types.ValueList, Items: []strict_types.Value{second, first, parent}}
	if err := sortKnownTransitions(&list, map[[32]byte]int{secondID: 0, firstID: 1, parentID: 2}); err != nil {
		t.Fatal(err)
	}
	for i, want := range [][32]byte{parentID, secondID, firstID} {
		value, _ := list.Items[i].Field("transition")
		commit, err := operations.CommitTransition(value)
		if err != nil || commit.OperationID != want {
			t.Fatalf("transition %d: %x, want %x: %v", i, commit.OperationID, want, err)
		}
	}
}
