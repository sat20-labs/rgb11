package isa

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
)

func TestSecp256k1OpEncoding(t *testing.T) {
	for _, tc := range []struct {
		name string
		op   Secp256k1Op
		wire []byte
	}{
		{"gen", Secp256k1Op{Op: INSTR_SECP_GEN, Src: 31, Dst: 7}, []byte{0x88, 0xff}},
		{"mul-r", Secp256k1Op{Op: INSTR_SECP_MUL, Scalar: 14, Src: 1, Dst: 31}, []byte{0x89, 0x5c, 0xf8}},
		{"mul-a", Secp256k1Op{Op: INSTR_SECP_MUL, ScalarInA: true, Scalar: 13, Src: 1, Dst: 2}, []byte{0x89, 0x5b, 0x10}},
		{"add", Secp256k1Op{Op: INSTR_SECP_ADD, Src: 1, Dst: 2}, []byte{0x8a, 0x41}},
		{"neg", Secp256k1Op{Op: INSTR_SECP_NEG, Src: 1, Dst: 1}, []byte{0x8b, 0x21}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code := make([]byte, len(tc.wire))
			w, _ := library.CursorWith(code, nil, nil)
			if err := tc.op.Encode(w); err != nil || !bytes.Equal(code, tc.wire) || !w.IsEof() {
				t.Fatalf("encoded %x, want %x: %v", code, tc.wire, err)
			}
			r, _ := library.CursorWith(tc.wire, nil, nil)
			if op, err := DecodeSecp256k1Op(r); err != nil || op != tc.op || !r.IsEof() {
				t.Fatalf("decoded %+v, want %+v: %v", op, tc.op, err)
			}
			truncated, _ := library.CursorWith(tc.wire[:len(tc.wire)-1], nil, nil)
			if _, err := DecodeSecp256k1Op(truncated); !errors.Is(err, library.ErrCodeEof) {
				t.Fatalf("truncated instruction error = %v", err)
			}
		})
	}
}

func TestSecp256k1OpEncodeRejectsOutOfRangeRegisters(t *testing.T) {
	for _, op := range []Secp256k1Op{
		{Op: INSTR_SECP_GEN, Src: 32},
		{Op: INSTR_SECP_NEG, Dst: 8},
		{Op: INSTR_SECP_MUL, Scalar: 32},
		{Op: INSTR_SECP_MUL, Dst: 32},
	} {
		code := make([]byte, 3)
		w, _ := library.CursorWith(code, nil, nil)
		if err := op.Encode(w); !errors.Is(err, library.ErrBitWidth) || w.Pos() != 0 {
			t.Fatalf("out-of-range %+v: wrote %x, err %v", op, code, err)
		}
	}
}
