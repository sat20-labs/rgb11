package schemas_test

import (
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/schemas"
)

func TestExtractOfficialNIAMetadata(t *testing.T) {
	armored, err := os.ReadFile("../testvectors/rc11/nia-example.rgba")
	if err != nil {
		t.Fatal(err)
	}
	container, err := consignment.DecodeArmor(string(armored))
	if err != nil {
		t.Fatal(err)
	}
	schema, types := container.SchemaValues()
	genesis, _ := container.Value.Field("genesis")
	metadata, err := schemas.ExtractGenesisAssetMetadata(schema, types, genesis)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Ticker == "" || metadata.DisplayName == "" || metadata.Precision > 18 ||
		metadata.IssuedSupply != 100_000 || metadata.MaxSupply != 100_000 {
		t.Fatalf("unexpected metadata: %+v", metadata)
	}
}

func TestExtractEveryOfficialWalletSchemaMetadata(t *testing.T) {
	for _, fixture := range []string{
		"nia-example.rgba",
		"ifa-example.rgba",
		"cfa-example.rgba",
		"uda-example.rgba",
	} {
		t.Run(fixture, func(t *testing.T) {
			armored, err := os.ReadFile("../testvectors/rc4/" + fixture)
			if err != nil {
				t.Fatal(err)
			}
			container, err := consignment.DecodeArmor(string(armored))
			if err != nil {
				t.Fatal(err)
			}
			schema, types := container.SchemaValues()
			genesis, _ := container.Value.Field("genesis")
			metadata, err := schemas.ExtractGenesisAssetMetadata(schema, types, genesis)
			if err != nil {
				t.Fatal(err)
			}
			if metadata.DisplayName == "" || metadata.Precision > 18 {
				t.Fatalf("unexpected metadata: %+v", metadata)
			}
		})
	}
}

func TestRC4OptionalTicker(t *testing.T) {
	for _, kind := range []string{"ifa", "pfa", "bfa"} {
		for _, tc := range []struct{ suffix, ticker string }{{"example", "₮EST"}, {"no-ticker", ""}} {
			t.Run(kind+"-"+tc.suffix, func(t *testing.T) {
				raw, err := os.ReadFile("../testvectors/rc4/" + kind + "-" + tc.suffix + ".rgba")
				if err != nil {
					t.Fatal(err)
				}
				c, err := consignment.DecodeArmor(string(raw))
				if err != nil {
					t.Fatal(err)
				}
				s, types := c.SchemaValues()
				g, _ := c.Value.Field("genesis")
				m, err := schemas.ExtractGenesisAssetMetadata(s, types, g)
				if err != nil || m.Ticker != tc.ticker || m.DisplayName != "Test asset" || m.Precision != 8 {
					t.Fatalf("metadata=%+v, err=%v", m, err)
				}
				encoded, err := consignment.EncodeArmor(c.Value)
				if err != nil || encoded != string(raw) {
					t.Fatalf("armor round trip: %v", err)
				}
			})
		}
	}
}
