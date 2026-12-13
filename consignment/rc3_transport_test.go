package consignment

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/schemas"
)

// Fixtures are unchanged from rgb-api 228058e8ecb60b708626837518211bb166715701,
// cli/tests/fixtures. This checks format only; upstream's CLI tests exercise
// the resolver policy separately.
func TestRC3OfficialCLITransport(t *testing.T) {
	load := func(name, digest string) []byte {
		t.Helper()
		raw, err := os.ReadFile("../testvectors/rc3/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
			t.Fatalf("%s: official fixture changed", name)
		}
		return raw
	}
	def, err := schemas.DecodeDefinitionFile(load("NonInflatableAsset.rgb", "bd2c21d76ba225095b8f3e1ee8785a540a6d9cace77977439c7fbef00dee21e4"))
	if err != nil {
		t.Fatal(err)
	}
	raw := load("nia_transfer.rgb", "188e4f5b88fa1fb0a4b11da5de9a255f5f60585b748221a66ed838fa870f5792")
	consignment, err := DecodeFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	if consignment.SchemaID != def.SchemaID || !consignment.StructuralValid || consignment.ConsensusValid {
		t.Fatal("unexpected schema or validation state")
	}
	pending, err := consignment.ValidateDeterministic()
	if err != nil {
		t.Fatalf("official embedded witness must validate offline: %v", err)
	}
	if len(pending.Witnesses()) == 0 || consignment.ConsensusValid {
		t.Fatal("offline validation must retain, not resolve, witness obligations")
	}
	roundTrip, err := EncodeFile(consignment)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, roundTrip) {
		t.Fatal("round trip changed the original official transfer bytes")
	}
}
