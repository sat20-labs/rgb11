package isa

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestControlFlowBytecode(t *testing.T) {
	dependency := library.LibId{2}
	libs := library.LibSeg{{1}, dependency}
	cases := []struct {
		op   ControlFlowOp
		wire []byte
	}{
		{ControlFlowOp{Op: INSTR_FAIL}, []byte{0}},
		{ControlFlowOp{Op: INSTR_TEST}, []byte{1}},
		{ControlFlowOp{Op: INSTR_JMP, Pos: 258}, []byte{2, 2, 1}},
		{ControlFlowOp{Op: INSTR_JIF, Pos: 258}, []byte{3, 2, 1}},
		{ControlFlowOp{Op: INSTR_ROUTINE, Pos: 258}, []byte{4, 2, 1}},
		{ControlFlowOp{Op: INSTR_CALL, Site: library.LibSiteWith(258, dependency)}, []byte{5, 2, 1, 1}},
		{ControlFlowOp{Op: INSTR_EXEC, Site: library.LibSiteWith(258, dependency)}, []byte{6, 2, 1, 1}},
		{ControlFlowOp{Op: INSTR_RET}, []byte{7}},
	}
	for _, tc := range cases {
		code := make([]byte, len(tc.wire))
		w, _ := library.CursorWith(code, nil, libs)
		if err := tc.op.Encode(w); err != nil || !bytes.Equal(code, tc.wire) {
			t.Fatalf("opcode %d: encoded %x, expected %x; %v", tc.op.Op, code, tc.wire, err)
		}
		r, _ := library.CursorWith(tc.wire, nil, libs)
		if got, err := DecodeControlFlowOp(r); err != nil || got != tc.op || !r.IsEof() {
			t.Fatalf("opcode %d: decoded %+v; %v", tc.op.Op, got, err)
		}
	}
	r, _ := library.CursorWith([]byte{INSTR_JMP}, nil, nil)
	if _, err := DecodeControlFlowOp(r); !errors.Is(err, library.ErrCodeEof) {
		t.Fatalf("truncated jump: %v", err)
	}
}

func TestControlFlowCallAndRet(t *testing.T) {
	regs := reg.NewCoreRegs()
	lib := library.LibId{1}
	caller := library.LibSiteWith(2, lib)
	dest := library.LibSiteWith(3, library.LibId{2})
	if step := (ControlFlowOp{Op: INSTR_CALL, Site: dest}).Exec(regs, caller); step.Kind != ExecStepCall || step.Site != dest {
		t.Fatalf("call: %+v", step)
	}
	if regs.Cp0() != 1 || regs.Cy0() != 1 {
		t.Fatal("call counters are wrong")
	}
	if step := (ControlFlowOp{Op: INSTR_RET}).Exec(regs, dest); step.Kind != ExecStepCall || step.Site != library.LibSiteWith(6, lib) {
		t.Fatalf("return: %+v", step)
	}
	if step := (ControlFlowOp{Op: INSTR_RET}).Exec(regs, dest); step.Kind != ExecStepStop {
		t.Fatalf("empty return: %+v", step)
	}
	regs.St0 = false
	if step := (ControlFlowOp{Op: INSTR_JIF, Pos: 4}).Exec(regs, dest); step.Kind != ExecStepNext || regs.Cy0() != 1 {
		t.Fatalf("conditional jump should not execute: %+v", step)
	}
	if step := (ControlFlowOp{Op: INSTR_TEST}).Exec(regs, dest); step.Kind != ExecStepFail {
		t.Fatalf("test should fail with st0 unset: %+v", step)
	}
}
