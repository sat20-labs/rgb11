package consignment

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sat20-labs/rgb11/strict_types"
)

func TestRC3OperationFastForwardVersion(t *testing.T) {
	read := func(t *testing.T, path string) []byte {
		t.Helper()
		raw, err := os.ReadFile("../testvectors/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	knownTransition := func(value *strict_types.Value) *strict_types.Value {
		bundles := unwrapPointer(fieldPointer(value, "bundles"))
		bundle := fieldPointer(&bundles.Items[0], "bundle")
		known := unwrapPointer(fieldPointer(bundle, "knownTransitions"))
		return fieldPointer(&known.Items[0], "transition")
	}
	set := func(t *testing.T, value *strict_types.Value, ffv uint64) {
		t.Helper()
		v := unwrapPointer(fieldPointer(value, "ffv"))
		if v == nil || v.Unsigned == nil || *v.Unsigned != 0 {
			t.Fatal("test base does not have an explicit zero FFV")
		}
		*v.Unsigned = ffv
		v.Raw = nil // Re-encode the typed number, not its cached little-endian bytes.
	}
	withHeader := func(magic, raw []byte) []byte {
		return append(bytes.Clone(magic), raw...)
	}
	encode := func(t *testing.T, value strict_types.Value, typ string) (strict_types.Value, []byte) {
		t.Helper()
		registry, err := valueRegistry(value)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := registry.Encode("RGBStd", typ, value)
		if err != nil {
			t.Fatal(err)
		}
		value, err = registry.Decode("RGBStd", typ, raw)
		if err != nil {
			t.Fatal(err)
		}
		return value, raw
	}
	versionError := func(t *testing.T, err error, kind string, n uint64) {
		t.Helper()
		if !errors.Is(err, ErrContainerVersion) ||
			!strings.Contains(err.Error(), fmt.Sprintf("%s fast-forward version %d", kind, n)) {
			t.Fatalf("want %s FFV=%d rejection, got %v", kind, n, err)
		}
	}
	for _, tc := range []struct {
		file, typ, kind string
		ffv             uint64
	}{
		{"rc2/nia-example.rgb", "Consignmentfalse", "genesis", 1},
		{"rc3/nia_transfer.rgb", "Consignmenttrue", "transition", 0x0100},
	} {
		t.Run("V1_"+tc.kind, func(t *testing.T) {
			raw := read(t, tc.file)
			base, err := DecodeFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			if saved, err := EncodeFile(base); err != nil || !bytes.Equal(raw, saved) {
				t.Fatalf("canonical binary changed: %v", err)
			}
			value := base.Value.Clone()
			op := fieldPointer(&value, "genesis")
			if tc.kind == "transition" {
				op = knownTransition(&value)
			}
			set(t, op, tc.ffv)
			changed, body := encode(t, value, tc.typ)
			bin := withHeader(raw[:7], body)
			armor, err := EncodeArmor(changed)
			if err != nil {
				t.Fatal(err)
			}
			// The generic decoder and canonical writer accept the tuple encoding.
			// The RGB consignment reader rejects the unsupported operation version,
			// including a correct transport checksum and content ID.
			_, err = DecodeFile(bin)
			versionError(t, err, tc.kind, tc.ffv)
			_, err = DecodeArmor(armor)
			versionError(t, err, tc.kind, tc.ffv)
		})
	}

	t.Run("unknown_envelope_version", func(t *testing.T) {
		raw := read(t, "rc2/nia-example.rgb")
		raw[7] = 2
		_, err := DecodeFile(raw)
		if !errors.Is(err, ErrContainerVersion) || strings.Contains(err.Error(), "fast-forward") {
			t.Fatalf("wrong envelope version error: %v", err)
		}
	})
	t.Run("V0_transition_before_txid_resolver", func(t *testing.T) {
		const typ = "Consignmenttrue"
		legacy := decodeOfficialValue(t, "../testvectors/rc11/nia-transfer.rgba", typ)
		bundles := unwrapPointer(fieldPointer(&legacy, "bundles"))
		if len(bundles.Items) != 1 {
			t.Fatal("expected one official legacy witness")
		}
		witness := unwrapPointer(fieldPointer(&bundles.Items[0], "pubWitness"))
		if witness.Kind != strict_types.ValueUnion || witness.Name != "tx" || witness.Inner == nil {
			t.Fatal("expected an embedded legacy transaction")
		}
		tx, err := txFromStrictValue(witness.Inner.Unwrap())
		if err != nil {
			t.Fatal(err)
		}
		want := hashArray(tx.TxHash())
		buf := new(bytes.Buffer)
		if err := tx.Serialize(buf); err != nil {
			t.Fatal(err)
		}
		registry, err := valueRegistry(legacy)
		if err != nil {
			t.Fatal(err)
		}
		*witness, err = registry.Decode("RGBStd", "PubWitness", append([]byte{0}, want[:]...))
		if err != nil {
			t.Fatal(err)
		}
		legacy, _ = encode(t, legacy, typ)
		resolver := &operationVersionResolver{txid: want, raw: buf.Bytes()}
		valid, err := UpgradeV0(legacy, resolver)
		golden := read(t, "rc2/legacy/nia-transfer-converted.rgb")
		if err != nil || resolver.lookups != 1 || !bytes.Equal(valid.Encoded, golden[7:]) {
			t.Fatalf("supported v0 resolver conversion changed: calls=%d, err=%v", resolver.lookups, err)
		}
		set(t, knownTransition(&legacy), 1)
		legacy, raw := encode(t, legacy, typ)
		armor, err := EncodeArmor(legacy)
		if err != nil {
			t.Fatal(err)
		}
		for _, api := range []struct {
			name string
			load func(*operationVersionResolver) error
		}{
			{"binary", func(r *operationVersionResolver) error {
				_, err := DecodeWithResolver(withHeader(transferFileMagic, raw), r)
				return err
			}},
			{"armor", func(r *operationVersionResolver) error {
				_, err := DecodeWithResolver([]byte(armor), r)
				return err
			}},
			{"direct_upgrade", func(r *operationVersionResolver) error {
				_, err := UpgradeV0(legacy, r)
				return err
			}},
		} {
			t.Run(api.name, func(t *testing.T) {
				r := &operationVersionResolver{txid: want, raw: buf.Bytes()}
				err := api.load(r)
				if r.lookups != 0 {
					t.Errorf("unsupported operation reached the v0 resolver: %d lookups", r.lookups)
				}
				versionError(t, err, "transition", 1)
			})
		}
	})
}

type operationVersionResolver struct {
	txid    [32]byte
	raw     []byte
	lookups int
}

func (r *operationVersionResolver) ResolveRGB11Witness(txid [32]byte) (WitnessEvidence, error) {
	r.lookups++
	if txid != r.txid {
		return WitnessEvidence{}, errors.New("wrong captured witness id")
	}
	return WitnessEvidence{RawTx: r.raw, State: WitnessTentative}, nil
}

func (*operationVersionResolver) ResolveRGB11Outpoint(Outpoint) (OutpointEvidence, error) {
	return OutpointEvidence{}, errors.New("legacy transport must not project outpoints")
}
