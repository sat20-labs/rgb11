package strict_encoding

import (
	"bytes"
	"errors"
	"testing"
)

func TestRC1LengthAllocation(t *testing.T) {
	for _, n := range []uint64{0, 1, 4096, 1 << 40} {
		got, err := NewDecoder(bytes.NewReader(nil)).Raw(n)
		if n == 0 {
			if err != nil || len(got) != 0 {
				t.Fatal(got, err)
			}
			continue
		}
		if !errors.Is(err, ErrUnexpectedEOF) {
			t.Fatalf("length=%d: %v", n, err)
		}
	}
	want := bytes.Repeat([]byte{7}, 9000)
	got, err := NewDecoder(bytes.NewReader(want)).Raw(uint64(len(want)))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("raw round-trip failed", err)
	}
}
