package isa

import "github.com/sat20-labs/rgb11/aluvm/library"

// ControlFlowOp mirrors the variants in src/isa/instr.rs. Go uses the opcode
// as the discriminant and omits payloads for Fail, Test and Ret.
type ControlFlowOp struct {
	Op   uint8
	Pos  uint16
	Site library.LibSite
}

func (i ControlFlowOp) InstrByte() uint8 { return i.Op }

func (i ControlFlowOp) CallSite() (library.LibSite, bool) {
	switch i.Op {
	case INSTR_CALL, INSTR_EXEC:
		return i.Site, true
	default:
		return library.LibSite{}, false
	}
}
