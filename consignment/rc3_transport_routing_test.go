package consignment_test

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/issuance"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/seals"
)

// The official rc.3 Contract::load_file accepts these same public builder inputs.
func TestRC3BinaryConsignmentMagicBeforeArmorMarker(t *testing.T) {
	const marker = "-----BEGIN RGB CONSIGNMENT-----"
	seed := [32]byte{1}
	seal, err := seals.NewGraphBlindSeal(seed[:], 0, 123)
	if err != nil {
		t.Fatal(err)
	}
	text := "Example header: " + marker
	for _, tc := range []struct{ name, details, terms string }{
		{name: "details", details: text}, {name: "terms", terms: text},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asset, err := issuance.Issue(issuance.Spec{
				Kind: schemas.NIA, Network: issuance.BitcoinRegtest, Ticker: "NIA", Name: "NIA normal asset",
				Timestamp: 1733400000, Details: tc.details, Terms: tc.terms,
				Allocations: []issuance.Allocation{{Seal: seal, Amount: 100}},
			})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := consignment.EncodeFile(asset.Container)
			if err != nil || !bytes.HasPrefix(raw, []byte("RGB\x00CON")) || !bytes.Contains(raw, []byte(marker)) {
				t.Fatalf("builder did not preserve the text in a standard envelope: %v", err)
			}
			for _, decoder := range []struct {
				name   string
				decode func([]byte) (*consignment.Container, error)
			}{
				{"file", consignment.DecodeFile}, {"auto", consignment.Decode},
				{"auto_with_resolver", func(raw []byte) (*consignment.Container, error) {
					return consignment.DecodeWithResolver(raw, nil)
				}},
			} {
				t.Run(decoder.name, func(t *testing.T) {
					got, err := decoder.decode(raw)
					if err != nil {
						t.Fatal(err)
					}
					if got.ContractID != asset.ContractID || got.SchemaID != asset.SchemaID ||
						got.Armor.ID != asset.Container.Armor.ID || !got.GenesisValid || got.ConsensusValid {
						t.Fatal("file dispatch changed the contract identity or validation state")
					}
					encoded, err := consignment.EncodeFile(got)
					if err != nil || !bytes.Equal(encoded, raw) {
						t.Fatalf("binary round trip changed: %v", err)
					}
				})
			}
		})
	}
}

// The fixed Rust 1.0.7 renderer and reader were exercised on this identical NIA fixture.
func TestRC3ArmorOptionalChecksumKeepsContentID(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc2/nia-example.rgba")
	if err != nil {
		t.Fatal(err)
	}
	canonical := string(raw)
	base, err := consignment.DecodeArmor(canonical)
	if err != nil {
		t.Fatal(err)
	}
	line := "Check-SHA256: " + base.Armor.Headers["Check-SHA256"] + "\n"
	without := strings.Replace(canonical, line, "", 1)
	if without == canonical {
		t.Fatal("canonical fixture does not have a checksum")
	}
	right, err := consignment.DecodeArmor(without)
	if err != nil {
		t.Fatal(err)
	}
	if right.Armor.ID != base.Armor.ID || right.ContractID != base.ContractID ||
		right.Armor.SHA256 != base.Armor.SHA256 || !right.GenesisValid || right.ConsensusValid {
		t.Fatal("optional transport checksum changed content identity or validation state")
	}
	if encoded, err := consignment.EncodeArmor(right.Value); err != nil || encoded != canonical {
		t.Fatalf("canonical writer changed after reading without a checksum: %v", err)
	}
	wrong := strings.Replace(canonical, line, "Check-SHA256: "+strings.Repeat("0", 64)+"\n", 1)
	if _, err := consignment.DecodeArmor(wrong); !errors.Is(err, consignment.ErrArmorChecksum) {
		t.Fatalf("present wrong checksum: %v", err)
	}
	other, err := os.ReadFile("../testvectors/rc2/bfa-example.rgba")
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := consignment.ParseArmor(string(other))
	if err != nil || otherID.ID == base.Armor.ID {
		t.Fatalf("bad test ID: %v", err)
	}
	wrongID := strings.Replace(without, "Id: "+base.Armor.ID, "Id: "+otherID.ID, 1)
	if _, err := consignment.DecodeArmor(wrongID); !errors.Is(err, consignment.ErrConsignmentID) {
		t.Fatalf("body/ID mismatch must still reject: %v", err)
	}

	// Binary file magic always decides the framing, even if valid armor follows.
	for _, magic := range []string{"RGB\x00BAD", "RGB\x00VCO", "RGB\x00VTF"} {
		if _, err := consignment.Decode([]byte(magic + "\n" + canonical)); !errors.Is(err, consignment.ErrFileMagic) {
			t.Fatalf("unrecognized %q fell back to armor: %v", magic, err)
		}
	}
	for _, magic := range []string{"RGB\x00CON", "RGB\x00TFR"} {
		if _, err := consignment.Decode([]byte(magic + "\n" + canonical)); !errors.Is(err, consignment.ErrContainerVersion) {
			t.Fatalf("invalid binary %q fell back to armor: %v", magic, err)
		}
	}
	if _, err := consignment.Decode([]byte("consignment attached below\n" + without)); err != nil {
		t.Fatalf("ordinary textual preamble no longer accepted: %v", err)
	}
}
