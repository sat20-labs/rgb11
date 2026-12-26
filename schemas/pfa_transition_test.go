package schemas_test

import (
	"errors"
	"os"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
)

func TestPFAResolverRetainsIssuerStateShape(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc4/pfa_signed.rgb")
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
	genesis, _ := contract.Value.Field("genesis")
	globals, _ := genesis.Field("globals")
	var pubkey []byte
	for _, entry := range globals.Unwrap().Entries {
		if ty, ok := testNumber(entry.Key); ok && ty == 3006 {
			pubkey, _ = entry.Value.Unwrap().Items[0].Bytes()
		}
	}
	key, err := btcec.ParsePubKey(pubkey)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		issuer    [][]byte
		wantValid bool
	}{
		{"one canonical key", [][]byte{pubkey}, true},
		{"one uncompressed direct key", [][]byte{key.SerializeUncompressed()}, true},
		{"ambiguous issuer", [][]byte{pubkey, pubkey}, false},
		{"missing issuer", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			r, err := schemas.ValidateTransition(schema, types, bundle.Transitions[0], schemas.TransitionContext{
				ContractID: contractID, ContractGlobals: map[uint64][][]byte{3006: tc.issuer},
			}, schemas.InputResolverFunc(func(schemas.InputRef) (schemas.ResolvedInput, error) {
				calls++
				return schemas.ResolvedInput{Class: "fungible", Amount: 100000}, nil
			}))
			if calls != 1 || !r.ConformanceValid || !r.StateTypesValid || !r.InputsResolved {
				t.Fatalf("expected one resolved input and generic checks passed, got %+v (%v)", r, err)
			}
			if tc.wantValid {
				if !r.ScriptValid || err != nil {
					t.Fatalf("expected valid script, got %+v (%v)", r, err)
				}
			} else if r.ScriptValid || !errors.Is(err, schemas.ErrSchemaScript) {
				t.Fatalf("expected script error for missing or ambiguous issuer, got %+v (%v)", r, err)
			}
		})
	}
}
