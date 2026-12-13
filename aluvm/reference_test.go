package aluvm

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/isa"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

func TestRc3RustExecutionVectors(t *testing.T) {
	b, err := os.ReadFile("../testvectors/rc3/aluvm-execution.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		FloatInputs []struct {
			Kind  uint8
			Index uint8
			Value []byte
		} `json:"float_inputs"`
		F32_1   []byte `json:"f32_1"`
		F32_2   []byte `json:"f32_2"`
		F64_1   []byte `json:"f64_1"`
		F64_2   []byte `json:"f64_2"`
		R160_1  []byte `json:"r160_1"`
		R256_1  []byte `json:"r256_1"`
		R512_1  []byte `json:"r512_1"`
		R512_2  []byte `json:"r512_2"`
		R512_7  []byte `json:"r512_7"`
		R512_31 []byte `json:"r512_31"`
		Name    string
		ISA     string
		Code    []byte
		Data    []byte
		OK      bool
		A8_2    *uint8  `json:"a8_2"`
		A8_3    *uint8  `json:"a8_3"`
		A16_0   *uint16 `json:"a16_0"`
		A16_1   *uint16 `json:"a16_1"`
		S0      []byte  `json:"s0"`
		S1      []byte  `json:"s1"`
		A16_2   *uint16 `json:"a16_2"`
		A32_2   []byte  `json:"a32_2"`
		A64_2   []byte  `json:"a64_2"`
	}
	if err := json.Unmarshal(b, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 343 {
		t.Fatalf("Rust execution vector count %d", len(vectors))
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			isae, err := library.ParseIsaSeg(v.ISA)
			if err != nil {
				t.Fatalf("Rust ISA segment %q: %v", v.ISA, err)
			}
			lib := &library.Lib{Isae: isae, Code: v.Code, Data: v.Data}
			id := lib.ID()
			vm := NewVm()
			for _, input := range v.FloatInputs {
				if !vm.Registers.SetN(reg.RegAFRF, input.Kind, input.Index, input.Value) {
					t.Fatalf("cannot seed float register [%d,%d]", input.Kind, input.Index)
				}
			}
			result := vm.Exec(library.LibSiteWith(0, id), func(want library.LibId) *library.Lib {
				if want == id {
					return lib
				}
				return nil
			})
			if result != v.OK {
				t.Fatalf("status: Go=%v Rust=%v", result, v.OK)
			}
			for _, output := range []struct {
				kind reg.RegF
				idx  uint8
				want []byte
			}{
				{reg.F32, 1, v.F32_1}, {reg.F32, 2, v.F32_2},
				{reg.F64, 1, v.F64_1}, {reg.F64, 2, v.F64_2},
			} {
				got := vm.Registers.GetN(reg.RegAFRF, uint8(output.kind), output.idx)
				if (got == nil) != (output.want == nil) || !bytes.Equal(got, output.want) {
					t.Fatalf("f[%d,%d] differs: Go %x Rust %x", output.kind, output.idx, got, output.want)
				}
			}
			a8_2 := vm.Registers.GetN(reg.RegAFRA, uint8(reg.A8), 2)
			if (v.A8_2 == nil && a8_2 != nil) ||
				(v.A8_2 != nil && (len(a8_2) != 1 || a8_2[0] != *v.A8_2)) {
				t.Fatalf("a8[2] differs: %x", a8_2)
			}
			a8 := vm.Registers.GetN(reg.RegAFRA, uint8(reg.A8), 3)
			if (v.A8_3 == nil && a8 != nil) ||
				(v.A8_3 != nil && (len(a8) != 1 || a8[0] != *v.A8_3)) {
				t.Fatalf("a8[3] differs: %x", a8)
			}
			a16_0 := vm.Registers.GetN(reg.RegAFRA, uint8(reg.A16), 0)
			if (v.A16_0 == nil && a16_0 != nil) ||
				(v.A16_0 != nil && (len(a16_0) != 2 || binary.LittleEndian.Uint16(a16_0) != *v.A16_0)) {
				t.Fatalf("a16[0] differs: %x", a16_0)
			}
			a16_1 := vm.Registers.GetN(reg.RegAFRA, uint8(reg.A16), 1)
			if (v.A16_1 == nil && a16_1 != nil) ||
				(v.A16_1 != nil && (len(a16_1) != 2 || binary.LittleEndian.Uint16(a16_1) != *v.A16_1)) {
				t.Fatalf("a16[1] differs: %x", a16_1)
			}
			for idx, want := range [][]byte{v.S0, v.S1} {
				got := vm.Registers.GetS(uint8(idx))
				if (got == nil) != (want == nil) || !bytes.Equal(got, want) {
					t.Fatalf("s[%d] differs: Go %v Rust %v", idx, got, want)
				}
			}
			for _, v := range []struct {
				kind reg.RegR
				idx  uint8
				want []byte
			}{
				{reg.R160, 1, v.R160_1}, {reg.R256, 1, v.R256_1},
				{reg.R512, 1, v.R512_1}, {reg.R512, 2, v.R512_2},
				{reg.R512, 7, v.R512_7}, {reg.R512, 31, v.R512_31},
			} {
				got := vm.Registers.GetN(reg.RegAFRR, uint8(v.kind), v.idx)
				if (got == nil) != (v.want == nil) || !bytes.Equal(got, v.want) {
					t.Fatalf("r[%d,%d] differs: Go %x Rust %x", v.kind, v.idx, got, v.want)
				}
			}
			a16 := vm.Registers.GetN(reg.RegAFRA, uint8(reg.A16), 2)
			if (v.A16_2 == nil && a16 != nil) ||
				(v.A16_2 != nil && (len(a16) != 2 || binary.LittleEndian.Uint16(a16) != *v.A16_2)) {
				t.Fatalf("a16[2] differs: %x", a16)
			}
			for _, output := range []struct {
				kind reg.RegA
				want []byte
			}{{reg.A32, v.A32_2}, {reg.A64, v.A64_2}} {
				got := vm.Registers.GetN(reg.RegAFRA, uint8(output.kind), 2)
				if (got == nil) != (output.want == nil) || !bytes.Equal(got, output.want) {
					t.Fatalf("a[%d,2] differs: Go %x Rust %x", output.kind, got, output.want)
				}
			}
		})
	}
}

