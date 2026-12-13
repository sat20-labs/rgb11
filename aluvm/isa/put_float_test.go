package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestPutAndClearFloatBytecode(t *testing.T) {
	for _, tc := range []struct {
		name  string
		kind  reg.RegF
		value []byte
		put   []byte
		clear []byte
	}{
		// Instructions and immediate bytes produced by locked Rust assembly.
		{"binary32", reg.F32, []byte{0, 0, 0xa0, 0x3f}, []byte{0x0c, 0x0a, 0, 0}, []byte{0x09, 0x0a}},
		{"binary64", reg.F64, []byte{0, 0, 0, 0, 0, 0, 0xf0, 0x3f}, []byte{0x0c, 0x0b, 0, 0}, []byte{0x09, 0x0b}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			regs := reg.NewCoreRegs()
			for _, sample := range []struct {
				op   PutOp
				wire []byte
			}{
				{PutOp{Op: INSTR_PUTF, Reg: uint8(tc.kind), Index: 1, Value: tc.value}, tc.put},
				{PutOp{Op: INSTR_CLRF, Reg: uint8(tc.kind), Index: 1}, tc.clear},
			} {
				code := make([]byte, len(sample.wire))
				w, _ := library.CursorWith(code, nil, nil)
				if err := sample.op.Encode(w); err != nil || !bytes.Equal(code, sample.wire) {
					t.Fatalf("opcode %x encoded %x, want %x: %v", sample.op.Op, code, sample.wire, err)
				}
				if !bytes.Equal(w.DataSegment(), sample.op.Value) {
					t.Fatalf("opcode %x wrote unexpected data %x", sample.op.Op, w.DataSegment())
				}
				r, _ := library.CursorWith(code, w.DataSegment(), nil)
				op, err := DecodePutOp(r)
				if err != nil || op.Op != sample.op.Op || op.Reg != sample.op.Reg ||
					op.Index != sample.op.Index || !bytes.Equal(op.Value, sample.op.Value) {
					t.Fatalf("opcode %x decoded %+v: %v", sample.op.Op, op, err)
				}
				// Both successful PUTF and CLRF preserve a previous failure.
				regs.St0 = false
				if step := op.Exec(regs); step.Kind != ExecStepNext || regs.St0 {
					t.Fatalf("opcode %x step=%v st0=%v", op.Op, step.Kind, regs.St0)
				}
				got := regs.GetN(reg.RegAFRF, uint8(tc.kind), 1)
				if !bytes.Equal(got, sample.op.Value) || (got == nil) != (sample.op.Value == nil) {
					t.Fatalf("opcode %x output = %x, want %x", op.Op, got, sample.op.Value)
				}
			}
		})
	}
}

func TestPutAndClearUnimplementedFloatReject(t *testing.T) {
	regs := reg.NewCoreRegs()
	for _, kind := range []reg.RegF{reg.F16B, reg.F16, reg.F80, reg.F128, reg.F256, reg.F512} {
		for _, code := range []uint8{INSTR_PUTF, INSTR_CLRF} {
			op := PutOp{Op: code, Reg: uint8(kind), Index: 1, Value: make([]byte, kind.Bytes())}
			if got := op.Exec(regs); got.Kind != ExecStepFail {
				t.Fatalf("opcode %x accepted unimplemented float layout %d", op.Op, kind)
			}
		}
	}
}
