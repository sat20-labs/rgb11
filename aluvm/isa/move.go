package isa

import (
	"github.com/sat20-labs/rgb11/aluvm/data"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// MoveOp is the register-transfer instruction layout from rgb-aluvm
// 0.11.2-rc.3, src/isa/{instr,bytecode,exec}.rs.
type MoveOp struct {
	Op       uint8
	SubOp    uint8
	SrcReg   uint8
	SrcIndex uint8
	DstReg   uint8
	DstIndex uint8
}

const (
	MovA uint8 = iota
	DupA
	SwpA
	MovF
	DupF
	SwpF
	MovR
	DupR
)

func IsMoveOp(op uint8) bool { return op >= INSTR_MOV && op <= INSTR_CFA }

func DecodeMoveOp(r *library.Cursor) (MoveOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return MoveOp{}, err
	}
	if !IsMoveOp(op) {
		return MoveOp{}, ErrUnsupportedInstr
	}
	first, err := r.ReadBits(3)
	if err != nil {
		return MoveOp{}, err
	}
	srcIndex, err := r.ReadBits(5)
	if err != nil {
		return MoveOp{}, err
	}
	if op == INSTR_MOV {
		dstIndex, err := r.ReadBits(5)
		if err != nil {
			return MoveOp{}, err
		}
		bank, err := r.ReadBits(3)
		return MoveOp{Op: op, SubOp: uint8(first), SrcReg: uint8(bank), SrcIndex: uint8(srcIndex),
			DstReg: uint8(bank), DstIndex: uint8(dstIndex)}, err
	}
	dstReg, err := r.ReadBits(3)
	if err != nil {
		return MoveOp{}, err
	}
	dstIndex, err := r.ReadBits(5)
	return MoveOp{Op: op, SrcReg: uint8(first), SrcIndex: uint8(srcIndex),
		DstReg: uint8(dstReg), DstIndex: uint8(dstIndex)}, err
}

func (i MoveOp) Encode(w *library.Cursor) error {
	if !IsMoveOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if i.SubOp >= 8 || i.SrcReg >= 8 || i.DstReg >= 8 || i.SrcIndex >= 32 || i.DstIndex >= 32 ||
		(i.Op == INSTR_MOV && i.SrcReg != i.DstReg) {
		return library.ErrBitWidth
	}
	first, second, third, fourth := i.SrcReg, i.SrcIndex, i.DstReg, i.DstIndex
	thirdWidth, fourthWidth := uint8(3), uint8(5)
	if i.Op == INSTR_MOV {
		first, third, fourth = i.SubOp, i.DstIndex, i.SrcReg
		thirdWidth, fourthWidth = 5, 3
	}
	for _, field := range []struct{ data, width uint8 }{
		{i.Op, 8}, {first, 3}, {second, 5}, {third, thirdWidth}, {fourth, fourthWidth},
	} {
		if err := w.WriteBits(uint32(field.data), field.width); err != nil {
			return err
		}
	}
	return nil
}

func (i MoveOp) Exec(regs *reg.CoreRegs) ExecStep {
	switch i.Op {
	case INSTR_MOV:
		family := reg.RegAFRA
		switch i.SubOp {
		case MovA, DupA, SwpA:
		case MovF, DupF, SwpF:
			if _, supported := reg.RegF(i.SrcReg).FloatLayout(); !supported || i.SrcReg != i.DstReg {
				return ExecStep{Kind: ExecStepFail}
			}
			family = reg.RegAFRF
		case MovR, DupR:
			family = reg.RegAFRR
		default:
			return ExecStep{Kind: ExecStepFail}
		}
		src := regs.GetN(family, i.SrcReg, i.SrcIndex)
		dst := regs.GetN(family, i.DstReg, i.DstIndex)
		regs.SetN(family, i.DstReg, i.DstIndex, src)
		switch i.SubOp {
		case MovA, MovF, MovR:
			regs.SetN(family, i.SrcReg, i.SrcIndex, nil)
		case SwpA, SwpF:
			regs.SetN(family, i.SrcReg, i.SrcIndex, dst)
		}
	case INSTR_CPA, INSTR_CNA, INSTR_CPR:
		family := reg.RegAFRA
		if i.Op == INSTR_CPR {
			family = reg.RegAFRR
		}
		src := regs.GetN(family, i.SrcReg, i.SrcIndex)
		var value []byte
		fits := true
		if number, ok := data.NumberWith(src, data.IntLayout{Bytes: family.Bytes(i.SrcReg)}); ok {
			fits = number.ReshapeUnsigned(data.IntLayout{Bytes: family.Bytes(i.DstReg), Signed: i.Op == INSTR_CNA})
			value = number.Bytes()
		}
		regs.St0 = fits
		regs.SetN(family, i.DstReg, i.DstIndex, value)
	case INSTR_CNF:
		src, srcOK := reg.RegF(i.SrcReg).FloatLayout()
		dst, dstOK := reg.RegF(i.DstReg).FloatLayout()
		if !srcOK || !dstOK {
			return ExecStep{Kind: ExecStepFail}
		}
		value := regs.GetN(reg.RegAFRF, i.SrcReg, i.SrcIndex)
		out, unchanged, usable := src.Reshape(value, dst)
		if !usable {
			return ExecStep{Kind: ExecStepFail}
		}
		regs.St0 = unchanged
		regs.SetN(reg.RegAFRF, i.DstReg, i.DstIndex, out)
	case INSTR_CFA:
		src, ok := reg.RegF(i.SrcReg).FloatLayout()
		if !ok {
			return ExecStep{Kind: ExecStepFail}
		}
		value := regs.GetN(reg.RegAFRF, i.SrcReg, i.SrcIndex)
		out, exact, usable := src.ToInt(value, data.IntLayout{Bytes: reg.RegA(i.DstReg).Bytes()})
		if !usable {
			return ExecStep{Kind: ExecStepFail}
		}
		regs.St0 = exact
		regs.SetN(reg.RegAFRA, i.DstReg, i.DstIndex, out)
	default:
		// CAF is deliberately unsupported. rc.3 has no integer-to-float
		// Number::reshape case and panics on a present operand.
		return ExecStep{Kind: ExecStepFail}
	}
	return ExecStep{Kind: ExecStepNext}
}
