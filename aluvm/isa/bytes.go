package isa

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"
	"slices"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// BytesOp follows rgb-aluvm rc.3 src/isa/{instr,bytecode,exec}.rs.
// CON packs its two u4 source indexes into Args[0]; SPLT, INS and DEL
// keep their flags and offsets packed as in the upstream encoding.
type BytesOp struct {
	Op     uint8
	Args   [4]uint8
	Data   []byte
	Cutoff bool // read_data returned fewer bytes than requested
}

func IsBytesOp(op uint8) bool {
	return op >= INSTR_PUT && op <= INSTR_REV
}

func bytesWidths(op uint8) []uint8 {
	switch op {
	case INSTR_PUT:
		return []uint8{8}
	case INSTR_FILL:
		// The final flag follows the four fields in Args.
		return []uint8{8, 5, 5, 5}
	case INSTR_LEN:
		return []uint8{8, 3, 5}
	case INSTR_CNT:
		return []uint8{8, 4, 4}
	case INSTR_CON:
		return []uint8{8, 5, 5, 5}
	case INSTR_EXTR, INSTR_INJ:
		return []uint8{4, 4, 4, 4}
	case INSTR_JOIN:
		return []uint8{4, 4, 8}
	case INSTR_SPLT, INSTR_DEL:
		return []uint8{8, 8, 4, 4}
	case INSTR_INS:
		return []uint8{8, 4, 4}
	default:
		return []uint8{4, 4}
	}
}

func DecodeBytesOp(r *library.Cursor) (BytesOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return BytesOp{}, err
	}
	if !IsBytesOp(op) {
		return BytesOp{}, ErrUnsupportedInstr
	}
	i := BytesOp{Op: op}
	for k, width := range bytesWidths(op) {
		v, err := r.ReadBits(width)
		if err != nil {
			return BytesOp{}, err
		}
		i.Args[k] = uint8(v)
	}
	if op == INSTR_PUT || op == INSTR_LEN || op == INSTR_CNT || op == INSTR_FILL {
		i.Args[0] %= 16 // upstream RegS::from(u8)
	}
	switch op {
	case INSTR_PUT:
		i.Data, i.Cutoff, err = r.ReadData()
	case INSTR_FILL:
		flag, readErr := r.ReadBits(1)
		i.Cutoff, err = flag != 0, readErr
	case INSTR_CON:
		_, err = r.ReadBits(1) // reserved bit ignored by upstream decoder
	case INSTR_JOIN:
		i.Args[2] %= 16
	case INSTR_SPLT:
		i.Args[1] %= 16
	}
	return i, err
}

