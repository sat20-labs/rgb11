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

func TestRC3IFAMissingMetadata(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc3/ifa_missing_metadata.rgb")
	if err != nil {
		t.Fatal(err)
	}
	const digest = "38364912b14983bf6cf4e3b3319c53872f941ce209d1690146c7c4379fc91a3a"
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
		t.Fatalf("fixture SHA256 = %s, want %s", got, digest)
	}
	transfer, err := DecodeFile(raw)
	if err != nil {
		t.Fatalf("fixed official transfer must decode: %v", err)
	}
	if !transfer.StructuralValid || !transfer.GenesisValid || transfer.GenesisReport.Kind != schemas.IFA {
		t.Fatal("expected valid wire encoding and IFA genesis")
	}
	if encoded, err := EncodeFile(transfer); err != nil || !bytes.Equal(encoded, raw) {
		t.Fatalf("binary round trip: %v", err)
	}
	pending, err := transfer.ValidateDeterministic()
	if pending != nil || transfer.ConsensusValid {
		t.Fatal("invalid transition must not produce pending validation or a finalized result")
	}
	if !errors.Is(err, schemas.ErrSchemaConformance) || errors.Is(err, schemas.ErrSchemaScript) ||
		!strings.Contains(err.Error(), "metadata") || !strings.Contains(err.Error(), "1000") {
		t.Fatalf("expected schema conformance error for missing metadata 1000, got %v", err)
	}
}
