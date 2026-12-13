package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestPutOpRegisterAndWire(t *testing.T) {
	op := PutOp{Op: INSTR_PUTA, Reg: uint8(reg.A16), Index: 3, Value: []byte{0x34, 0x12}}
	code := make([]byte, 4)
	w, _ := library.CursorWith(code, nil, nil)
	if err := op.Encode(w); err != nil || !bytes.Equal(code, []byte{INSTR_PUTA, 0x19, 0, 0}) {
		t.Fatalf("encode %x: %v", code, err)
	}
	r, _ := library.CursorWith(code, w.DataSegment(), nil)
	decoded, err := DecodePutOp(r)
	if err != nil || decoded.Op != op.Op || decoded.Reg != op.Reg || decoded.Index != op.Index ||
		!bytes.Equal(decoded.Value, op.Value) {
		t.Fatalf("decode %+v: %v", decoded, err)
	}
	registers := reg.NewCoreRegs()
	step := decoded.Exec(registers)
	if step.Kind != ExecStepNext || !registers.St0 || !bytes.Equal(registers.GetN(reg.RegAFRA, op.Reg, 3), op.Value) {
		t.Fatalf("put %+v", step)
	}
	conditional := PutOp{Op: INSTR_PUTIFA, Reg: op.Reg, Index: 3, Value: []byte{0xff, 0xff}}
	if step := conditional.Exec(registers); step.Kind != ExecStepNext || registers.St0 ||
		!bytes.Equal(registers.GetN(reg.RegAFRA, op.Reg, 3), op.Value) {
		t.Fatalf("put-if overwrote the original number: %+v", step)
	}
	(PutOp{Op: INSTR_CLRA, Reg: op.Reg, Index: 3}).Exec(registers)
	if registers.GetN(reg.RegAFRA, op.Reg, 3) != nil {
		t.Fatal("clear did not remove value")
	}
}
