package aluvm

import (
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/isa"
	"github.com/sat20-labs/rgb11/aluvm/library"
)

// Control flow scenarios ported from rgb-aluvm rc.3 src/vm.rs::test.
func TestVmOfficialControlFlow(t *testing.T) {
	for _, tc := range []struct {
		name string
		code []byte
		ok   bool
	}{
		{"routine then fail", []byte{4, 4, 0, 0, 7}, false},
		{"routine then ret", []byte{4, 4, 0, 7, 7}, true},
		{"routine falls off the end then fail", []byte{4, 4, 0, 0, 1}, false},
		{"routine falls off the end then ret", []byte{4, 4, 0, 7, 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := &library.Lib{Code: tc.code}
			id := lib.ID()
			resolver := func(want library.LibId) *library.Lib {
				if want == id {
					return lib
				}
				return nil
			}
			if got := NewVm().Exec(library.LibSiteWith(0, id), resolver); got != tc.ok {
				t.Fatalf("success=%v want %v", got, tc.ok)
			}
		})
	}
}

func TestVmExternalCallAndLimit(t *testing.T) {
	helper := &library.Lib{Code: []byte{isa.INSTR_RET}}
	entry := &library.Lib{Code: []byte{isa.INSTR_CALL, 0, 0, 0, isa.INSTR_RET}, Libs: library.LibSeg{helper.ID()}}
	resolver := func(id library.LibId) *library.Lib {
		switch id {
		case entry.ID():
			return entry
		case helper.ID():
			return helper
		default:
			return nil
		}
	}
	site := library.LibSiteWith(0, entry.ID())
	if !NewVm().Exec(site, resolver) {
		t.Fatal("external call failed")
	}
	vm := NewVm()
	vm.Registers.SetComplexityLimit(4)
	if vm.Exec(site, resolver) || vm.Registers.Ca0() != 4 {
		t.Fatal("complexity limit not enforced")
	}
	if NewVm().Exec(site, func(id library.LibId) *library.Lib {
		if id == entry.ID() {
			return entry
		}
		return nil
	}) {
		t.Fatal("call to missing library succeeded")
	}
}

func TestVmClearsCallFrames(t *testing.T) {
	failing := &library.Lib{Code: []byte{isa.INSTR_ROUTINE, 4, 0, isa.INSTR_FAIL, isa.INSTR_FAIL}}
	returning := &library.Lib{Code: []byte{isa.INSTR_RET}}
	resolver := func(id library.LibId) *library.Lib {
		switch id {
		case failing.ID():
			return failing
		case returning.ID():
			return returning
		default:
			return nil
		}
	}
	vm := NewVm()
	if vm.Exec(library.LibSiteWith(0, failing.ID()), resolver) || vm.Registers.Cp0() != 1 {
		t.Fatal("original failure should leave an active frame")
	}
	vm.Registers.St0 = true
	if !vm.Exec(library.LibSiteWith(0, returning.ID()), resolver) || vm.Registers.Cp0() != 0 {
		t.Fatal("previous call stack was reused")
	}
}
