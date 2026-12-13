package library

import "testing"

func TestLibIdDisplay(t *testing.T) {
	// rgb-aluvm rc.3 src/library/lib.rs::lib_id_display.
	const want = "alu:650XHPmh-WpXWR5R-Uz4B5jX-jeDqcyr-HXpdZxY-aX9gfO4#plasma-tunnel-mama"
	id := LibIdWith("FLOAT", nil, nil, nil)
	if got := id.String(); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	roundTrip, err := ParseLibId(want)
	if err != nil || roundTrip != id {
		t.Fatalf("round trip: %x %v", roundTrip[:], err)
	}
}

func TestIsaSegOrder(t *testing.T) {
	seg, err := ParseIsaSeg("RGB ALU RGB")
	if err != nil || seg.Count() != 2 || seg.String() != "ALU RGB" {
		t.Fatalf("unexpected ISA segment %v: %v", seg, err)
	}
	if _, ok := seg.At(2); ok {
		t.Fatal("index out of range")
	}
}
