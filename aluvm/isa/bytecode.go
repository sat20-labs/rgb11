package isa

import (
	"errors"

	"github.com/sat20-labs/rgb11/aluvm/library"
)

// ControlFlowOp bytecode from rgb-aluvm rc.3 src/isa/bytecode.rs.
var ErrUnsupportedInstr = errors.New("unsupported AluVM instruction")

func IsControlFlowOp(op uint8) bool { return op >= INSTR_FAIL && op <= INSTR_RET }

func DecodeControlFlowOp(r *library.Cursor) (ControlFlowOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return ControlFlowOp{}, err
	}
	i := ControlFlowOp{Op: op}
	switch op {
	case INSTR_FAIL, INSTR_TEST, INSTR_RET:
	case INSTR_JMP, INSTR_JIF, INSTR_ROUTINE:
		i.Pos, err = r.ReadU16()
	case INSTR_CALL, INSTR_EXEC:
		pos, err := r.ReadU16()
		if err != nil {
			return ControlFlowOp{}, err
		}
		lib, err := r.ReadLib()
		return ControlFlowOp{Op: op, Site: library.LibSiteWith(pos, lib)}, err
	default:
		return ControlFlowOp{}, ErrUnsupportedInstr
	}
	return i, err
}

func (i ControlFlowOp) Encode(w *library.Cursor) error {
	if !IsControlFlowOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	switch i.Op {
	case INSTR_JMP, INSTR_JIF, INSTR_ROUTINE:
		return w.WriteBits(uint32(i.Pos), 16)
	case INSTR_CALL, INSTR_EXEC:
		if err := w.WriteBits(uint32(i.Site.Pos), 16); err != nil {
			return err
		}
		return w.WriteLib(i.Site.Lib)
	default:
		return nil
	}
}
