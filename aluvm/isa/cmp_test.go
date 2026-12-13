package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestCmpSignedAndStatus(t *testing.T) {
	r := reg.NewCoreRegs()
	r.SetN(reg.RegAFRA, uint8(reg.A8), 1, []byte{0xff})
	r.SetN(reg.RegAFRA, uint8(reg.A8), 2, []byte{1})
	op := CmpOp{Op: INSTR_LGT, SubOp: 1, Flag: uint8(SignFlagSigned), Reg: uint8(reg.A8), Index1: 1, Index2: 2}
	code := make([]byte, 3)
	w, _ := library.CursorWith(code, nil, nil)
	if err := op.Encode(w); err != nil || !bytes.Equal(code, []byte{INSTR_LGT, 13, 2}) {
		t.Fatalf("comparison bytecode %x: %v", code, err)
	}
	reader, _ := library.CursorWith(code, nil, nil)
	got, err := DecodeCmpOp(reader)
	if err != nil || got != op || got.Exec(r).Kind != ExecStepNext || !r.St0 {
		t.Fatalf("signed comparison: %+v %v st0=%v", got, err, r.St0)
	}
	got.Flag = uint8(SignFlagUnsigned)
	if got.Exec(r).Kind != ExecStepNext || r.St0 {
		t.Fatal("unsigned 255 must not be less than 1")
	}
	eq := CmpOp{Op: INSTR_CMP, SubOp: 1, Flag: uint8(NoneEqFlagEqual), Reg: uint8(reg.A8), Index1: 1, Index2: 3}
	if eq.Exec(r).Kind != ExecStepNext || !r.St0 {
		t.Fatal("upstream missing-pair flag not used")
	}

	r.SetN(reg.RegAFRA, uint8(reg.A16), 0, []byte{0xff, 0xff})
	add := CmpOp{Op: INSTR_ST, Flag: uint8(MergeFlagAdd), Reg: uint8(reg.A16), Index1: 0}
	if add.Exec(r).Kind != ExecStepNext || r.St0 ||
		!bytes.Equal(r.GetN(reg.RegAFRA, uint8(reg.A16), 0), []byte{0xff, 0xff}) {
		t.Fatal("status saturation must preserve maximum and report overflow")
	}
}
