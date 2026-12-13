package isa

import (
	"errors"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// PutOp layout and register behavior from rgb-aluvm 0.11.2-rc.3,
// src/isa/instr.rs, bytecode.rs, and exec.rs.
type PutOp struct {
	Op    uint8
	Reg   uint8
	Index uint8
	Value []byte
}

var ErrPutNoNumber = errors.New("AluVM put has no number of the register width")

func (i PutOp) family() (reg.RegAFR, bool) {
	switch i.Op {
	case INSTR_CLRA, INSTR_PUTA, INSTR_PUTIFA:
		return reg.RegAFRA, true
	case INSTR_CLRF, INSTR_PUTF:
		return reg.RegAFRF, true
	case INSTR_CLRR, INSTR_PUTR, INSTR_PUTIFR:
		return reg.RegAFRR, true
	default:
		return 0, false
	}
}

func (i PutOp) clears() bool { return i.Op <= INSTR_CLRR }

func DecodePutOp(r *library.Cursor) (PutOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return PutOp{}, err
	}
	i := PutOp{Op: op}
	family, ok := i.family()
	if !ok {
		return PutOp{}, ErrUnsupportedInstr
	}
	kind, err := r.ReadBits(3)
	if err != nil {
		return PutOp{}, err
	}
	index, err := r.ReadBits(5)
	if err != nil {
		return PutOp{}, err
	}
	i.Reg, i.Index = uint8(kind), uint8(index)
	if !i.clears() {
		// Upstream decodes an unreadable numeric operand as an unset value.
		i.Value, _ = r.ReadNumber(family.Bytes(i.Reg))
	}
	return i, nil
}

func (i PutOp) Encode(w *library.Cursor) error {
	family, ok := i.family()
	if !ok {
		return ErrUnsupportedInstr
	}
	if i.Reg >= 8 || i.Index >= 32 {
		return library.ErrBitWidth
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	if err := w.WriteBits(uint32(i.Reg), 3); err != nil {
		return err
	}
	if err := w.WriteBits(uint32(i.Index), 5); err != nil {
		return err
	}
	if i.clears() {
		return nil
	}
	if len(i.Value) != int(family.Bytes(i.Reg)) {
		return ErrPutNoNumber
	}
	return w.WriteNumber(i.Value)
}

func (i PutOp) Exec(regs *reg.CoreRegs) ExecStep {
	family, ok := i.family()
	if !ok {
		return ExecStep{Kind: ExecStepFail}
	}
	if family == reg.RegAFRF {
		if _, supported := reg.RegF(i.Reg).FloatLayout(); !supported {
			return ExecStep{Kind: ExecStepFail}
		}
	}
	switch i.Op {
	case INSTR_CLRA, INSTR_CLRF, INSTR_CLRR:
		regs.SetN(family, i.Reg, i.Index, nil)
	case INSTR_PUTIFA, INSTR_PUTIFR:
		if !regs.SetNIf(family, i.Reg, i.Index, i.Value) {
			regs.St0 = false
		}
	default:
		if !regs.SetN(family, i.Reg, i.Index, i.Value) {
			regs.St0 = false
		}
	}
	return ExecStep{Kind: ExecStepNext}
}
