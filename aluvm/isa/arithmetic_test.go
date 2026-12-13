package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
)

func TestArithmeticBytecode(t *testing.T) {
	for _, tc := range []struct {
		op   ArithmeticOp
		wire []byte
	}{
		{ArithmeticOp{Op: INSTR_ADD, Flags: 1, Src: 1, Dst: 2}, []byte{32, 10, 2}},
		{ArithmeticOp{Op: INSTR_STP, Dst: 3, Step: -2}, []byte{36, 24, 254}},
		{ArithmeticOp{Op: INSTR_NEG, Dst: 3}, []byte{37, 48}},
		{ArithmeticOp{Op: INSTR_ABS, Dst: 3}, []byte{38, 48}},
		{ArithmeticOp{Op: INSTR_REM, Src: 1, Reg2: 1, Dst: 2}, []byte{39, 8, 17}},
	} {
		encoded := make([]byte, len(tc.wire))
		w, _ := library.CursorWith(encoded, nil, nil)
		if err := tc.op.Encode(w); err != nil || !bytes.Equal(encoded, tc.wire) {
			t.Fatalf("opcode %d encoded %x, want %x (%v)", tc.op.Op, encoded, tc.wire, err)
		}
		r, _ := library.CursorWith(tc.wire, nil, nil)
		if op, err := DecodeArithmeticOp(r); err != nil || op != tc.op || !r.IsEof() {
			t.Fatalf("opcode %d decoded %+v (%v)", tc.op.Op, op, err)
		}
	}
}
