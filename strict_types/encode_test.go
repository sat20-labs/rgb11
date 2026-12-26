package strict_types_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/strict_types"
)

func TestOfficialConsignmentsStrictEncodeRoundTrip(t *testing.T) {
	registry, err := strict_types.RC11Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, vector := range []struct {
		path     string
		typeName string
	}{
		{"../testvectors/rc11/nia-example.rgba", "Consignmentfalse"},
		{"../testvectors/rc11/nia-transfer.rgba", "Consignmenttrue"},
	} {
		raw, err := os.ReadFile(vector.path)
		if err != nil {
			t.Fatal(err)
		}
		armor, err := consignment.ParseArmor(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		// Keep the legacy wire gate independent of the public importer,
		// which now deliberately upgrades V0 into the V1 representation.
		value, err := registry.Decode("RGBStd", vector.typeName, armor.Data)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := registry.Encode("RGBStd", vector.typeName, value)
		if err != nil {
			t.Fatalf("encode %s: %v", vector.path, err)
		}
		if !bytes.Equal(encoded, armor.Data) {
			t.Fatalf("strict round trip mismatch for %s", vector.path)
		}
	}
}

func BenchmarkRC11RegistryDecodeOfficialNIA(b *testing.B) {
	raw, err := os.ReadFile("../testvectors/rc11/nia-example.rgba")
	if err != nil {
		b.Fatal(err)
	}
	armor, err := consignment.ParseArmor(string(raw))
	if err != nil {
		b.Fatal(err)
	}
	registry, err := strict_types.RC11Registry()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := registry.Decode("RGBStd", "Consignmentfalse", armor.Data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRC11RegistryLoad(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := strict_types.RC11Registry(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRC2StrictRoundTrip(t *testing.T) {
	registry, err := strict_types.RC2Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, vector := range []struct{ path, typeName string }{
		{"../testvectors/rc2/nia-example.rgba", "Consignmentfalse"},
		{"../testvectors/rc2/armored_transfer.txt", "Consignmenttrue"},
	} {
		raw, err := os.ReadFile(vector.path)
		if err != nil {
			t.Fatal(err)
		}
		armor, err := consignment.ParseArmor(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		value, err := registry.Decode("RGBStd", vector.typeName, armor.Data)
		if err != nil {
			t.Fatalf("decode %s: %v", vector.path, err)
		}
		encoded, err := registry.Encode("RGBStd", vector.typeName, value)
		if err != nil {
			t.Fatalf("encode %s: %v", vector.path, err)
		}
		if !bytes.Equal(encoded, armor.Data) {
			t.Fatalf("rc1 strict round trip mismatch for %s", vector.path)
		}
	}
}

// rgb-ops/src/stl/stl.rs: unicode_ticker_type_system_bounds.
func TestRC4UnicodeTicker(t *testing.T) {
	r, err := strict_types.RC2Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"A", "₮EST", "ABCDEFGHIJKLMNOP", strings.Repeat("🦀", 16)} {
		raw := append([]byte{byte(len([]rune(text)))}, text...)
		v, err := r.Decode("RGBUnicodeTicker", "UnicodeTicker", raw)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := v.TextValue(); !ok || got != text {
			t.Fatalf("ticker %q != %q", got, text)
		}
		b, err := r.Encode("RGBUnicodeTicker", "UnicodeTicker", v)
		if err != nil || !bytes.Equal(b, raw) {
			t.Fatalf("ticker %q encoded as %x: %v", text, b, err)
		}
	}
	for _, raw := range [][]byte{{0}, []byte("\x11ABCDEFGHIJKLMNOPQ"), {1, 0xf0, 0x9f}, {1, 0xed, 0xa0, 0x80}} {
		if _, err := r.Decode("RGBUnicodeTicker", "UnicodeTicker", raw); err == nil {
			t.Fatalf("accepted invalid ticker %x", raw)
		}
	}
}
