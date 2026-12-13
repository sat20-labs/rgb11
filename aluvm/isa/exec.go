package isa

import (
	"math"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

type ExecStepKind uint8

const (
	ExecStepStop ExecStepKind = iota
	ExecStepFail
	ExecStepNext
	ExecStepJump
	ExecStepCall
)

type ExecStep struct {
	Kind ExecStepKind
	Pos  uint16
	Site library.LibSite
}

const ROUTINE_LEN uint16 = 3
const CALL_LEN uint16 = 4

// Exec follows ControlFlowOp's InstructionSet implementation in
// rgb-aluvm 0.11.2-rc.3, src/isa/exec.rs.
func (i ControlFlowOp) Exec(regs *reg.CoreRegs, site library.LibSite) ExecStep {
	switch i.Op {
	case INSTR_FAIL:
	case INSTR_TEST:
		if regs.St0 {
			return ExecStep{Kind: ExecStepNext}
		}
	case INSTR_JMP, INSTR_JIF:
		if i.Op == INSTR_JIF && !regs.St0 {
			return ExecStep{Kind: ExecStepNext}
		}
		if regs.Jmp() {
			return ExecStep{Kind: ExecStepJump, Pos: i.Pos}
		}
	case INSTR_ROUTINE, INSTR_CALL:
		size := ROUTINE_LEN
		if i.Op == INSTR_CALL {
			size = CALL_LEN
		}
		if site.Pos <= math.MaxUint16-size && regs.Call(library.LibSiteWith(site.Pos+size, site.Lib)) {
			if i.Op == INSTR_CALL {
				return ExecStep{Kind: ExecStepCall, Site: i.Site}
			}
			return ExecStep{Kind: ExecStepJump, Pos: i.Pos}
		}
	case INSTR_EXEC:
		if regs.Jmp() {
			return ExecStep{Kind: ExecStepCall, Site: i.Site}
		}
	case INSTR_RET:
		if target, ok := regs.Ret(); ok {
			return ExecStep{Kind: ExecStepCall, Site: target}
		}
		return ExecStep{Kind: ExecStepStop}
	}
	return ExecStep{Kind: ExecStepFail}
}
