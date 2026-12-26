package consignment

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
)

func TestRC4IFAAnchoredHistory(t *testing.T) {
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

	// Decode the actual genesis instead of trusting the status stored in the
	// published valid-contract wrapper.
	original := fixture(t, "rc4/upstream/ifa-example.rgb", "631ea029dc8899642f640ff7fe1b5e4a14a6306e035bff53de652f0d9da9f617")
	payload, magic := bytes.CutPrefix(original, []byte("RGB\x00VCO"))
	payload, status := bytes.CutSuffix(payload, []byte(`{"warnings":[],"txOrdMap":{},"opsDag":null}`))
	if !magic || !status {
		t.Fatal("unexpected official IFA VCO layout")
	}
	contract, err := Decode(payload)
	if err != nil {
		t.Fatal(err)
	}
	if contract.GenesisReport.Kind != schemas.IFA || !contract.GenesisReport.ScriptValid {
		t.Fatal("invalid official IFA genesis")
	}

	const (
		inflationOp = "f80aeb54aeda034c23409c4a3cb53b567e33f605c2c7c7b8f14a6acbc6a1576e"
		inflationTx = "4b90ed292088557a9b61b6cbbd1203c15e77eec8953981d1a60e82d25286c74c"
		rightsOp    = "721cad4b77d4e7d5bbe8b71d64b210fba9736a66d98f882d58d6457bae660c53"
		rightsTx    = "44f07ce4aa617285b9f0d734cef58e3cbd72988157ac8a1eff45ab7427f9f880"
	)
	for _, tc := range []struct {
		name, digest string
		kinds        []uint64
		ops, txids   []string
		errContext   string
	}{
		{
			name:   "ifa_inflate_transfer",
			digest: "2698e62ffe90dedd4366716c3b1f3f649cf0d61520dd968bc10f02d1ca2e5caf",
			kinds:  []uint64{8000, 10000},
			ops:    []string{inflationOp, "e88f98928be3be01c80956a305f4b66d2ee6a4914cd2d87644eab71a7772a5a9"},
			txids:  []string{inflationTx, "26f306500394c069d956768187fb9331621d0a2c602b0f1b491b3313070d7ff0"},
		},
		{
			name:   "ifa_rights_burn",
			digest: "d05f2ee43e8a229d4428f3831283974e214179fe9677de6206ea0806a6d649bf",
			kinds:  []uint64{8000, 8015, 8010},
			ops:    []string{inflationOp, rightsOp, "a99e25ed5a9537d1d433776dc57474ea5d1c89b78b56e46814ec5b6b2103c835"},
			txids:  []string{inflationTx, rightsTx, "778e68860aca2cff9900aa58d1483fcf87047ea4f45f648dfaa09bd23d4804b2"},
		},
		{
			name:       "ifa_bad_allowance",
			digest:     "fedbfaf5db50359939467ddda2fa7af44833ef9e045e10043f51c410c46db74c",
			kinds:      []uint64{8000},
			ops:        []string{"bc8f3e7febf2f7e67fb9c8c8c9b5ce52abff30f5b50cb186148e898f6a245106"},
			errContext: "(errno 31)",
		},
		{
			name:       "ifa_bad_burn_zero",
			digest:     "0b5525642f6c6aafceb70d79c7f3ea6d7372bc851d102bb6725395571a83bba9",
			kinds:      []uint64{8000, 8015, 8010},
			ops:        []string{inflationOp, rightsOp, "552814fcdd43a8de8f3cabab26dd7801a0ceb222af8163448b7e60512a312567"},
			errContext: "(errno 40)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := fixture(t, "rc4/"+tc.name+".rgb", tc.digest)
			transfer, err := DecodeFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !transfer.StructuralValid || !transfer.GenesisValid || transfer.ContractID != contract.ContractID ||
				transfer.SchemaID != contract.SchemaID {
				t.Fatal("transfer does not contain the official IFA genesis")
			}
			if roundTrip, err := EncodeFile(transfer); err != nil || !bytes.Equal(roundTrip, raw) {
				t.Fatalf("binary round trip: %v", err)
			}

			witnesses, _ := transfer.Value.Field("bundles")
			var kinds []uint64
			var ops []string
			for _, witness := range witnesses.Unwrap().Items {
				value, _ := witness.Unwrap().Field("bundle")
				bundle, err := operations.CommitBundle(value)
				if err != nil || len(bundle.Transitions) != 1 {
					t.Fatalf("expected one transition per bundle: %v", err)
				}
				transition := bundle.Transitions[0]
				kindValue, found := transition.Field("transitionType")
				kind, integer := kindValue.Unwrap().Uint64()
				if !found || !integer {
					t.Fatal("invalid IFA transition type")
				}
				kinds = append(kinds, kind)
				op, err := operations.CommitTransition(transition)
				if err != nil {
					t.Fatal(err)
				}
				ops = append(ops, fmt.Sprintf("%x", op.OperationID))
			}
			if !slices.Equal(kinds, tc.kinds) || !slices.Equal(ops, tc.ops) {
				t.Fatalf("unexpected operations: kinds=%v IDs=%v", kinds, ops)
			}

			pending, err := transfer.ValidateDeterministic()
			if transfer.ConsensusValid {
				t.Fatal("offline validation marked the history as fully validated")
			}
			if tc.errContext != "" {
				if pending != nil || !errors.Is(err, schemas.ErrSchemaScript) || !strings.Contains(err.Error(), tc.errContext) {
					t.Fatalf("expected script rejection (%s), got %v", tc.errContext, err)
				}
				return
			}
			if err != nil || pending == nil || len(pending.Claims()) != 0 {
				t.Fatalf("expected pending validation without claims: %v", err)
			}
			var txids []string
			for _, id := range pending.Witnesses() {
				txids = append(txids, chainhash.Hash(id).String())
			}
			if !slices.Equal(txids, tc.txids) {
				t.Fatalf("unexpected pending witnesses %v", txids)
			}
		})
	}
}
