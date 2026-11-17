package operations_test

import (
	"encoding/hex"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

func TestOfficialNIABundleCommitment(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc11/nia-transfer.rgba")
	if err != nil {
		t.Fatal(err)
	}
	armor, err := consignment.ParseArmor(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	// Preserve the old wire commitment independently of automatic V0 upgrade.
	registry, err := strict_types.RC11Registry()
	if err != nil {
		t.Fatal(err)
	}
	value, err := registry.Decode("RGBStd", "Consignmenttrue", armor.Data)
	if err != nil {
		t.Fatal(err)
	}
	bundles, ok := value.Field("bundles")
	if !ok || len(bundles.Items) != 1 {
		t.Fatalf("unexpected bundle count")
	}
	bundle, ok := bundles.Items[0].Field("bundle")
	if !ok {
		t.Fatal("bundle missing")
	}
	report, err := operations.CommitBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(report.BundleID[:]); got != "3696f9eeba53cd9727f604e690c4b7f1b0f2b2be239276b903e6ae385855013e" {
		t.Fatalf("bundle id mismatch: %s", got)
	}
	if len(report.Transitions) != 1 {
		t.Fatalf("unexpected known transition count %d", len(report.Transitions))
	}
}

func TestRC1OfficialBundle(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc1/nia-transfer.rgba")
	if err != nil {
		t.Fatal(err)
	}
	c, err := consignment.DecodeArmor(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	bundles, ok := c.Value.Field("bundles")
	if !ok || len(bundles.Items) != 1 {
		t.Fatal("unexpected official bundle count")
	}
	bundle, ok := bundles.Items[0].Field("bundle")
	if !ok {
		t.Fatal("missing official bundle")
	}
	report, err := operations.CommitBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(report.BundleID[:]) != rc1Vector(t, "nia_bundle_id") {
		t.Fatalf("wrong rc1 bundle ID: %x", report.BundleID)
	}
	if len(report.Transitions) != 1 {
		t.Fatal("unexpected official transition count")
	}
}
