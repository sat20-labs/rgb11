package library

import (
	"bytes"
	"errors"
	"testing"
)

// Original cursor.rs read and read_eof vectors, excluding numeric registers.
func TestCursorRead(t *testing.T) {
	for _, tc := range []struct {
		code   []byte
		widths []uint8
		want   []uint32
	}{
		{[]byte{0b01010111, 0b00001001}, []uint8{2, 2, 8}, []uint32{3, 1, 0b10010101}},
		{[]byte{0b01010111, 0b00001001}, []uint8{2, 3, 8}, []uint32{3, 5, 0b01001010}},
		{[]byte{0b01110111, 0b00001111}, []uint8{8, 3, 5}, []uint32{0b01110111, 7, 1}},
		{[]byte{0x77, 0xf0, 0xeb}, []uint8{24}, []uint32{0xebf077}},
	} {
		c, err := CursorWith(tc.code, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i, width := range tc.widths {
			if got, err := c.ReadBits(width); err != nil || got != tc.want[i] {
				t.Fatalf("read %d bits: got %d, %v, want %d", width, got, err, tc.want[i])
			}
		}
	}
	c, _ := CursorWith([]byte{0b01010111}, nil, nil)
	_, _ = c.ReadBits(2)
	_, _ = c.ReadBits(2)
	if _, err := c.ReadU8(); !errors.Is(err, ErrCodeEof) {
		t.Fatalf("read past code: %v", err)
	}
}

func TestCursorReadData(t *testing.T) {
	c, _ := CursorWith([]byte{0, 0, 1, 0}, nil, nil)
	if data, st0, err := c.ReadData(); err != nil || !st0 || len(data) != 0 {
		t.Fatalf("data=%v st0=%v err=%v", data, st0, err)
	}

	code := make([]byte, 8)
	w, _ := CursorWith(code, nil, nil)
	for _, input := range [][]byte{{1, 2, 3}, {2, 3}} {
		if err := w.WriteData(input); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(w.DataSegment(), []byte{1, 2, 3}) {
		t.Fatalf("duplicate data encoded: %x", w.DataSegment())
	}
	r, _ := CursorWith(code, w.DataSegment(), nil)
	for _, want := range [][]byte{{1, 2, 3}, {2, 3}} {
		if got, st0, err := r.ReadData(); err != nil || st0 || !bytes.Equal(got, want) {
			t.Fatalf("read=%x st0=%v err=%v", got, st0, err)
		}
	}
}
