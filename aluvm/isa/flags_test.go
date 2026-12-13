package isa

import "testing"

func TestIntFlagsWireOrder(t *testing.T) {
	for bits, want := range []IntFlags{
		{}, {Signed: true, Wrap: true}, {}, {Signed: true, Wrap: true},
	} {
		if got := IntFlagsFromU2(uint8(bits)); got != want {
			t.Fatalf("decode %d: got %#v, want %#v", bits, got, want)
		}
	}
	for bits, f := range []IntFlags{
		{}, {Signed: true}, {Wrap: true}, {Signed: true, Wrap: true},
	} {
		if got := f.AsU2(); got != uint8(bits) {
			t.Fatalf("encode %#v: got %d, want %d", f, got, bits)
		}
	}
}
