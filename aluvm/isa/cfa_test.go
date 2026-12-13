package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestCfaUnsupportedLayoutsAndCafLeaveDestination(t *testing.T) {
	for _, tc := range []struct {
		op         uint8
		src, dst   uint8
		srcFamily  reg.RegAFR
		dstFamily  reg.RegAFR
		dstInitial []byte
	}{
		{INSTR_CFA, uint8(reg.F16), uint8(reg.A64), reg.RegAFRF, reg.RegAFRA, []byte{9, 0, 0, 0, 0, 0, 0, 0}},
		{INSTR_CFA, uint8(reg.F32), uint8(reg.A128), reg.RegAFRF, reg.RegAFRA, append([]byte{9}, make([]byte, 15)...)},
		{INSTR_CAF, uint8(reg.A8), uint8(reg.F32), reg.RegAFRA, reg.RegAFRF, []byte{0, 0, 128, 63}},
	} {
		var registers reg.CoreRegs
		registers.St0 = true
		registers.SetN(tc.srcFamily, tc.src, 1, make([]byte, tc.srcFamily.Bytes(tc.src)))
		registers.SetN(tc.dstFamily, tc.dst, 2, tc.dstInitial)
		op := MoveOp{Op: tc.op, SrcReg: tc.src, SrcIndex: 1, DstReg: tc.dst, DstIndex: 2}
		if step := op.Exec(&registers); step.Kind != ExecStepFail {
			t.Fatalf("%#v: step %v, want fail", op, step)
		}
		if got := registers.GetN(tc.dstFamily, tc.dst, 2); !registers.St0 || !bytes.Equal(got, tc.dstInitial) {
			t.Fatalf("%#v: destination %x or st0 %v changed", op, got, registers.St0)
		}
	}
}
