package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestMoveAndCopyRegister(t *testing.T) {
	original := []byte{0x34, 0x12}
	registers := reg.NewCoreRegs()
	registers.SetN(reg.RegAFRA, uint8(reg.A16), 1, original)
	move := MoveOp{Op: INSTR_MOV, SubOp: MovA, SrcReg: uint8(reg.A16), SrcIndex: 1,
		DstReg: uint8(reg.A16), DstIndex: 2}
	code := make([]byte, 3)
	w, _ := library.CursorWith(code, nil, nil)
	if err := move.Encode(w); err != nil || !bytes.Equal(code, []byte{INSTR_MOV, 8, 34}) {
		t.Fatalf("move bytecode: %x: %v", code, err)
	}
	r, _ := library.CursorWith(code, nil, nil)
	decoded, err := DecodeMoveOp(r)
	if err != nil || decoded != move {
		t.Fatalf("move decode: %+v: %v", decoded, err)
	}
	if decoded.Exec(registers).Kind != ExecStepNext ||
		registers.GetN(reg.RegAFRA, uint8(reg.A16), 1) != nil ||
		!bytes.Equal(registers.GetN(reg.RegAFRA, uint8(reg.A16), 2), original) {
		t.Fatal("move did not clear source or preserve value")
	}
	copyToSmall := MoveOp{Op: INSTR_CPA, SrcReg: uint8(reg.A16), SrcIndex: 2,
		DstReg: uint8(reg.A8), DstIndex: 3}
	if copyToSmall.Exec(registers).Kind != ExecStepNext || registers.St0 ||
		!bytes.Equal(registers.GetN(reg.RegAFRA, uint8(reg.A8), 3), []byte{0x34}) {
		t.Fatal("copy did not write the narrowed value and clear st0")
	}
}
