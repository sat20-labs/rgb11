package strict_types

import (
	"bytes"
	"math"
	"testing"

	strict "github.com/sat20-labs/rgb11/strict_encoding"
)

// Valid byte cases from rgb-strict-types 1.0.7
// src/value/decode.rs::reify_u64_length_prefix.
func TestReifyU64LengthPrefix(t *testing.T) {
	u16 := typeRef{Inline: &parsedType{kind: "Primitive", primitive: 2}}
	chars := typeRef{Inline: &parsedType{kind: "Enum", variants: []parsedVariant{
		{name: "h", tag: 'h'}, {name: "i", tag: 'i'},
	}}}
	for _, tt := range []struct {
		name string
		kind string
		refs []typeRef
		data []byte
		want ValueKind
	}{
		{"list", "List", []typeRef{u16}, []byte{2, 0, 0, 0, 0, 0, 0, 0, 1, 0, 2, 0}, ValueList},
		{"set", "Set", []typeRef{u16}, []byte{2, 0, 0, 0, 0, 0, 0, 0, 1, 0, 2, 0}, ValueSet},
		{"map", "Map", []typeRef{u16, u16}, []byte{1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 2, 0}, ValueMap},
		{"ascii", "List", []typeRef{chars}, []byte{2, 0, 0, 0, 0, 0, 0, 0, 'h', 'i'}, ValueString},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := bytes.NewReader(tt.data)
			d := decoder{reader: r, strict: strict.NewStreamReader(r)}
			got, err := d.decodeType(nil, &parsedType{kind: tt.kind, refs: tt.refs, limits: sizing{Max: math.MaxUint64}}, tt.name)
			if err != nil || r.Len() != 0 || got.Kind != tt.want {
				t.Fatalf("decoded kind %v, remaining %d, error %v", got.Kind, r.Len(), err)
			}
			switch got.Kind {
			case ValueList, ValueSet:
				if len(got.Items) != 2 || !equalU16(got.Items[0], 1) || !equalU16(got.Items[1], 2) {
					t.Fatalf("unexpected items: %v", got.Items)
				}
			case ValueMap:
				if len(got.Entries) != 1 || !equalU16(got.Entries[0].Key, 1) || !equalU16(got.Entries[0].Value, 2) {
					t.Fatalf("unexpected entries: %v", got.Entries)
				}
			case ValueString:
				if got.Text != "hi" {
					t.Fatalf("unexpected text: %q", got.Text)
				}
			}
		})
	}
}

func equalU16(value Value, want uint64) bool {
	got, ok := value.Uint64()
	return ok && got == want
}
