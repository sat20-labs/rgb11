package isa

import (
	"bytes"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// CmpOp mirrors rgb-aluvm 0.11.2-rc.3 comparison bytecode. The implemented
// floating-point layouts are binary32 and binary64.
type CmpOp struct {
	Op     uint8
	SubOp  uint8
	Flag   uint8
	Reg    uint8
	Index1 uint8
	Index2 uint8
}

func IsCmpOp(op uint8) bool { return op >= INSTR_LGT && op <= INSTR_STINV }

func cmpWidths(op uint8) []uint8 {
	switch op {
	case INSTR_LGT, INSTR_CMP:
		return []uint8{2, 1, 5, 5, 3}
	case INSTR_ST:
		return []uint8{2, 3, 3}
	case INSTR_STINV:
		return nil
	default:
		return []uint8{3, 5}
	}
}

func DecodeCmpOp(r *library.Cursor) (CmpOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return CmpOp{}, err
	}
	if !IsCmpOp(op) {
		return CmpOp{}, ErrUnsupportedInstr
	}
	var fields [5]uint8
	for i, width := range cmpWidths(op) {
		v, err := r.ReadBits(width)
		if err != nil {
			return CmpOp{}, err
		}
		fields[i] = uint8(v)
	}
	switch op {
	case INSTR_LGT, INSTR_CMP:
		return CmpOp{Op: op, SubOp: fields[0], Flag: fields[1], Index1: fields[2], Index2: fields[3], Reg: fields[4]}, nil
	case INSTR_ST:
		return CmpOp{Op: op, Flag: fields[0], Reg: fields[1], Index1: fields[2]}, nil
	default:
		return CmpOp{Op: op, Reg: fields[0], Index1: fields[1]}, nil
	}
}

func (i CmpOp) Encode(w *library.Cursor) error {
	if !IsCmpOp(i.Op) {
		return ErrUnsupportedInstr
	}
	var fields [5]uint8
	switch i.Op {
	case INSTR_LGT, INSTR_CMP:
		fields = [5]uint8{i.SubOp, i.Flag, i.Index1, i.Index2, i.Reg}
	case INSTR_ST:
		fields = [5]uint8{i.Flag, i.Reg, i.Index1}
	default:
		fields = [5]uint8{i.Reg, i.Index1}
	}
	widths := cmpWidths(i.Op)
	for pos, width := range widths {
		if uint16(fields[pos]) >= uint16(1)<<width {
			return library.ErrBitWidth
		}
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	for pos, width := range widths {
		if err := w.WriteBits(uint32(fields[pos]), width); err != nil {
			return err
		}
	}
	return nil
}

// compareIntegers mirrors Number::cmp for equal-width integer layouts.
func compareIntegers(a, b []byte, signed bool) int {
	if signed {
		negA, negB := a[len(a)-1]&0x80 != 0, b[len(b)-1]&0x80 != 0
		if negA != negB {
			if negA {
				return -1
			}
			return 1
		}
	}
	for k := len(a) - 1; k >= 0; k-- {
		if a[k] != b[k] {
			if a[k] < b[k] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func (i CmpOp) Exec(regs *reg.CoreRegs) ExecStep {
	switch i.Op {
	case INSTR_LGT:
		if i.SubOp >= 2 {
			return i.execFloatCompare(regs)
		}
		a := regs.GetN(reg.RegAFRA, i.Reg, i.Index1)
		b := regs.GetN(reg.RegAFRA, i.Reg, i.Index2)
		if a == nil || b == nil {
			regs.St0 = false
		} else {
			cmp := compareIntegers(a, b, SignFlag(i.Flag) == SignFlagSigned)
			regs.St0 = (i.SubOp == 0 && cmp > 0) || (i.SubOp == 1 && cmp < 0)
		}
	case INSTR_CMP:
		family := reg.RegAFRR
		switch i.SubOp {
		case 0, 3:
		case 1:
			family = reg.RegAFRA
		case 2:
			return i.execFloatCompare(regs)
		default:
			return ExecStep{Kind: ExecStepFail}
		}
		a := regs.GetN(family, i.Reg, i.Index1)
		b := regs.GetN(family, i.Reg, i.Index2)
		if i.SubOp == 0 {
			if a == nil || b == nil {
				regs.St0 = false
			} else {
				cmp := compareIntegers(a, b, false)
				regs.St0 = (i.Flag == 0 && cmp > 0) || (i.Flag == 1 && cmp < 0)
			}
		} else if a == nil || b == nil {
			// get_n2 returns None when either input is absent.
			regs.St0 = NoneEqFlag(i.Flag) == NoneEqFlagEqual
		} else {
			regs.St0 = bytes.Equal(a, b)
		}
	case INSTR_IFZA, INSTR_IFZR, INSTR_IFNA, INSTR_IFNR:
		family := reg.RegAFRA
		if i.Op == INSTR_IFZR || i.Op == INSTR_IFNR {
			family = reg.RegAFRR
		}
		n := regs.GetN(family, i.Reg, i.Index1)
		if i.Op == INSTR_IFNA || i.Op == INSTR_IFNR {
			regs.St0 = n == nil
		} else {
			regs.St0 = n != nil
			for _, b := range n {
				if b != 0 {
					regs.St0 = false
					break
				}
			}
		}
	case INSTR_ST:
		if i.Reg >= 8 || i.Index1 >= 8 || i.Flag >= 4 {
			return ExecStep{Kind: ExecStepFail}
		}
		value := regs.GetN(reg.RegAFRA, i.Reg, i.Index1)
		var status byte
		if regs.St0 {
			status = 1
		}
		if value == nil || MergeFlag(i.Flag) == MergeFlagSet {
			value = make([]byte, reg.RegA(i.Reg).Bytes())
			value[0] = status
		} else {
			switch MergeFlag(i.Flag) {
			case MergeFlagAdd:
				for n := range value {
					r := uint16(value[n]) + uint16(status)
					value[n], status = byte(r), byte(r>>8)
				}
				if status != 0 {
					for n := range value {
						value[n] = 0xff
					}
					regs.St0 = false
				}
			case MergeFlagAnd:
				value[0] &= status
				clear(value[1:])
			case MergeFlagOr:
				value[0] |= status
			}
		}
		regs.SetN(reg.RegAFRA, i.Reg, i.Index1, value)
	case INSTR_STINV:
		regs.St0 = !regs.St0
	default:
		return ExecStep{Kind: ExecStepFail}
	}
	return ExecStep{Kind: ExecStepNext}
}

func (i CmpOp) execFloatCompare(regs *reg.CoreRegs) ExecStep {
	layout, supported := reg.RegF(i.Reg).FloatLayout()
	if !supported || i.Flag > 1 || i.SubOp > 3 {
		return ExecStep{Kind: ExecStepFail}
	}
	left := regs.GetN(reg.RegAFRF, i.Reg, i.Index1)
	right := regs.GetN(reg.RegAFRF, i.Reg, i.Index2)
	order, present := layout.Compare(left, right, FloatEqFlag(i.Flag) == FloatEqFlagRounding)
	if i.Op == INSTR_CMP {
		regs.St0 = present && order == 0
	} else {
		regs.St0 = present && (i.SubOp == 2 && order > 0 || i.SubOp == 3 && order < 0)
	}
	return ExecStep{Kind: ExecStepNext}
}
