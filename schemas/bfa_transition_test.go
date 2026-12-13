package schemas_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

func TestBFADirectMintRequiresWitnessForClaim(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc2/bfa-history.rgb")
	if err != nil {
		t.Fatal(err)
	}
	contract, err := consignment.DecodeFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := os.ReadFile("../testvectors/rc2/bfa-history.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		MintOpIDHex   string
		MintWitnessID string
		ClaimAmount   uint64
		BeforeBlock   uint64
	}
	if err := json.Unmarshal(receipt, &expected); err != nil {
		t.Fatal(err)
	}
	wantOp, err := hex.DecodeString(expected.MintOpIDHex)
	if err != nil || len(wantOp) != 32 {
		t.Fatal("invalid expected mint operation ID")
	}
	witnessID, err := chainhash.NewHashFromStr(expected.MintWitnessID)
	if err != nil {
		t.Fatal(err)
	}
	var mint strict_types.Value
	bundles, _ := contract.Value.Field("bundles")
	for _, item := range bundles.Unwrap().Items {
		bundleValue, _ := item.Unwrap().Field("bundle")
		bundle, err := operations.CommitBundle(bundleValue)
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range bundle.Transitions {
			ty, _ := op.Field("transitionType")
			if id, ok := testNumber(ty); ok && id == 8013 {
				mint = op
			}
		}
	}
	contractID, err := baid64.Decode32(contract.ContractID, baid64.RGBContractOptions())
	if err != nil {
		t.Fatal(err)
	}
	schema, types := contract.SchemaValues()
	for _, tc := range []struct {
		name    string
		witness [32]byte
		valid   bool
	}{
		{"with validated witness identity", [32]byte(*witnessID), true},
		{"missing witness", [32]byte{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			report, err := schemas.ValidateTransition(schema, types, mint, schemas.TransitionContext{
				ContractID: contractID, WitnessTxID: tc.witness,
			}, schemas.InputResolverFunc(func(ref schemas.InputRef) (schemas.ResolvedInput, error) {
				calls++
				if ref.AssignmentType != 4013 || ref.Index != 0 {
					return schemas.ResolvedInput{}, errors.New("wrong mint right")
				}
				return schemas.ResolvedInput{Class: "declarative"}, nil
			}))
			if calls != 1 || !report.ConformanceValid || !report.StateTypesValid || !report.InputsResolved {
				t.Fatalf("expected one resolved mint right and generic checks passed, got %+v (%v)", report, err)
			}
			if tc.valid {
				claim := schemas.LockClaim{OperationID: [32]byte(wantOp), WitnessTxID: tc.witness, Amount: expected.ClaimAmount, BeforeBlock: expected.BeforeBlock}
				if err != nil || !report.ScriptValid || len(report.Claims) != 1 || report.Claims[0] != claim {
					t.Fatalf("expected exact pending claim %+v, got %+v (%v)", claim, report, err)
				}
			} else if report.ScriptValid || !errors.Is(err, schemas.ErrSchemaScript) || len(report.Claims) != 0 {
				t.Fatalf("expected failed script with no claims, got %+v (%v)", report, err)
			}
		})
	}
}
