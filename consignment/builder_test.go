package consignment

import (
	"bytes"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/strict_types"
)

func TestBuildOfficialTransferConsignment(t *testing.T) {
	contractRaw, err := os.ReadFile("../testvectors/rc11/nia-example.rgba")
	if err != nil {
		t.Fatal(err)
	}
	contract, err := DecodeArmor(string(contractRaw))
	if err != nil {
		t.Fatal(err)
	}
	transferRaw, err := os.ReadFile("../testvectors/rc2/nia-transfer.rgba")
	if err != nil {
		t.Fatal(err)
	}
	transfer, err := DecodeArmor(string(transferRaw))
	if err != nil {
		t.Fatal(err)
	}
	bundles, _ := transfer.Value.Field("bundles")
	witnessBundle := bundles.Unwrap().Items[0]
	built, err := BuildTransfer(contract, witnessBundle, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := strict_types.RC2Registry()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := registry.Encode("RGBStd", "Consignmenttrue", built.Value)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, transfer.Armor.Data) {
		t.Fatal("built transfer differs from official strict payload")
	}
	armored, err := EncodeArmor(built.Value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeArmor(armored); err != nil {
		t.Fatalf("built transfer armor is not self-validating: %v", err)
	}
}
