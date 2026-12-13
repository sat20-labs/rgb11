package reg

import "github.com/sat20-labs/rgb11/aluvm/data"

// Numeric family codes and widths from rgb-aluvm 0.11.2-rc.3
// src/reg/families.rs (RegA, RegF, RegR and NumericRegister::bytes).
type RegA uint8
type RegF uint8
type RegR uint8

const (
	A8 RegA = iota
	A16
	A32
	A64
	A128
	A256
	A512
	A1024
)

const (
	F16B RegF = iota
	F16
	F32
	F64
	F80
	F128
	F256
	F512
)

const (
	R128 RegR = iota
	R160
	R256
	R512
	R1024
	R2048
	R4096
	R8192
)

func (f RegA) Bytes() uint16 {
	if f > A1024 {
		return 0
	}
	return 1 << f
}

func (f RegF) Bytes() uint16 {
	widths := [...]uint16{2, 2, 4, 8, 10, 16, 32, 64}
	if int(f) >= len(widths) {
		return 0
	}
	return widths[f]
}

// FloatLayout returns the layouts implemented by the standalone VM.
func (f RegF) FloatLayout() (data.FloatLayout, bool) {
	switch f {
	case F32:
		return data.IeeeSingle, true
	case F64:
		return data.IeeeDouble, true
	default:
		return 0, false
	}
}

func (f RegR) Bytes() uint16 {
	widths := [...]uint16{16, 20, 32, 64, 128, 256, 512, 1024}
	if int(f) >= len(widths) {
		return 0
	}
	return widths[f]
}
