package isa

import (
	"bytes"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestBytesOpEncoding(t *testing.T) {
	// Wire bytes assembled by the pinned Rust oracle.
	cases := []struct {
		name string
		op   BytesOp
		wire []byte
	}{
		{"con", BytesOp{Op: INSTR_CON, Args: [4]uint8{0x10, 0, 1, 2}}, []byte{0x37, 0x10, 0x20, 0x08}},
		{"extr", BytesOp{Op: INSTR_EXTR, Args: [4]uint8{0, 9, 1, 0}}, []byte{0x39, 0x90, 0x01}},
		{"inj", BytesOp{Op: INSTR_INJ, Args: [4]uint8{0, 1, 2, 0}}, []byte{0x3a, 0x10, 0x02}},
		{"join", BytesOp{Op: INSTR_JOIN, Args: [4]uint8{0, 1, 1}}, []byte{0x3b, 0x10, 0x01}},
		{"splt", BytesOp{Op: INSTR_SPLT, Args: [4]uint8{7, 0, 0, 1}}, []byte{0x3c, 0x07, 0x00, 0x10}},
		{"ins", BytesOp{Op: INSTR_INS, Args: [4]uint8{4, 0, 1}}, []byte{0x3d, 0x04, 0x10}},
		{"del", BytesOp{Op: INSTR_DEL, Args: [4]uint8{1, 0x45, 0, 1}}, []byte{0x3e, 0x01, 0x45, 0x10}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code := make([]byte, len(tc.wire))
			writer, _ := library.CursorWith(code, nil, nil)
			if err := tc.op.Encode(writer); err != nil || !bytes.Equal(code, tc.wire) || !writer.IsEof() {
				t.Fatalf("encoding %x, want %x: %v", code, tc.wire, err)
			}
			reader, _ := library.CursorWith(tc.wire, nil, nil)
			got, err := DecodeBytesOp(reader)
			if err != nil || got.Op != tc.op.Op || got.Args != tc.op.Args || !reader.IsEof() {
				t.Fatalf("decoding %+v, want %+v: %v", got, tc.op, err)
			}
		})
	}
}

func TestConReservedBitIsIgnored(t *testing.T) {
	code := []byte{0x37, 0x10, 0x20, 0x88, INSTR_RET}
	reader, _ := library.CursorWith(code, nil, nil)
	op, err := DecodeBytesOp(reader)
	if err != nil || op.Args != ([4]uint8{0x10, 0, 1, 2}) {
		t.Fatalf("reserved-bit decode %+v: %v", op, err)
	}
	next, err := reader.ReadU8()
	if err != nil || next != INSTR_RET {
		t.Fatalf("after CON got %x, want RET: %v", next, err)
	}
}

func TestByteOpsRejectWhenUpstreamHasNoUsableResult(t *testing.T) {
	regs := reg.NewCoreRegs()
	regs.SetS(0, []byte("RGB"))
	regs.SetS(1, []byte("VM"))
	regs.SetS(2, []byte("keep"))
	regs.SetN(reg.RegAFRA, uint8(reg.A8), 1, []byte{1})
	regs.SetN(reg.RegAFRA, uint8(reg.A16), 0, []byte{0, 0})
	for _, op := range []BytesOp{
		{Op: INSTR_INJ, Args: [4]uint8{0, uint8(reg.A8), 1, 0}},
		{Op: INSTR_JOIN, Args: [4]uint8{0, 1, 2}},
	} {
		if step := op.Exec(regs); step.Kind != ExecStepFail {
			t.Fatalf("opcode %x returned %+v, want fail", op.Op, step)
		}
	}
	if !bytes.Equal(regs.GetS(0), []byte("RGB")) || !bytes.Equal(regs.GetS(2), []byte("keep")) {
		t.Fatal("unsupported operation mutated a string register")
	}
}
