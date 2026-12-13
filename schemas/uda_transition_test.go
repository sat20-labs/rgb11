package schemas_test

import (
	"errors"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
)

func TestUDAResolverRetainsPriorTokenShape(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc3/uda_transfer.rgb")
	if err != nil {
		t.Fatal(err)
	}
	contract, err := consignment.DecodeFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	bundles, _ := contract.Value.Field("bundles")
	witness := bundles.Unwrap().Items[0].Unwrap()
	bv, _ := witness.Field("bundle")
	bundle, err := operations.CommitBundle(bv)
	if err != nil {
		t.Fatal(err)
	}
	contractID, err := baid64.Decode32(contract.ContractID, baid64.RGBContractOptions())
	if err != nil {
		t.Fatal(err)
	}
	schema, types := contract.SchemaValues()
	for _, tc := range []struct {
		name      string
		datum     []byte
		wantValid bool
	}{
		{"valid", []byte{2, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0}, true},
		{"token_only", []byte{2, 0, 0, 0}, true},
		{"truncated_token", []byte{2}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			r, err := schemas.ValidateTransition(schema, types, bundle.Transitions[0],
				schemas.TransitionContext{ContractID: contractID}, schemas.InputResolverFunc(func(in schemas.InputRef) (schemas.ResolvedInput, error) {
					calls++
					return schemas.ResolvedInput{Class: "structured", Data: tc.datum}, nil
				}))
			if calls != 1 || !r.ConformanceValid || !r.StateTypesValid || !r.InputsResolved {
				t.Fatalf("expected one resolved input and generic checks passed, got %+v (%v)", r, err)
			}
			if tc.wantValid {
				if !r.ScriptValid || err != nil {
					t.Fatalf("expected valid script, got %+v (%v)", r, err)
				}
			} else if r.ScriptValid || !errors.Is(err, schemas.ErrSchemaScript) {
				t.Fatalf("expected script error for the truncated token, got %+v (%v)", r, err)
			}
		})
	}
}
