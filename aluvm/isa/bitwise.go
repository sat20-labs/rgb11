package isa

import (
	"encoding/binary"

	"github.com/sat20-labs/rgb11/aluvm/data"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// BitwiseOp implements rgb-aluvm rc.3 src/isa/bytecode.rs and exec.rs.
type BitwiseOp struct {
	Op       uint8
	Reg      uint8
	Src1     uint8
	Src2     uint8
	Dst      uint8
	Right    bool
	ShiftA16 bool
	Signed   bool
}

func IsBitwiseOp(op uint8) bool {
	return op >= INSTR_AND && op <= INSTR_REVR
}

func bitwiseWidths(op uint8) []uint8 {
	switch op {
	case INSTR_AND, INSTR_OR, INSTR_XOR:
		return []uint8{4, 4, 4, 4}
	case INSTR_NOT:
		return []uint8{4, 4}
	default:
		return []uint8{3, 5}
	}
}

func DecodeBitwiseOp(r *library.Cursor) (BitwiseOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return BitwiseOp{}, err
	}
	if !IsBitwiseOp(op) {
		return BitwiseOp{}, ErrUnsupportedInstr
	}
	if op == INSTR_SHF || op == INSTR_SHC {
		return decodeShift(op, r)
	}
	var fields [4]uint8
	for i, width := range bitwiseWidths(op) {
		v, err := r.ReadBits(width)
		if err != nil {
			return BitwiseOp{}, err
		}
		fields[i] = uint8(v)
	}
	return BitwiseOp{Op: op, Reg: fields[0], Src1: fields[1], Src2: fields[2], Dst: fields[3]}, nil
}

