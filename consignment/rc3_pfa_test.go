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

func TestRC3PFAAnchoredTransfer(t *testing.T) {
	// All three fixtures use the same RGB state and Bitcoin anchor.
	// See testvectors/rc3/pfa_transfer.md for the independent Rust verdicts.
	const (
		contractID = "rgb:91JE~Ezl-jBUniW3-iXginhT-FM9mTGN-~9UtE60-71tZgIY"
		opID       = "0249a1a251be7e79966f04dbb397063567be1ee4ef40a11445b1ba4ceba8c958"
		bundleID   = "fb0ab22c42e6f91d7e156c7eeed9aad0fc9f8c8f6e9e40cc602a5f4d2dccf4d6"
		witnessID  = "d2d7e2a84249aaa802a9076a1059d7fb8236f4d049b423c816dbd74e21aaeae4"
	)
	for _, tc := range []struct {
		name, digest string
		valid        bool
	}{
		{"pfa_signed", "10ce6d459a34462c79023614543e792e577bbbf253dad6c5dea24916ffb238fe", true},
		{"pfa_missing", "5966826a91933b49dfa2db5c06933c077ae7c71902ce44daa743e49f67973e08", false},
		{"pfa_wrong_opid", "9157c91d4f4ac14817a604b62b790c9e77745f288a1ea1c924f71adc92802995", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile("../testvectors/rc3/" + tc.name + ".rgb")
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
