package consignment

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
)

func TestRC3UDAAnchoredTransfer(t *testing.T) {
	fixture := func(t *testing.T, path, digest string) []byte {
		t.Helper()
		raw, err := os.ReadFile("../testvectors/" + path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
			t.Fatalf("%s: SHA256 %s != %s", path, got, digest)
		}
		return raw
	}

	// The published VCO includes a stored validation status. Check the decoded
	// strict payload instead of trusting that appended status.
	raw := fixture(t, "rc2/upstream/uda-example.rgb", "09ce29ac394382913e788e53e96c15d4d280c53288cae85b9abdb2aba982d6cb")
	payload, magic := bytes.CutPrefix(raw, []byte("RGB\x00VCO"))
	payload, status := bytes.CutSuffix(payload, []byte(`{"warnings":[],"txOrdMap":{},"opsDag":null}`))
	if !magic || !status {
		t.Fatal("unexpected official UDA VCO layout")
	}
	contract, err := Decode(payload)
	if err != nil {
		t.Fatal(err)
	}
	if contract.GenesisReport.Kind != schemas.UDA || !contract.GenesisReport.ScriptValid {
		t.Fatal("invalid official UDA genesis")
	}

	for _, tc := range []struct {
		name, digest, opID string
		valid              bool
	}{
		{"uda_transfer", "66a861d5c7bb604c2dbf2764ff82316d7d9a3edeb28fed3f107b2bfc33780f01",
			"f2b02ebbfdb65de168d27582c45aad67116dbed967b7f8029a72c7e14c25ea97", true},
		{"uda_bad_token", "1d2601a02fa666a0d0b051fa6aa1ce84b50f0d50f2e53ded556cb78105e52672",
			"392b8a3678a2a658ae44bd9dbd4a4931e963f89f948736ef20c7e75a770b3a6e", false},
		{"uda_bad_fraction", "51b51bfdb899b02bf4dafab9a193dea992498d30b0f644231653abc0b2786008",
			"40cb6637db7767b85dc9db30732b3a911a30ed4b7892486e09bf03fb2da11d10", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := fixture(t, "rc3/"+tc.name+".rgb", tc.digest)
			transfer, err := DecodeFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !transfer.StructuralValid || !transfer.GenesisValid || transfer.ContractID != contract.ContractID ||
				transfer.SchemaID != contract.SchemaID {
				t.Fatal("transfer does not contain the official UDA genesis")
			}
			if roundTrip, err := EncodeFile(transfer); err != nil || !bytes.Equal(roundTrip, raw) {
				t.Fatalf("binary round trip: %v", err)
			}
			witnesses, _ := transfer.Value.Field("bundles")
			if len(witnesses.Unwrap().Items) != 1 {
				t.Fatal("expected one anchored bundle")
			}
			bundleValue, _ := witnesses.Unwrap().Items[0].Unwrap().Field("bundle")
			bundle, err := operations.CommitBundle(bundleValue)
			if err != nil || len(bundle.Transitions) != 1 {
				t.Fatalf("expected one transition: %v", err)
			}
			op, err := operations.CommitTransition(bundle.Transitions[0])
			if err != nil || fmt.Sprintf("%x", op.OperationID) != tc.opID {
				t.Fatalf("unexpected transition ID %x: %v", op.OperationID, err)
			}

			pending, err := transfer.ValidateDeterministic()
			if transfer.ConsensusValid {
				t.Fatal("offline validation marked the transfer as fully validated")
			}
			if !tc.valid {
				if pending != nil || !errors.Is(err, schemas.ErrSchemaScript) {
					t.Fatalf("expected script rejection, got %v", err)
				}
				return
			}
			if err != nil || pending == nil {
				t.Fatalf("expected pending validation: %v", err)
			}
			witnessIDs := pending.Witnesses()
			if len(witnessIDs) != 1 || chainhash.Hash(witnessIDs[0]).String() != "a62fb5072df5d3d92a4f36b7fbf95f2a409377d642c68e24feacd9ac057896e6" ||
				len(pending.Claims()) != 0 {
				t.Fatal("unexpected pending UDA evidence")
			}
		})
	}
}