func (i BytesOp) Encode(w *library.Cursor) error {
	if !IsBytesOp(i.Op) {
		return ErrUnsupportedInstr
	}
	for k, width := range bytesWidths(i.Op) {
		if uint16(i.Args[k]) >= uint16(1)<<width {
			return library.ErrBitWidth
		}
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	for k, width := range bytesWidths(i.Op) {
		if err := w.WriteBits(uint32(i.Args[k]), width); err != nil {
			return err
		}
	}
	switch i.Op {
	case INSTR_PUT:
		return w.WriteData(i.Data)
	case INSTR_FILL:
		var flag uint32
		if i.Cutoff {
			flag = 1
		}
		return w.WriteBits(flag, 1)
	case INSTR_CON:
		return w.WriteBits(0, 1)
	}
	return nil
}

func setRegisterCount(regs *reg.CoreRegs, bank reg.RegA, idx uint8, value int, valid bool) {
	width := int(bank.Bytes())
	if !valid || width == 0 || bits.Len(uint(value)) > width*8 {
		regs.St0 = false
		regs.SetN(reg.RegAFRA, uint8(bank), idx, nil)
		return
	}
	encoded := make([]byte, width)
	for i := 0; value != 0; i++ {
		encoded[i] = byte(value)
		value >>= 8
	}
	regs.SetN(reg.RegAFRA, uint8(bank), idx, encoded)
}

func getA16(regs *reg.CoreRegs, index uint8) (int, bool) {
	raw := regs.GetN(reg.RegAFRA, uint8(reg.A16), index)
	if raw == nil {
		return 0, false
	}
	return int(binary.LittleEndian.Uint16(raw)), true
}

func regAR(code uint8) (reg.RegAFR, uint8) {
	if code < 8 {
		return reg.RegAFRA, code
	}
	return reg.RegAFRR, code - 8
}

// conjointFragment follows the two next()-consuming loops in rc.3 Con.
// In particular each loop consumes the first element that breaks it.
func conjointFragment(a, b []byte, n int) (int, int, bool) {
	size := min(len(a), len(b))
	i := 0
	for i < size && a[i] != b[i] {
		i++
	}
	for k := 0; k < n && i < size; k++ {
		for i < size {
			eq := a[i] == b[i]
			i++
			if eq {
				break
			}
		}
		for i < size {
			eq := a[i] == b[i]
			i++
			if !eq {
				break
			}
		}
	}
	if i == size {
		return 0, 0, false
	}
	start := i
	i++
	for i < size && a[i] == b[i] {
		i++
	}
	return start, i - start, true
}

func (i BytesOp) Exec(regs *reg.CoreRegs) ExecStep {
	if !IsBytesOp(i.Op) {
		return ExecStep{Kind: ExecStepFail}
	}
	one, two := i.Args[0], i.Args[1]
	switch i.Op {
	case INSTR_CON:
		one, two = one&15, one>>4
	case INSTR_SPLT, INSTR_INS, INSTR_DEL:
		// Upstream decodes these opcodes but does not implement their actions.
		// They mark failure, clear destination registers, and continue.
		regs.St0 = false
		if i.Op == INSTR_SPLT {
			regs.SetS(i.Args[2], nil)
		}
		dst := i.Args[3]
		if i.Op == INSTR_INS {
			dst = i.Args[2]
		}
		regs.SetS(dst, nil)
		return ExecStep{Kind: ExecStepNext}
	default:
		if one >= 16 {
			return ExecStep{Kind: ExecStepFail}
		}
	}
	a := regs.GetS(one)
	switch i.Op {
	case INSTR_PUT:
		// Missing bytes are an empty value, not an unset register.
		regs.SetS(one, append(make([]byte, 0, len(i.Data)), i.Data...))
		if i.Cutoff {
			regs.St0 = false
		}
	case INSTR_MVS:
		regs.SetS(one, nil)
		regs.SetS(two, a)
	case INSTR_SWP:
		b := regs.GetS(two)
		regs.SetS(one, b)
		regs.SetS(two, a)
	case INSTR_LEN:
		setRegisterCount(regs, reg.RegA(two), i.Args[2], len(a), a != nil)
	case INSTR_CNT:
		value := regs.GetN(reg.RegAFRA, uint8(reg.A8), two)
		valid := a != nil && len(value) == 1
		count := 0
		if valid {
			for _, b := range a {
				if b == value[0] {
					count++
				}
			}
		}
		setRegisterCount(regs, reg.A16, i.Args[2], count, valid)
	case INSTR_EQ:
		b := regs.GetS(two)
		regs.St0 = (a == nil) == (b == nil) && bytes.Equal(a, b)
	case INSTR_CON:
		n, ok := getA16(regs, i.Args[1])
		offset, length, found := 0, 0, false
		if ok && a != nil {
			offset, length, found = conjointFragment(a, regs.GetS(two), n)
		}
		setRegisterCount(regs, reg.A16, i.Args[2], offset, found)
		setRegisterCount(regs, reg.A16, i.Args[3], length, found)
	case INSTR_FIND:
		b := regs.GetS(two)
		valid, count := a != nil && len(b) != 0, 0
		if valid {
			for k := 0; k+len(b) <= len(a); k++ {
				if bytes.Equal(a[k:k+len(b)], b) {
					count++
				}
			}
		}
		setRegisterCount(regs, reg.A16, 0, count, valid)
	case INSTR_REV:
		if a == nil {
			regs.St0 = false
		}
		slices.Reverse(a)
		regs.SetS(two, a)
	case INSTR_EXTR:
		family, kind := regAR(two)
		offset, ok := getA16(regs, i.Args[3])
		if !ok || offset >= len(a) {
			regs.St0 = false
			regs.SetN(family, kind, i.Args[2], nil)
			break
		}
		width := int(family.Bytes(kind))
		if width == 0 {
			return ExecStep{Kind: ExecStepFail}
		}
		end := offset + width
		if end > len(a) {
			regs.St0 = false
			end = len(a)
		}
		value := make([]byte, width)
		copy(value, a[offset:end])
		regs.SetN(family, kind, i.Args[2], value)
	case INSTR_INJ:
		family, kind := regAR(two)
		value := regs.GetN(family, kind, i.Args[2])
		_, ok := getA16(regs, i.Args[3])
		if a == nil || value == nil || !ok {
			regs.St0 = false
			regs.SetN(family, kind, i.Args[2], nil)
			break
		}
		// The pinned Rust input-present branch has no usable result.
		// Do not invent write semantics or recover as a normal instruction.
		return ExecStep{Kind: ExecStepFail}
	case INSTR_JOIN:
		b := regs.GetS(two)
		dst := i.Args[2] & 15
		switch {
		case a == nil || b == nil || len(a)+len(b) > math.MaxUint16:
			regs.St0 = false
			regs.SetS(dst, nil)
		case len(b) == 0:
			regs.SetS(dst, a)
		default:
			// Like INJ, this branch has no usable result in the pinned Rust VM.
			return ExecStep{Kind: ExecStepFail}
		}
	case INSTR_FILL:
		p1 := regs.GetN(reg.RegAFRA, uint8(reg.A16), two)
		p2 := regs.GetN(reg.RegAFRA, uint8(reg.A16), i.Args[2])
		value := regs.GetN(reg.RegAFRA, uint8(reg.A8), i.Args[3])
		if len(p1) != 2 || len(p2) != 2 || len(value) != 1 {
			regs.St0 = false
			break
		}
		start, end := int(binary.LittleEndian.Uint16(p1)), int(binary.LittleEndian.Uint16(p2))
		if start > end {
			regs.St0 = false
			break
		}
		if a == nil {
			a = []byte{}
			regs.SetS(one, a)
		}
		if len(a) <= end && i.Cutoff {
			regs.St0 = false
			break
		}
		if len(a) < end {
			a = append(a, make([]byte, end-len(a))...)
		}
		for k := start; k < end; k++ {
			a[k] = value[0]
		}
		regs.SetS(one, a)
	}
	return ExecStep{Kind: ExecStepNext}
}
