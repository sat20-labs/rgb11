package isa

import (
	"github.com/sat20-labs/rgb11/aluvm/data"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// ArithmeticOp follows the upstream arithmetic operand layouts. The
// binary32 and binary64 float arithmetic paths mirror rc.3 APFloat.
type ArithmeticOp struct {
	Op    uint8
	Float bool
	Flags uint8
	Reg   uint8
	Src   uint8
	Dst   uint8
	Reg2  uint8
	Step  int8
}

func IsArithmeticOp(op uint8) bool { return op >= INSTR_ADD && op <= INSTR_REM }

func DecodeArithmeticOp(r *library.Cursor) (ArithmeticOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return ArithmeticOp{}, err
	}
	if !IsArithmeticOp(op) {
		return ArithmeticOp{}, ErrUnsupportedInstr
	}
	i := ArithmeticOp{Op: op}
	fields, err := i.fields()
	if err != nil {
		return ArithmeticOp{}, err
	}
	for _, f := range fields {
		v, err := r.ReadBits(f.width)
		if err != nil {
			return ArithmeticOp{}, err
		}
		*f.value = uint8(v)
	}
	i.Float = i.Float || (op <= INSTR_DIV && i.Reg2 != 0)
	if op <= INSTR_DIV {
		i.Reg2 = 0
	}
	if op == INSTR_STP {
		i.Step, i.Reg2 = int8(i.Reg2), 0
	}
	return i, nil
}

type arithmeticField struct {
	value *uint8
	width uint8
}

func (i *ArithmeticOp) fields() ([]arithmeticField, error) {
	switch i.Op {
	case INSTR_ADD, INSTR_SUB, INSTR_MUL, INSTR_DIV:
		return []arithmeticField{{&i.Reg2, 1}, {&i.Flags, 2}, {&i.Src, 5}, {&i.Dst, 5}, {&i.Reg, 3}}, nil
	case INSTR_NEG, INSTR_ABS:
		return []arithmeticField{{&i.Reg, 4}, {&i.Dst, 4}}, nil
	case INSTR_STP:
		return []arithmeticField{{&i.Reg, 3}, {&i.Dst, 5}, {&i.Reg2, 8}}, nil
	case INSTR_REM:
		return []arithmeticField{{&i.Reg, 3}, {&i.Src, 5}, {&i.Reg2, 3}, {&i.Dst, 5}}, nil
	default:
		return nil, ErrUnsupportedInstr
	}
}

