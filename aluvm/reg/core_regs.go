package reg

import (
	"bytes"
	"math"

	"github.com/sat20-labs/rgb11/aluvm/library"
)

// Control registers from rgb-aluvm 0.11.2-rc.3, src/reg/core_regs.rs.
// Integer and raw-byte registers store their little-endian value or nil.
// The supported floating-point registers are IEEE binary32 and binary64.
type CoreRegs struct {
	St0 bool
	cy0 uint16
	ca0 uint64
	cl0 *uint64
	cs0 []library.LibSite
	cp0 uint16
	a   [8][32][]byte
	r   [8][32][]byte
	f32 [32][]byte
	f64 [32][]byte
	s16 [16][]byte
}

func NewCoreRegs() *CoreRegs    { return &CoreRegs{St0: true} }
func (r *CoreRegs) Cy0() uint16 { return r.cy0 }
func (r *CoreRegs) Cp0() uint16 { return r.cp0 }

func (r *CoreRegs) Jmp() bool {
	if r.cy0 == math.MaxUint16 {
		r.St0 = false
		return false
	}
	r.cy0++
	return true
}

func (r *CoreRegs) Call(site library.LibSite) bool {
	if r.cy0 == math.MaxUint16 || r.cp0 == math.MaxUint16 {
		r.St0 = false
		return false
	}
	// The Rust stack is preallocated; Go stores only occupied frames.
	r.cs0 = append(r.cs0, site)
	r.cy0++
	r.cp0++
	return true
}

func (r *CoreRegs) ClearCallStack() {
	clear(r.cs0)
	r.cs0 = r.cs0[:0]
	r.cp0 = 0
}

func (r *CoreRegs) Ret() (library.LibSite, bool) {
	if r.cp0 == 0 {
		return library.LibSite{}, false
	}
	r.cp0--
	site := r.cs0[r.cp0]
	r.cs0[r.cp0] = library.LibSite{}
	r.cs0 = r.cs0[:r.cp0]
	return site, true
}

type RegAFR uint8

const (
	RegAFRA RegAFR = iota
	RegAFRF
	RegAFRR
)

func (f RegAFR) Bytes(kind uint8) uint16 {
	switch f {
	case RegAFRA:
		return RegA(kind).Bytes()
	case RegAFRF:
		return RegF(kind).Bytes()
	case RegAFRR:
		return RegR(kind).Bytes()
	default:
		return 0
	}
}

func (r *CoreRegs) getSlot(f RegAFR, kind, index uint8) *[]byte {
	if kind >= 8 || index >= 32 {
		return nil
	}
	switch f {
	case RegAFRA:
		return &r.a[kind][index]
	case RegAFRR:
		return &r.r[kind][index]
	case RegAFRF:
		switch RegF(kind) {
		case F32:
			return &r.f32[index]
		case F64:
			return &r.f64[index]
		}
		return nil
	default:
		return nil
	}
}

func (r *CoreRegs) GetN(f RegAFR, kind, index uint8) []byte {
	if slot := r.getSlot(f, kind, index); slot != nil {
		return bytes.Clone(*slot)
	}
	return nil
}

func (r *CoreRegs) SetN(f RegAFR, kind, index uint8, value []byte) bool {
	slot := r.getSlot(f, kind, index)
	if slot == nil {
		return false
	}
	if value == nil {
		*slot = nil
		return false
	}
	if len(value) != int(f.Bytes(kind)) {
		return false
	}
	if f == RegAFRF {
		// Rust set_n returns true for a present Number, even though the
		// subsequent get_n normalizes NaN to None and signed zero to +0.
		layout, _ := RegF(kind).FloatLayout()
		*slot = layout.RegisterValue(value)
		return true
	}
	*slot = bytes.Clone(value)
	return true
}

func (r *CoreRegs) SetNIf(f RegAFR, kind, index uint8, value []byte) bool {
	slot := r.getSlot(f, kind, index)
	if slot == nil {
		return false
	}
	if *slot == nil {
		return r.SetN(f, kind, index, value)
	}
	return value == nil
}

func (r *CoreRegs) Ca0() uint64 { return r.ca0 }

func (r *CoreRegs) SetComplexityLimit(limit uint64) {
	r.cl0 = &limit
}

func (r *CoreRegs) AccComplexity(complexity uint64) bool {
	if math.MaxUint64-r.ca0 < complexity {
		r.ca0 = math.MaxUint64
	} else {
		r.ca0 += complexity
	}
	if r.cl0 != nil && r.ca0 >= *r.cl0 {
		r.St0 = false
		return false
	}
	return true
}

func (r *CoreRegs) GetS(index uint8) []byte {
	if index >= 16 {
		return nil
	}
	return bytes.Clone(r.s16[index])
}

func (r *CoreRegs) SetS(index uint8, value []byte) bool {
	if index >= 16 || len(value) > math.MaxUint16 {
		return false
	}
	r.s16[index] = bytes.Clone(value)
	return true
}
