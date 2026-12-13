package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestCnvFloatBytecode(t *testing.T) {
	for _, tc := range []struct {
		src, dst reg.RegF
		wire     []byte
	}{
		// Bytecode from the pinned official assembler.
		{reg.F32, reg.F64, []byte{0x13, 0x0a, 0x13}},
		{reg.F64, reg.F32, []byte{0x13, 0x0b, 0x12}},
	} {
		op := MoveOp{Op: INSTR_CNF, SrcReg: uint8(tc.src), SrcIndex: 1, DstReg: uint8(tc.dst), DstIndex: 2}
		code := make([]byte, len(tc.wire))
		w, _ := library.CursorWith(code, nil, nil)
		if err := op.Encode(w); err != nil || !bytes.Equal(code, tc.wire) || !w.IsEof() {
			t.Fatalf("%+v encoded %x, want %x: %v", op, code, tc.wire, err)
		}
		r, _ := library.CursorWith(tc.wire, nil, nil)
		if decoded, err := DecodeMoveOp(r); err != nil || decoded != op || !r.IsEof() {
			t.Fatalf("decoded %+v, want %+v: %v", decoded, op, err)
		}
	}
}

func TestCnvFloatRejectsCrossWidthInfiniteValue(t *testing.T) {
	for _, tc := range []struct {
		src, dst  reg.RegF
		source    []byte
		oldTarget []byte
	}{
		{reg.F32, reg.F64, []byte{0, 0, 0x80, 0x7f}, []byte{0, 0, 0, 0, 0, 0, 0xf0, 0x3f}},
		{reg.F64, reg.F32, []byte{0, 0, 0, 0, 0, 0, 0xf0, 0xff}, []byte{0, 0, 0x80, 0x3f}},
	} {
		regs := reg.NewCoreRegs()
		src, dst := uint8(tc.src), uint8(tc.dst)
		regs.SetN(reg.RegAFRF, src, 1, tc.source)
		regs.SetN(reg.RegAFRF, dst, 2, tc.oldTarget)
		op := MoveOp{Op: INSTR_CNF, SrcReg: src, SrcIndex: 1, DstReg: dst, DstIndex: 2}
		if step := op.Exec(regs); step.Kind != ExecStepFail {
			t.Fatalf("cross-width infinite value returned %v, want fail", step.Kind)
		}
		if got := regs.GetN(reg.RegAFRF, dst, 2); !bytes.Equal(got, tc.oldTarget) {
			t.Fatalf("unsupported conversion changed destination to %x", got)
		}
	}
}

func TestCnvFloatRejectsUnimplementedRegisterWidths(t *testing.T) {
	regs := reg.NewCoreRegs()
	for _, kind := range []reg.RegF{reg.F16B, reg.F16, reg.F80, reg.F128, reg.F256, reg.F512} {
		for _, pair := range [][2]reg.RegF{{reg.F32, kind}, {kind, reg.F64}} {
			op := MoveOp{Op: INSTR_CNF, SrcReg: uint8(pair[0]), SrcIndex: 1, DstReg: uint8(pair[1]), DstIndex: 2}
			if step := op.Exec(regs); step.Kind != ExecStepFail {
				t.Fatalf("%+v accepted unimplemented float layout %d", op, kind)
			}
		}
	}
}
