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

func TestRC3IFAAnchoredHistory(t *testing.T) {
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
	original := fixture(t, "rc2/upstream/ifa-example.rgb", "84a5523aa982b46de3c5ffe8c0e28ca3016391a4de979f9fe91ac067395d1201")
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
		inflationOp = "828574532186e17959ef8ff7861e1ccc902cb6f270a7ba25737d227ebf41e87b"
		inflationTx = "faf29cf657a4d6f7caec9ed015f51522e0843534b70a4ba278c80787eaea5f2c"
		rightsOp    = "750e0d11c1730e93d85fccf0a21c60239fe0c67e6c9b15b2b33f2e5078400a1b"
		rightsTx    = "856aa6ffb7fd192aaf7cd34fabd90d5d2cbd0343d35c4c7af2bd3a34ee421765"
	)
	for _, tc := range []struct {
		name, digest string
		kinds        []uint64
		ops, txids   []string
		errContext   string
	}{
		{
			name:   "ifa_inflate_transfer",
			digest: "320bfaa0b814ff678aa6762c4f028124f7734a3953e8b6333f3c7481a1dde4f1",
			kinds:  []uint64{8000, 10000},
			ops:    []string{inflationOp, "c2c3bfc1e0e615cabf100f4e2e92f469c9693507c11e068c01a12f6733e78b2b"},
			txids:  []string{inflationTx, "402a00e908a5ef2da43c371014fd4a123ca19a9f2fda282b4134420e74d82074"},
		},
		{
			name:   "ifa_rights_burn",
			digest: "2b7e5fb205c2e67e1d2783e6ba247d4e8e86c9ffe17d40b402b9ebc3af8e1f35",
			kinds:  []uint64{8000, 8015, 8010},
			ops:    []string{inflationOp, rightsOp, "eb2f0a195a5515cfde807a59015f4c6d7631632688a19de6c84133494c1a1ef9"},
			txids:  []string{inflationTx, rightsTx, "bd90fb661800bc814f98b377a24d482a09085a5f8afa633eb03dc336c63ebef4"},
		},
		{
			name:       "ifa_bad_allowance",
			digest:     "8812376af8ba1dd8e30e39b359cf2bd83d301f0a32bc4d19dae6189a972c9387",
			kinds:      []uint64{8000},
			ops:        []string{"1e9cdc293e759c2328e168eda9f175fc062b0d2569a949965481f73359efeaa9"},
			errContext: "(errno 31)",
		},
		{
			name:       "ifa_bad_burn_zero",
			digest:     "4fe8ca84d1d8846d2a6c5793de159d12cfe887e766dff255e264486fcc1a0db3",
			kinds:      []uint64{8000, 8015, 8010},
			ops:        []string{inflationOp, rightsOp, "9cd9914351611380dd583ec79c286bdaacfbb9a3a8346b09644d79c6dc3f4537"},
			errContext: "(errno 40)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := fixture(t, "rc3/"+tc.name+".rgb", tc.digest)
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
