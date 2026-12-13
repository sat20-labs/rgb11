// Package aluvmexec shares the execution loop from rgb-aluvm rc.3 between
// the standalone VM and RGB contract validation. ISA extensions stay internal.
package aluvmexec

import (
	"github.com/sat20-labs/rgb11/aluvm/isa"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// Extension decodes and executes an instruction not handled by the base VM.
// Unknown or malformed instructions must return an error.
type Extension func(*library.Cursor, *reg.CoreRegs) (isa.ExecStep, uint64, error)

func Exec(registers *reg.CoreRegs, entry library.LibSite, resolve func(library.LibId) *library.Lib, extend Extension) bool {
	registers.ClearCallStack()
	for site, ok := entry, true; ok; {
		lib := resolve(site.Lib)
		if lib == nil {
			registers.St0 = false
			break
		}
		// As upstream: the resolver binds the supplied library to this ID.
		site, ok = execWithID(registers, lib, site, extend)
	}
	return registers.St0
}

func execWithID(registers *reg.CoreRegs, lib *library.Lib, entry library.LibSite, extend Extension) (library.LibSite, bool) {
	fail := func() (library.LibSite, bool) {
		registers.St0 = false
		return library.LibSite{}, false
	}
	cursor, err := library.CursorWith(lib.Code, lib.Data, lib.Libs)
	if err != nil {
		return fail()
	}
	if _, err := cursor.SeekCode(entry.Pos); err != nil {
		return fail()
	}
	for !cursor.IsEof() {
		pos := cursor.Pos()
		op, err := cursor.PeekU8()
		if err != nil {
			return fail()
		}
		var step isa.ExecStep
		var cost uint64
		switch {
		case isa.IsControlFlowOp(op):
			instr, err := isa.DecodeControlFlowOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers, library.LibSiteWith(pos, entry.Lib)), 2
		case op >= isa.INSTR_CLRA && op <= isa.INSTR_PUTIFR:
			instr, err := isa.DecodePutOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 2
		case isa.IsMoveOp(op):
			instr, err := isa.DecodeMoveOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 1
		case isa.IsCmpOp(op):
			instr, err := isa.DecodeCmpOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 1
		case isa.IsArithmeticOp(op):
			instr, err := isa.DecodeArithmeticOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 1
			if instr.Float {
				cost = 10
			}
		case isa.IsBitwiseOp(op):
			instr, err := isa.DecodeBitwiseOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 1
		case isa.IsBytesOp(op):
			instr, err := isa.DecodeBytesOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 5
		case isa.IsDigestOp(op):
			instr, err := isa.DecodeDigestOp(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 100
		case isa.IsSecp256k1Op(op):
			instr, err := isa.DecodeSecp256k1Op(cursor)
			if err != nil {
				return fail()
			}
			step, cost = instr.Exec(registers), 1000
		case op == isa.INSTR_NOP:
			if _, err := cursor.ReadU8(); err != nil {
				return fail()
			}
			step, cost = isa.ExecStep{Kind: isa.ExecStepNext}, 1
		default:
			if extend == nil {
				return fail()
			}
			step, cost, err = extend(cursor, registers)
			if err != nil {
				return fail()
			}
		}
		if !registers.AccComplexity(cost) {
			return library.LibSite{}, false
		}
		switch step.Kind {
		case isa.ExecStepStop:
			return library.LibSite{}, false
		case isa.ExecStepFail:
			return fail()
		case isa.ExecStepNext:
			continue
		case isa.ExecStepJump:
			if _, err := cursor.SeekCode(step.Pos); err != nil {
				return fail()
			}
		case isa.ExecStepCall:
			return step.Site, true
		}
	}
	// Running off the end of code acts as ret, not as a failure.
	return registers.Ret()
}
