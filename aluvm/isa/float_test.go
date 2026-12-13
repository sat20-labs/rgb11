package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestFloatArithmeticRejectsUnimplementedLayout(t *testing.T) {
	regs := reg.NewCoreRegs()
	for _, kind := range []reg.RegF{reg.F16B, reg.F16, reg.F80, reg.F128, reg.F256, reg.F512} {
		if regs.SetN(reg.RegAFRF, uint8(kind), 0, make([]byte, kind.Bytes())) {
			t.Fatalf("unimplemented float layout %d stored a value", kind)
		}
		op := ArithmeticOp{Op: INSTR_ADD, Float: true, Reg: uint8(kind)}
		if got := op.Exec(regs); got.Kind != ExecStepFail {
			t.Fatalf("unimplemented float layout %d gave %v", kind, got.Kind)
		}
	}
}

func TestFloatCompareMoveSignWire(t *testing.T) {
	// Wire bytes from the locked Rust assembler for F32/F64 programs.
	type encodable interface{ Encode(*library.Cursor) error }
	for _, tc := range []struct {
		op   encodable
		wire []byte
	}{
		{CmpOp{Op: INSTR_LGT, SubOp: 2, Flag: 1, Reg: uint8(reg.F32), Index1: 1, Index2: 2}, []byte{0x18, 0x0e, 0x42}},
		{CmpOp{Op: INSTR_CMP, SubOp: 2, Flag: 0, Reg: uint8(reg.F32), Index1: 1, Index2: 2}, []byte{0x19, 0x0a, 0x42}},
		{MoveOp{Op: INSTR_MOV, SubOp: SwpF, SrcReg: uint8(reg.F64), SrcIndex: 1, DstReg: uint8(reg.F64), DstIndex: 2}, []byte{0x10, 0x0d, 0x62}},
		{ArithmeticOp{Op: INSTR_NEG, Reg: 8 + uint8(reg.F32), Dst: 1}, []byte{0x25, 0x1a}},
		{ArithmeticOp{Op: INSTR_ABS, Reg: 8 + uint8(reg.F64), Dst: 1}, []byte{0x26, 0x1b}},
	} {
		code := make([]byte, len(tc.wire))
		w, _ := library.CursorWith(code, nil, nil)
		if err := tc.op.Encode(w); err != nil || !bytes.Equal(code, tc.wire) || !w.IsEof() {
			t.Fatalf("%+v encoded %x, want %x: %v", tc.op, code, tc.wire, err)
		}
	}
}

func TestFloatCompareMoveSignRejectUnimplementedLayout(t *testing.T) {
	regs := reg.NewCoreRegs()
	type executable interface{ Exec(*reg.CoreRegs) ExecStep }
	for _, kind := range []reg.RegF{reg.F16B, reg.F16, reg.F80, reg.F128, reg.F256, reg.F512} {
		for _, op := range []executable{
			CmpOp{Op: INSTR_LGT, SubOp: 2, Reg: uint8(kind)},
			CmpOp{Op: INSTR_CMP, SubOp: 2, Reg: uint8(kind)},
			MoveOp{Op: INSTR_MOV, SubOp: MovF, SrcReg: uint8(kind), DstReg: uint8(kind)},
			ArithmeticOp{Op: INSTR_NEG, Reg: 8 + uint8(kind)},
			ArithmeticOp{Op: INSTR_ABS, Reg: 8 + uint8(kind)},
		} {
			if got := op.Exec(regs); got.Kind != ExecStepFail {
				t.Fatalf("%+v accepted unimplemented float layout %d", op, kind)
			}
		}
	}
}