func TestRc3CurveOpcodeComplexity(t *testing.T) {
	lib := &library.Lib{
		Isae: library.IsaSeg{"ALU", "SECP256K"},
		Code: []byte{isa.INSTR_SECP_NEG, 0, isa.INSTR_RET},
	}
	id := lib.ID()
	resolve := func(library.LibId) *library.Lib { return lib }
	vm := NewVm()
	if !vm.Exec(library.LibSiteWith(0, id), resolve) || vm.Registers.Ca0() != 1002 {
		t.Fatalf("curve opcode and RET cost = %d", vm.Registers.Ca0())
	}
	vm = NewVm()
	vm.Registers.SetComplexityLimit(1000)
	if vm.Exec(library.LibSiteWith(0, id), resolve) || vm.Registers.Ca0() != 1000 {
		t.Fatalf("curve opcode at complexity limit: cost=%d status=%t", vm.Registers.Ca0(), vm.Registers.St0)
	}
}

func TestRc3FloatCompareMoveSignComplexity(t *testing.T) {
	for _, code := range [][]byte{
		{isa.INSTR_LGT, 0x0e, 0x42, isa.INSTR_RET}, // GtF
		{isa.INSTR_CMP, 0x0a, 0x42, isa.INSTR_RET}, // EqF
		{isa.INSTR_MOV, 0x0d, 0x62, isa.INSTR_RET}, // SwpF
		{isa.INSTR_CNF, 0x0a, 0x13, isa.INSTR_RET}, // CnvF
		{isa.INSTR_CFA, 0x0b, 0x13, isa.INSTR_RET}, // CnvFA
		{isa.INSTR_NEG, 0x1a, isa.INSTR_RET},
		{isa.INSTR_ABS, 0x1b, isa.INSTR_RET},
	} {
		lib := &library.Lib{Isae: library.IsaSeg{"ALU"}, Code: code}
		id := lib.ID()
		resolve := func(library.LibId) *library.Lib { return lib }
		vm := NewVm()
		vm.Exec(library.LibSiteWith(0, id), resolve)
		if got := vm.Registers.Ca0(); got != 3 {
			t.Fatalf("opcode %x plus RET cost = %d, want 3", code[0], got)
		}
	}
}
