package aluvm

import (
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
	"github.com/sat20-labs/rgb11/internal/aluvmexec"
)

// Vm is the execution loop from rgb-aluvm 0.11.2-rc.3's vm.rs and
// library/lib.rs. This standalone subset is not a consensus validator;
// unknown or not-yet-implemented instructions fail rather than act as NOPs.
type Vm struct {
	Registers *reg.CoreRegs
}

func NewVm() *Vm { return &Vm{Registers: reg.NewCoreRegs()} }

type LibResolver func(library.LibId) *library.Lib

func (v *Vm) Exec(entry library.LibSite, resolve LibResolver) bool {
	return aluvmexec.Exec(v.Registers, entry, resolve, nil)
}
