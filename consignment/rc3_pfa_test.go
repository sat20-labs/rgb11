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

func TestRC4PFAAnchoredTransfer(t *testing.T) {
	// All three fixtures use the same RGB state and Bitcoin anchor.
	// See testvectors/rc4/README.md for the independent Rust verdicts.
	const (
		contractID = "rgb:ja4xr20O-nHsxRIP-YrMI6vl-hK6ewrt-CdtOUxT-x3QHoRY"
		opID       = "517140a899372afaff86537a0f35f5fd9cad18cda08ee11b0c0485c564cf4c01"
		bundleID   = "6e3be79d63a48a2094faa93f35900ab5dc9cb8efffefa456e49adcf2e8d365f2"
		witnessID  = "b76fa68774564f1d29bb29d90633cd02966745982ab3bd2c63c0021ee2ab4214"
	)
	for _, tc := range []struct {
		name, digest string
		valid        bool
	}{
		{"pfa_signed", "dc00eef151c41de2ab06c973d5a99e6dd96b36acb1177fb196e9d7a6933ad86c", true},
		{"pfa_missing", "1e6f86519d4681586dc0866f52c406cb36d5d05e54adad271d3cb8ebfb008d5c", false},
		{"pfa_wrong_opid", "902c8b49611867de2ef5ed50fc5144da111adf7e2873a78c69d1941b74930b03", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile("../testvectors/rc4/" + tc.name + ".rgb")
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != tc.digest {
				t.Fatalf("fixture SHA256 %s != %s", got, tc.digest)
			}
			transfer, err := DecodeFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !transfer.StructuralValid || !transfer.GenesisValid ||
				transfer.GenesisReport.Kind != schemas.PFA || transfer.ContractID != contractID {
				t.Fatal("expected structurally valid PFA transfer and the fixed genesis")
			}
			if encoded, err := EncodeFile(transfer); err != nil || !bytes.Equal(encoded, raw) {
				t.Fatalf("binary round trip: %v", err)
			}
			bundles, _ := transfer.Value.Field("bundles")
			items := bundles.Unwrap().Items
			if len(items) != 1 {
				t.Fatalf("expected one anchored bundle, got %d", len(items))
			}
			bundleValue, _ := items[0].Unwrap().Field("bundle")
			bundle, err := operations.CommitBundle(bundleValue)
			if err != nil || len(bundle.Transitions) != 1 || fmt.Sprintf("%x", bundle.BundleID) != bundleID {
				t.Fatalf("unexpected bundle %x: %v", bundle.BundleID, err)
			}
			op, err := operations.CommitTransition(bundle.Transitions[0])
			if err != nil || fmt.Sprintf("%x", op.OperationID) != opID {
				t.Fatalf("unexpected operation ID %x: %v", op.OperationID, err)
			}
			txValue, _ := items[0].Unwrap().Field("tx")
			tx, err := txFromStrictValue(txValue)
			if err != nil {
				t.Fatal(err)
			}
			if got := tx.TxHash().String(); got != witnessID {
				t.Fatalf("unexpected witness txid %s", got)
			}

			pending, err := transfer.ValidateDeterministic()
			if transfer.ConsensusValid {
				t.Fatal("offline validation must not mark a transfer as consensus-finalized")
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
			witnesses := pending.Witnesses()
			if len(witnesses) != 1 || chainhash.Hash(witnesses[0]).String() != witnessID ||
				len(pending.Claims()) != 0 {
				t.Fatal("expected only the fixed witness to remain unresolved")
			}
		})
	}
}