func (i BitwiseOp) Encode(w *library.Cursor) error {
	if !IsBitwiseOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if i.Op == INSTR_SHF || i.Op == INSTR_SHC {
		return i.encodeShift(w)
	}
	values := [4]uint8{i.Reg, i.Src1, i.Src2, i.Dst}
	widths := bitwiseWidths(i.Op)
	for pos, width := range widths {
		if uint16(values[pos]) >= uint16(1)<<width {
			return library.ErrBitWidth
		}
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	for pos, width := range widths {
		if err := w.WriteBits(uint32(values[pos]), width); err != nil {
			return err
		}
	}
	return nil
}

func (i BitwiseOp) Exec(regs *reg.CoreRegs) ExecStep {
	if !IsBitwiseOp(i.Op) {
		return ExecStep{Kind: ExecStepFail}
	}
	if i.Op == INSTR_SHF || i.Op == INSTR_SHC {
		return i.execShift(regs)
	}
	family, kind := reg.RegAFRA, i.Reg
	switch {
	case i.Op == INSTR_REVR:
		family = reg.RegAFRR
	case i.Op != INSTR_REVA && kind >= 8:
		family, kind = reg.RegAFRR, kind-8
	}
	layout := data.IntLayout{Bytes: family.Bytes(kind)}
	left, _ := data.NumberWith(regs.GetN(family, kind, i.Src1), layout)
	switch i.Op {
	case INSTR_AND, INSTR_OR, INSTR_XOR:
		right, _ := data.NumberWith(regs.GetN(family, kind, i.Src2), layout)
		if left == nil || right == nil {
			regs.SetN(family, kind, i.Dst, nil)
			break
		}
		result, ok := left.Bitwise(right, data.BitOp(i.Op-INSTR_AND))
		if !ok {
			return ExecStep{Kind: ExecStepFail}
		}
		regs.SetN(family, kind, i.Dst, result.Bytes())
	case INSTR_NOT:
		if left != nil {
			regs.SetN(family, kind, i.Src1, left.Not().Bytes())
		}
	case INSTR_REVA, INSTR_REVR:
		if left != nil {
			regs.SetN(family, kind, i.Src1, left.ReverseBits().Bytes())
		}
	}
	return ExecStep{Kind: ExecStepNext}
}

func decodeShift(op uint8, r *library.Cursor) (BitwiseOp, error) {
	right, err := r.ReadBits(1)
	if err != nil {
		return BitwiseOp{}, err
	}
	a2, err := r.ReadBits(1)
	if err != nil {
		return BitwiseOp{}, err
	}
	shift, err := r.ReadBits(5)
	if err != nil {
		return BitwiseOp{}, err
	}
	kind, err := r.ReadBits(4)
	if err != nil {
		return BitwiseOp{}, err
	}
	index, err := r.ReadBits(5)
	if err != nil {
		return BitwiseOp{}, err
	}
	i := BitwiseOp{Op: op, Right: right != 0, ShiftA16: a2 != 0, Reg: uint8(kind), Src1: uint8(shift), Dst: uint8(index)}
	if op == INSTR_SHF && i.Right {
		i.Reg = uint8(kind>>1) + (uint8(kind&1) * 8)
		if kind&1 == 0 {
			i.Signed = shift&16 != 0
			i.Src1 &= 15
		}
	}
	return i, nil
}

func (i BitwiseOp) encodeShift(w *library.Cursor) error {
	if i.Reg >= 16 || i.Src1 >= 32 || i.Dst >= 32 {
		return library.ErrBitWidth
	}
	var right, a2 uint8
	if i.Right {
		right = 1
	}
	if i.ShiftA16 {
		a2 = 1
	}
	shift, kind := i.Src1, i.Reg
	if i.Op == INSTR_SHF && i.Right {
		if i.Reg < 8 {
			if shift >= 16 {
				return library.ErrBitWidth
			}
			kind = i.Reg << 1
			if i.Signed {
				shift |= 16
			}
		} else {
			kind = ((i.Reg - 8) << 1) | 1
		}
	}
	for _, f := range []struct{ bits, width uint8 }{{i.Op, 8}, {right, 1}, {a2, 1}, {shift, 5}, {kind, 4}, {i.Dst, 5}} {
		if err := w.WriteBits(uint32(f.bits), f.width); err != nil {
			return err
		}
	}
	return nil
}

func (i BitwiseOp) execShift(regs *reg.CoreRegs) ExecStep {
	family, kind := reg.RegAFRA, i.Reg
	if kind >= 8 {
		family, kind = reg.RegAFRR, kind-8
	}
	shiftKind := reg.A8
	if i.ShiftA16 {
		shiftKind = reg.A16
	}
	countBytes := regs.GetN(reg.RegAFRA, uint8(shiftKind), i.Src1)
	layout := data.IntLayout{Bytes: family.Bytes(kind)}
	raw := regs.GetN(family, kind, i.Dst)
	number, ok := data.NumberWith(raw, layout)
	rotate := i.Op == INSTR_SHC
	// A left/rotate records the source's edge bit even for a missing shift.
	// A right only records it when operands are present; R treats an unset
	// shift as zero and leaves the status alone if no destination is set.
	if !ok || (family == reg.RegAFRA && countBytes == nil) {
		if family == reg.RegAFRA {
			if !i.Right || rotate {
				regs.St0 = ok && shiftEdgeBit(raw, i.Right)
			}
			regs.SetN(family, kind, i.Dst, nil)
		}
		return ExecStep{Kind: ExecStepNext}
	}
	regs.St0 = shiftEdgeBit(raw, i.Right)
	var count uint16
	if len(countBytes) == 1 {
		count = uint16(countBytes[0])
	}
	if len(countBytes) == 2 {
		count = binary.LittleEndian.Uint16(countBytes)
	}
	result := number.Shift(count, i.Right, i.Signed, rotate, family == reg.RegAFRA)
	regs.SetN(family, kind, i.Dst, result.Bytes())
	return ExecStep{Kind: ExecStepNext}
}

func shiftEdgeBit(raw []byte, right bool) bool {
	if right {
		return raw[0]&1 != 0
	}
	return raw[len(raw)-1]&0x80 != 0
}
