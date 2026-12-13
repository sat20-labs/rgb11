package rgbvm

import (
	"github.com/sat20-labs/rgb11/aluvm/isa"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: af951d80890258cbecaafa15bcd81c7c323fe70d
// Upstream-File: src/vm/isa.rs

func (ctx OpContext) Step(cursor *library.Cursor, regs *reg.CoreRegs) (isa.ExecStep, uint64, error) {
	instr, err := decodeContractOp(cursor)
	if err != nil {
		return isa.ExecStep{}, 0, err
	}
	return instr.exec(regs, ctx), instr.complexity(), nil
}
