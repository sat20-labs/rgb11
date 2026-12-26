package consignment

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/schemas"
)

func TestRC4OfficialContracts(t *testing.T) {
	for _, name := range []string{"nia", "ifa", "cfa", "uda", "bfa", "pfa"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile("../testvectors/rc4/" + name + "-example.rgb")
			if err != nil {
				t.Fatal(err)
			}
			c, err := DecodeFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !c.StructuralValid || !c.GenesisValid || c.ConsensusValid || c.Definition == nil {
				t.Fatal("wrong pre-validation state")
			}
			got, err := EncodeFile(c)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, raw) {
				t.Fatal("official strict bytes changed")
			}
			armor, err := os.ReadFile("../testvectors/rc4/" + name + "-example.rgba")
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := DecodeArmor(string(armor))
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Armor.ID != c.Armor.ID || parsed.ContractID != c.ContractID {
				t.Fatal("official armor ID mismatch")
			}
			if encoded, err := EncodeArmor(parsed.Value); err != nil || encoded != string(armor) {
				t.Fatalf("official armor round trip: %v", err)
			}
			// rc.3 used the same six contract examples as rc.2.
			if name == "ifa" || name == "pfa" || name == "bfa" {
				old, err := os.ReadFile("../testvectors/rc2/" + name + "-example.rgba")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = DecodeArmor(string(old)); !errors.Is(err, schemas.ErrUnknownSchema) {
					t.Fatalf("pre-rc.4 schema: %v", err)
				}
			}
		})
	}
}

func TestRC2LegacyAssetIdentity(t *testing.T) {
	for _, name := range []string{"nia", "cfa", "uda"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile("../testvectors/rc11/" + name + "-example.rgba")
			if err != nil {
				t.Fatal(err)
			}
			old, err := ParseArmor(string(raw))
			if err != nil {
				t.Fatal(err)
			}
			c, err := DecodeArmor(string(raw))
			if err != nil {
				t.Fatal(err)
			}
			if c.ContractID != old.Contract || c.SchemaID != old.Schema || c.Armor.Version != 1 {
				t.Fatal("legacy asset identity was changed")
			}
			if c.Armor.ID == old.ID {
				t.Fatal("v0 and v1 consignment commitment unexpectedly identical")
			}

		})
	}
	raw, err := os.ReadFile("../testvectors/rc11/ifa-example.rgba")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeArmor(string(raw)); !errors.Is(err, schemas.ErrUnknownSchema) {
		t.Fatalf("old IFA = %v", err)
	}
}

func TestRC2OfficialLegacyConversion(t *testing.T) {
	for _, name := range []string{"nia", "cfa", "uda", "ifa", "nia-transfer"} {
		t.Run(name, func(t *testing.T) {
			path := name + "-example.rgba"
			typ := "Consignmentfalse"
			if name == "nia-transfer" {
				path = name + ".rgba"
				typ = "Consignmenttrue"
			}
			old := decodeOfficialValue(t, "../testvectors/rc11/"+path, typ)
			converted, e := UpgradeV0(old, nil)
			if e != nil {
				t.Fatal(e)
			}
			golden, e := os.ReadFile("../testvectors/rc2/legacy/" + name + "-converted.rgb")
			if e != nil {
				t.Fatal(e)
			}
			if len(golden) < 7 || !bytes.Equal(converted.Encoded, golden[7:]) {
				t.Fatal("Go conversion differs from official rc1 into_v1 bytes")
			}
			// Conversion is not validation. The old IFA retains its old schema ID and
			// remains rejected rather than receiving an invented compatibility rule.
			if name == "ifa" {
				if _, e = DecodeFile(golden); !errors.Is(e, schemas.ErrUnknownSchema) {
					t.Fatalf("old IFA accepted: %v", e)
				}
			}
		})
	}
}

func TestRC2RejectsRC1V1(t *testing.T) {
	for _, fixture := range []string{"nia-example.rgba", "nia-transfer.rgba"} {
		raw, err := os.ReadFile("../testvectors/rc1/" + fixture)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(raw); err == nil {
			t.Fatalf("rc.1 V1 %s parsed as rc.2", fixture)
		}
	}
}
