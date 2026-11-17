package strict_types_test

import (
	"bytes"
	"os"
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

func TestRC1StrictRoundTrip(t *testing.T) {
	registry, err := strict_types.RC1Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, vector := range []struct{ path, typeName string }{
		{"../testvectors/rc1/nia-example.rgba", "Consignmentfalse"},
		{"../testvectors/rc1/armored_transfer.txt", "Consignmenttrue"},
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
