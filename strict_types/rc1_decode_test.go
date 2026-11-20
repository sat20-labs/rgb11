package strict_types

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func rc1TypeRegistry(t *testing.T, def any) (*Registry, string) {
	t.Helper()
	id := strings.Repeat("01", 32)
	data, err := json.Marshal(map[string]any{
		"id": strings.Repeat("02", 32), "namedSemIds": map[string]string{"Root": id},
		"library": map[string]any{"name": "Probe", "types": map[string]any{"Root": def}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := r.AddLibrary(data); err != nil {
		t.Fatal(err)
	}
	return r, id
}

func TestRC2SemanticCollectionKeys(t *testing.T) {
	inline := func(v any) any { return map[string]any{"inline": v} }
	primitive := func(p int) any { return inline(map[string]any{"Primitive": p}) }
	limits := map[string]int{"min": 0, "max": 255}
	for _, kind := range []string{"Set", "Map"} {
		for _, key := range []any{
			inline(map[string]any{"Enum": []string{"a:0", "b:1"}}),
			inline(map[string]any{"Tuple": []any{primitive(1)}}),
			primitive(0xc8),
			inline(map[string]any{"List": []any{inline(map[string]any{"List": []any{primitive(1), limits}}), limits}}),
		} {
			args := []any{key, limits}
			if kind == "Map" {
				args = []any{key, primitive(1), limits}
			}
			r, id := rc1TypeRegistry(t, map[string]any{kind: args})
			if _, err := r.DecodeSemantic("Probe", id, []byte{0}); err == nil {
				t.Fatalf("accepted empty %s with unsafe key %v", kind, key)
			}
		}
	}
	// Numeric order is not little-endian byte order (1 precedes 256).
	r, id := rc1TypeRegistry(t, map[string]any{"Map": []any{primitive(2), primitive(1), limits}})
	if _, err := r.DecodeSemantic("Probe", id, []byte{2, 1, 0, 9, 0, 1, 8}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecodeSemantic("Probe", id, []byte{2, 0, 1, 8, 1, 0, 9}); err == nil {
		t.Fatal("accepted descending numeric keys")
	}
}

func TestRC2DecodeDeclaredBounds(t *testing.T) {
	inline := func(v any) any { return map[string]any{"inline": v} }
	for _, def := range []any{
		map[string]any{"List": []any{inline(map[string]any{"Primitive": 0x40}), map[string]int{"min": 1, "max": 3}}},
		map[string]any{"List": []any{inline(map[string]any{"UnicodeChar": nil}), map[string]int{"min": 1, "max": 3}}},
	} {
		r, id := rc1TypeRegistry(t, def)
		for _, raw := range [][]byte{{0}, {4, 'a', 'b', 'c', 'd'}} {
			if _, err := r.DecodeSemantic("Probe", id, raw); err == nil {
				t.Fatalf("accepted out-of-bounds %x", raw)
			}
		}
	}
	// A huge untrusted length with no payload must fail without an eager allocation.
	r, id := rc1TypeRegistry(t, map[string]any{"List": []any{inline(map[string]any{"Primitive": 2}), map[string]uint64{"min": 0, "max": 1 << 40}}})
	if _, err := r.DecodeSemantic("Probe", id, []byte{0, 0, 0, 0, 0, 1, 0, 0}); err == nil {
		t.Fatal("accepted missing payload")
	}
}

func TestRC2InnerTypeClosure(t *testing.T) {
	root := Value{Kind: ValueBytes, Raw: bytes.Repeat([]byte{1}, 32)}
	missing := Value{Kind: ValueBytes, Raw: bytes.Repeat([]byte{2}, 32)}
	zero, one := uint64(0), uint64(1)
	array := Value{Kind: ValueTuple, Items: []Value{missing, {Kind: ValueNumber, Unsigned: &zero}}}
	system := Value{Kind: ValueMap, Entries: []Entry{{Key: root, Value: Value{Kind: ValueUnion, Name: "array", Inner: &array}}}}
	r := NewRegistry()
	if err := r.AddTypeSystem("probe", system); err == nil {
		t.Fatal("accepted absent inner type")
	}
	if _, err := r.library("probe"); err == nil {
		t.Fatal("failed installation published partial library")
	}
	primitive := Value{Kind: ValueTuple, Items: []Value{{Kind: ValueNumber, Unsigned: &one}}}
	system.Entries = append(system.Entries, Entry{Key: missing, Value: Value{Kind: ValueUnion, Name: "primitive", Inner: &primitive}})
	if err := r.AddTypeSystem("probe", system); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DecodeSemantic("probe", hex.EncodeToString(root.Raw), nil); err != nil {
		t.Fatal(err)
	}
}
