package consignment

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sat20-labs/rgb11/schemas"
)

func TestRC3BFAMissingMetadata(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc3/bfa_missing_metadata.rgb")
	if err != nil {
		t.Fatal(err)
	}
	const digest = "56bb2afb4d173fe98f2bbfdfec944e9777586daebe069a90324f93aa7d895720"
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
		t.Fatalf("fixture SHA256 = %s, want %s", got, digest)
	}
	transfer, err := DecodeFile(raw)
	if err != nil {
		t.Fatalf("fixed Rust-generated transfer must decode: %v", err)
	}
	if !transfer.StructuralValid || !transfer.GenesisValid || transfer.GenesisReport.Kind != schemas.BFA {
		t.Fatal("expected valid wire encoding and BFA genesis")
	}
	if encoded, err := EncodeFile(transfer); err != nil || !bytes.Equal(encoded, raw) {
		t.Fatalf("binary round trip: %v", err)
	}
	pending, err := transfer.ValidateDeterministic()
	if pending != nil || transfer.ConsensusValid {
		t.Fatal("invalid mint must not produce pending witnesses, a bridge claim, or a finalized result")
	}
	if !errors.Is(err, schemas.ErrSchemaConformance) || errors.Is(err, schemas.ErrSchemaScript) ||
		!strings.Contains(err.Error(), "metadata") || !strings.Contains(err.Error(), "1003") {
		t.Fatalf("expected schema conformance error for missing metadata 1003, got %v", err)
	}
}