func (i ArithmeticOp) Encode(w *library.Cursor) error {
	if i.Op <= INSTR_DIV {
		i.Reg2 = 0
		if i.Float {
			i.Reg2 = 1
		}
	} else if i.Op == INSTR_STP {
		i.Reg2 = uint8(i.Step)
	}
	fields, err := i.fields()
	if err != nil {
		return err
	}
	for _, f := range fields {
		if uint32(*f.value) >= 1<<f.width {
			return library.ErrBitWidth
		}
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	for _, f := range fields {
		if err := w.WriteBits(uint32(*f.value), f.width); err != nil {
			return err
		}
	}
	return nil
}

func (i ArithmeticOp) Exec(regs *reg.CoreRegs) ExecStep {
	if !IsArithmeticOp(i.Op) {
		return ExecStep{Kind: ExecStepFail}
	}
	if i.Float {
		layout, ok := reg.RegF(i.Reg).FloatLayout()
		if !ok || i.Op > INSTR_DIV {
			return ExecStep{Kind: ExecStepFail}
		}
		left := regs.GetN(reg.RegAFRF, i.Reg, i.Src)
		right := regs.GetN(reg.RegAFRF, i.Reg, i.Dst)
		out := layout.Calculate(data.FloatOp(i.Op-INSTR_ADD), data.RoundingFlag(i.Flags), left, right)
		regs.St0 = regs.SetN(reg.RegAFRF, i.Reg, i.Dst, out)
		return ExecStep{Kind: ExecStepNext}
	}
	if i.Op > INSTR_DIV {
		if (i.Op == INSTR_NEG || i.Op == INSTR_ABS) && i.Reg >= 8 {
			return i.execFloatSign(regs)
		}
		return i.execInteger(regs)
	}
	flags := IntFlagsFromU2(i.Flags)
	layout := data.IntLayout{Bytes: reg.RegA(i.Reg).Bytes()}
	left, _ := data.NumberWith(regs.GetN(reg.RegAFRA, i.Reg, i.Src), layout)
	right, _ := data.NumberWith(regs.GetN(reg.RegAFRA, i.Reg, i.Dst), layout)
	var result *data.Number
	var ok bool
	if flags.Signed {
		result, ok = left.IntSigned(right, data.IntOp(i.Op-INSTR_ADD), flags.Wrap)
	} else {
		result, ok = left.IntUnsigned(right, data.IntOp(i.Op-INSTR_ADD), flags.Wrap)
	}
	if !ok {
		regs.SetN(reg.RegAFRA, i.Reg, i.Dst, nil)
		regs.St0 = false
	} else {
		regs.St0 = regs.SetN(reg.RegAFRA, i.Reg, i.Dst, result.Bytes())
	}
	return ExecStep{Kind: ExecStepNext}
}

// execInteger handles the integer forms of STP, NEG, ABS and REM.
func (i ArithmeticOp) execInteger(regs *reg.CoreRegs) ExecStep {
	kind := i.Reg
	slot := regs.GetN(reg.RegAFRA, kind, i.Dst)
	switch i.Op {
	case INSTR_ABS:
		// Upstream integer registers have unsigned layouts and count as positive.
		regs.St0 = slot != nil
	case INSTR_NEG:
		// Number::applying_sign is undefined for unsigned layouts.
		regs.St0 = regs.SetN(reg.RegAFRA, kind, i.Dst, nil)
	case INSTR_STP:
		var out []byte
		// Negating the immediate -128 overflows i8 in upstream's debug build.
		if slot != nil && i.Step != -128 {
			layout := data.IntLayout{Bytes: uint16(len(slot))}
			a, _ := data.NumberWith(slot, layout)
			step := make([]byte, len(slot))
			op := data.IntAdd
			if i.Step < 0 {
				op, step[0] = data.IntSub, uint8(-i.Step)
			} else {
				step[0] = uint8(i.Step)
			}
			b, _ := data.NumberWith(step, layout)
			if result, ok := a.IntUnsigned(b, op, false); ok {
				out = result.Bytes()
			}
		}
		regs.St0 = regs.SetN(reg.RegAFRA, kind, i.Dst, out)
	case INSTR_REM:
		first := regs.GetN(reg.RegAFRA, kind, i.Src)
		second := regs.GetN(reg.RegAFRA, i.Reg2, i.Dst)
		// Upstream does not implement remainders for unsigned layouts >128 bits.
		if len(first) > 16 || len(second) > 16 {
			return ExecStep{Kind: ExecStepFail}
		}
		a, _ := data.NumberWith(first, data.IntLayout{Bytes: uint16(len(first))})
		b, _ := data.NumberWith(second, data.IntLayout{Bytes: uint16(len(second))})
		regs.St0 = regs.SetN(reg.RegAFRA, i.Reg2, i.Dst, a.Rem(b))
	}
	return ExecStep{Kind: ExecStepNext}
}

func (i ArithmeticOp) execFloatSign(regs *reg.CoreRegs) ExecStep {
	// The RegAF u4 encoding uses codes 8..15 for floating registers.
	kind := i.Reg - 8
	layout, supported := reg.RegF(kind).FloatLayout()
	if !supported {
		return ExecStep{Kind: ExecStepFail}
	}
	value := regs.GetN(reg.RegAFRF, kind, i.Dst)
	var out []byte
	if i.Op == INSTR_NEG {
		out = layout.Neg(value)
	} else {
		out = layout.Abs(value)
	}
	regs.St0 = regs.SetN(reg.RegAFRF, kind, i.Dst, out)
	return ExecStep{Kind: ExecStepNext}
}
