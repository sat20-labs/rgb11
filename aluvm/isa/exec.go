package isa

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/sat20-labs/rgb11/aluvm/data"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
	"golang.org/x/crypto/ripemd160"
	"math"
	"math/bits"
	"slices"
)

// Upstream-Repository: rgb-protocol/rgb-aluvm
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 6625d7e33737378f401902dea79145df216971ec
// Upstream-File: src/isa/exec.rs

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

// put instruction family.

func (i PutOp) Exec(regs *reg.CoreRegs) ExecStep {
	family, ok := i.family()
	if !ok {
		return ExecStep{Kind: ExecStepFail}
	}
	if family == reg.RegAFRF {
		if _, supported := reg.RegF(i.Reg).FloatLayout(); !supported {
			return ExecStep{Kind: ExecStepFail}
		}
	}
	switch i.Op {
	case INSTR_CLRA, INSTR_CLRF, INSTR_CLRR:
		regs.SetN(family, i.Reg, i.Index, nil)
	case INSTR_PUTIFA, INSTR_PUTIFR:
		if !regs.SetNIf(family, i.Reg, i.Index, i.Value) {
			regs.St0 = false
		}
	default:
		if !regs.SetN(family, i.Reg, i.Index, i.Value) {
			regs.St0 = false
		}
	}
	return ExecStep{Kind: ExecStepNext}
}

// move instruction family.

func (i MoveOp) Exec(regs *reg.CoreRegs) ExecStep {
	switch i.Op {
	case INSTR_MOV:
		family := reg.RegAFRA
		switch i.SubOp {
		case MovA, DupA, SwpA:
		case MovF, DupF, SwpF:
			if _, supported := reg.RegF(i.SrcReg).FloatLayout(); !supported || i.SrcReg != i.DstReg {
				return ExecStep{Kind: ExecStepFail}
			}
			family = reg.RegAFRF
		case MovR, DupR:
			family = reg.RegAFRR
		default:
			return ExecStep{Kind: ExecStepFail}
		}
		src := regs.GetN(family, i.SrcReg, i.SrcIndex)
		dst := regs.GetN(family, i.DstReg, i.DstIndex)
		regs.SetN(family, i.DstReg, i.DstIndex, src)
		switch i.SubOp {
		case MovA, MovF, MovR:
			regs.SetN(family, i.SrcReg, i.SrcIndex, nil)
		case SwpA, SwpF:
			regs.SetN(family, i.SrcReg, i.SrcIndex, dst)
		}
	case INSTR_CPA, INSTR_CNA, INSTR_CPR:
		family := reg.RegAFRA
		if i.Op == INSTR_CPR {
			family = reg.RegAFRR
		}
		src := regs.GetN(family, i.SrcReg, i.SrcIndex)
		var value []byte
		fits := true
		if number, ok := data.NumberWith(src, data.IntLayout{Bytes: family.Bytes(i.SrcReg)}); ok {
			fits = number.ReshapeUnsigned(data.IntLayout{Bytes: family.Bytes(i.DstReg), Signed: i.Op == INSTR_CNA})
			value = number.Bytes()
		}
		regs.St0 = fits
		regs.SetN(family, i.DstReg, i.DstIndex, value)
	case INSTR_CNF:
		src, srcOK := reg.RegF(i.SrcReg).FloatLayout()
		dst, dstOK := reg.RegF(i.DstReg).FloatLayout()
		if !srcOK || !dstOK {
			return ExecStep{Kind: ExecStepFail}
		}
		value := regs.GetN(reg.RegAFRF, i.SrcReg, i.SrcIndex)
		out, unchanged, usable := src.Reshape(value, dst)
		if !usable {
			return ExecStep{Kind: ExecStepFail}
		}
		regs.St0 = unchanged
		regs.SetN(reg.RegAFRF, i.DstReg, i.DstIndex, out)
	case INSTR_CFA:
		src, ok := reg.RegF(i.SrcReg).FloatLayout()
		if !ok {
			return ExecStep{Kind: ExecStepFail}
		}
		value := regs.GetN(reg.RegAFRF, i.SrcReg, i.SrcIndex)
		out, exact, usable := src.ToInt(value, data.IntLayout{Bytes: reg.RegA(i.DstReg).Bytes()})
		if !usable {
			return ExecStep{Kind: ExecStepFail}
		}
		regs.St0 = exact
		regs.SetN(reg.RegAFRA, i.DstReg, i.DstIndex, out)
	default:
		// CAF is deliberately unsupported. rc.3 has no integer-to-float
		// Number::reshape case and panics on a present operand.
		return ExecStep{Kind: ExecStepFail}
	}
	return ExecStep{Kind: ExecStepNext}
}

// cmp instruction family.

// compareIntegers mirrors Number::cmp for equal-width integer layouts.
func compareIntegers(a, b []byte, signed bool) int {
	if signed {
		negA, negB := a[len(a)-1]&0x80 != 0, b[len(b)-1]&0x80 != 0
		if negA != negB {
			if negA {
				return -1
			}
			return 1
		}
	}
	for k := len(a) - 1; k >= 0; k-- {
		if a[k] != b[k] {
			if a[k] < b[k] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func (i CmpOp) Exec(regs *reg.CoreRegs) ExecStep {
	switch i.Op {
	case INSTR_LGT:
		if i.SubOp >= 2 {
			return i.execFloatCompare(regs)
		}
		a := regs.GetN(reg.RegAFRA, i.Reg, i.Index1)
		b := regs.GetN(reg.RegAFRA, i.Reg, i.Index2)
		if a == nil || b == nil {
			regs.St0 = false
		} else {
			cmp := compareIntegers(a, b, SignFlag(i.Flag) == SignFlagSigned)
			regs.St0 = (i.SubOp == 0 && cmp > 0) || (i.SubOp == 1 && cmp < 0)
		}
	case INSTR_CMP:
		family := reg.RegAFRR
		switch i.SubOp {
		case 0, 3:
		case 1:
			family = reg.RegAFRA
		case 2:
			return i.execFloatCompare(regs)
		default:
			return ExecStep{Kind: ExecStepFail}
		}
		a := regs.GetN(family, i.Reg, i.Index1)
		b := regs.GetN(family, i.Reg, i.Index2)
		if i.SubOp == 0 {
			if a == nil || b == nil {
				regs.St0 = false
			} else {
				cmp := compareIntegers(a, b, false)
				regs.St0 = (i.Flag == 0 && cmp > 0) || (i.Flag == 1 && cmp < 0)
			}
		} else if a == nil || b == nil {
			// get_n2 returns None when either input is absent.
			regs.St0 = NoneEqFlag(i.Flag) == NoneEqFlagEqual
		} else {
			regs.St0 = bytes.Equal(a, b)
		}
	case INSTR_IFZA, INSTR_IFZR, INSTR_IFNA, INSTR_IFNR:
		family := reg.RegAFRA
		if i.Op == INSTR_IFZR || i.Op == INSTR_IFNR {
			family = reg.RegAFRR
		}
		n := regs.GetN(family, i.Reg, i.Index1)
		if i.Op == INSTR_IFNA || i.Op == INSTR_IFNR {
			regs.St0 = n == nil
		} else {
			regs.St0 = n != nil
			for _, b := range n {
				if b != 0 {
					regs.St0 = false
					break
				}
			}
		}
	case INSTR_ST:
		if i.Reg >= 8 || i.Index1 >= 8 || i.Flag >= 4 {
			return ExecStep{Kind: ExecStepFail}
		}
		value := regs.GetN(reg.RegAFRA, i.Reg, i.Index1)
		var status byte
		if regs.St0 {
			status = 1
		}
		if value == nil || MergeFlag(i.Flag) == MergeFlagSet {
			value = make([]byte, reg.RegA(i.Reg).Bytes())
			value[0] = status
		} else {
			switch MergeFlag(i.Flag) {
			case MergeFlagAdd:
				for n := range value {
					r := uint16(value[n]) + uint16(status)
					value[n], status = byte(r), byte(r>>8)
				}
				if status != 0 {
					for n := range value {
						value[n] = 0xff
					}
					regs.St0 = false
				}
			case MergeFlagAnd:
				value[0] &= status
				clear(value[1:])
			case MergeFlagOr:
				value[0] |= status
			}
		}
		regs.SetN(reg.RegAFRA, i.Reg, i.Index1, value)
	case INSTR_STINV:
		regs.St0 = !regs.St0
	default:
		return ExecStep{Kind: ExecStepFail}
	}
	return ExecStep{Kind: ExecStepNext}
}

func (i CmpOp) execFloatCompare(regs *reg.CoreRegs) ExecStep {
	layout, supported := reg.RegF(i.Reg).FloatLayout()
	if !supported || i.Flag > 1 || i.SubOp > 3 {
		return ExecStep{Kind: ExecStepFail}
	}
	left := regs.GetN(reg.RegAFRF, i.Reg, i.Index1)
	right := regs.GetN(reg.RegAFRF, i.Reg, i.Index2)
	order, present := layout.Compare(left, right, FloatEqFlag(i.Flag) == FloatEqFlagRounding)
	if i.Op == INSTR_CMP {
		regs.St0 = present && order == 0
	} else {
		regs.St0 = present && (i.SubOp == 2 && order > 0 || i.SubOp == 3 && order < 0)
	}
	return ExecStep{Kind: ExecStepNext}
}

// arithmetic instruction family.

func (i ArithmeticOp) Exec(regs *reg.CoreRegs) ExecStep {
	if !IsArithmeticOp(i.Op) {
		return ExecStep{Kind: ExecStepFail}
	}
	if i.Float {
		layout, ok := reg.RegF(i.Reg).FloatLayout()
		if !ok || i.Op > INSTR_DIV {
			return ExecStep{Kind: ExecStepFail}
		}
		left := regs.GetN(reg.RegAFRF, i.Reg, i.Src)
		right := regs.GetN(reg.RegAFRF, i.Reg, i.Dst)
		out := layout.Calculate(data.FloatOp(i.Op-INSTR_ADD), data.RoundingFlag(i.Flags), left, right)
		regs.St0 = regs.SetN(reg.RegAFRF, i.Reg, i.Dst, out)
		return ExecStep{Kind: ExecStepNext}
	}
	if i.Op > INSTR_DIV {
		if (i.Op == INSTR_NEG || i.Op == INSTR_ABS) && i.Reg >= 8 {
			return i.execFloatSign(regs)
		}
		return i.execInteger(regs)
	}
	flags := IntFlagsFromU2(i.Flags)
	layout := data.IntLayout{Bytes: reg.RegA(i.Reg).Bytes()}
	left, _ := data.NumberWith(regs.GetN(reg.RegAFRA, i.Reg, i.Src), layout)
	right, _ := data.NumberWith(regs.GetN(reg.RegAFRA, i.Reg, i.Dst), layout)
	var result *data.Number
	var ok bool
	if flags.Signed {
		result, ok = left.IntSigned(right, data.IntOp(i.Op-INSTR_ADD), flags.Wrap)
	} else {
		result, ok = left.IntUnsigned(right, data.IntOp(i.Op-INSTR_ADD), flags.Wrap)
	}
	if !ok {
		regs.SetN(reg.RegAFRA, i.Reg, i.Dst, nil)
		regs.St0 = false
	} else {
		regs.St0 = regs.SetN(reg.RegAFRA, i.Reg, i.Dst, result.Bytes())
	}
	return ExecStep{Kind: ExecStepNext}
}

// execInteger handles the integer forms of STP, NEG, ABS and REM.
func (i ArithmeticOp) execInteger(regs *reg.CoreRegs) ExecStep {
	kind := i.Reg
	slot := regs.GetN(reg.RegAFRA, kind, i.Dst)
	switch i.Op {
	case INSTR_ABS:
		// Upstream integer registers have unsigned layouts and count as positive.
		regs.St0 = slot != nil
	case INSTR_NEG:
		// Number::applying_sign is undefined for unsigned layouts.
		regs.St0 = regs.SetN(reg.RegAFRA, kind, i.Dst, nil)
	case INSTR_STP:
		var out []byte
		// Negating the immediate -128 overflows i8 in upstream's debug build.
		if slot != nil && i.Step != -128 {
			layout := data.IntLayout{Bytes: uint16(len(slot))}
			a, _ := data.NumberWith(slot, layout)
			step := make([]byte, len(slot))
			op := data.IntAdd
			if i.Step < 0 {
				op, step[0] = data.IntSub, uint8(-i.Step)
			} else {
				step[0] = uint8(i.Step)
			}
			b, _ := data.NumberWith(step, layout)
			if result, ok := a.IntUnsigned(b, op, false); ok {
				out = result.Bytes()
			}
		}
		regs.St0 = regs.SetN(reg.RegAFRA, kind, i.Dst, out)
	case INSTR_REM:
		first := regs.GetN(reg.RegAFRA, kind, i.Src)
		second := regs.GetN(reg.RegAFRA, i.Reg2, i.Dst)
		// Upstream does not implement remainders for unsigned layouts >128 bits.
		if len(first) > 16 || len(second) > 16 {
			return ExecStep{Kind: ExecStepFail}
		}
		a, _ := data.NumberWith(first, data.IntLayout{Bytes: uint16(len(first))})
		b, _ := data.NumberWith(second, data.IntLayout{Bytes: uint16(len(second))})
		regs.St0 = regs.SetN(reg.RegAFRA, i.Reg2, i.Dst, a.Rem(b))
	}
	return ExecStep{Kind: ExecStepNext}
}

func (i ArithmeticOp) execFloatSign(regs *reg.CoreRegs) ExecStep {
	// The RegAF u4 encoding uses codes 8..15 for floating registers.
	kind := i.Reg - 8
	layout, supported := reg.RegF(kind).FloatLayout()
	if !supported {
		return ExecStep{Kind: ExecStepFail}
	}
	value := regs.GetN(reg.RegAFRF, kind, i.Dst)
	var out []byte
	if i.Op == INSTR_NEG {
		out = layout.Neg(value)
	} else {
		out = layout.Abs(value)
	}
	regs.St0 = regs.SetN(reg.RegAFRF, kind, i.Dst, out)
	return ExecStep{Kind: ExecStepNext}
}

// bitwise instruction family.

func (i BitwiseOp) Exec(regs *reg.CoreRegs) ExecStep {
	if !IsBitwiseOp(i.Op) {
		return ExecStep{Kind: ExecStepFail}
	}
	if i.Op == INSTR_SHF || i.Op == INSTR_SHC {
		return i.execShift(regs)
	}
	family, kind := reg.RegAFRA, i.Reg
	switch {
	case i.Op == INSTR_REVR:
		family = reg.RegAFRR
	case i.Op != INSTR_REVA && kind >= 8:
		family, kind = reg.RegAFRR, kind-8
	}
	layout := data.IntLayout{Bytes: family.Bytes(kind)}
	left, _ := data.NumberWith(regs.GetN(family, kind, i.Src1), layout)
	switch i.Op {
	case INSTR_AND, INSTR_OR, INSTR_XOR:
		right, _ := data.NumberWith(regs.GetN(family, kind, i.Src2), layout)
		if left == nil || right == nil {
			regs.SetN(family, kind, i.Dst, nil)
			break
		}
		result, ok := left.Bitwise(right, data.BitOp(i.Op-INSTR_AND))
		if !ok {
			return ExecStep{Kind: ExecStepFail}
		}
		regs.SetN(family, kind, i.Dst, result.Bytes())
	case INSTR_NOT:
		if left != nil {
			regs.SetN(family, kind, i.Src1, left.Not().Bytes())
		}
	case INSTR_REVA, INSTR_REVR:
		if left != nil {
			regs.SetN(family, kind, i.Src1, left.ReverseBits().Bytes())
		}
	}
	return ExecStep{Kind: ExecStepNext}
}

func (i BitwiseOp) execShift(regs *reg.CoreRegs) ExecStep {
	family, kind := reg.RegAFRA, i.Reg
	if kind >= 8 {
		family, kind = reg.RegAFRR, kind-8
	}
	shiftKind := reg.A8
	if i.ShiftA16 {
		shiftKind = reg.A16
	}
	countBytes := regs.GetN(reg.RegAFRA, uint8(shiftKind), i.Src1)
	layout := data.IntLayout{Bytes: family.Bytes(kind)}
	raw := regs.GetN(family, kind, i.Dst)
	number, ok := data.NumberWith(raw, layout)
	rotate := i.Op == INSTR_SHC
	// A left/rotate records the source's edge bit even for a missing shift.
	// A right only records it when operands are present; R treats an unset
	// shift as zero and leaves the status alone if no destination is set.
	if !ok || (family == reg.RegAFRA && countBytes == nil) {
		if family == reg.RegAFRA {
			if !i.Right || rotate {
				regs.St0 = ok && shiftEdgeBit(raw, i.Right)
			}
			regs.SetN(family, kind, i.Dst, nil)
		}
		return ExecStep{Kind: ExecStepNext}
	}
	regs.St0 = shiftEdgeBit(raw, i.Right)
	var count uint16
	if len(countBytes) == 1 {
		count = uint16(countBytes[0])
	}
	if len(countBytes) == 2 {
		count = binary.LittleEndian.Uint16(countBytes)
	}
	result := number.Shift(count, i.Right, i.Signed, rotate, family == reg.RegAFRA)
	regs.SetN(family, kind, i.Dst, result.Bytes())
	return ExecStep{Kind: ExecStepNext}
}

func shiftEdgeBit(raw []byte, right bool) bool {
	if right {
		return raw[0]&1 != 0
	}
	return raw[len(raw)-1]&0x80 != 0
}

// bytes instruction family.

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

// digest instruction family.

func (i DigestOp) Exec(regs *reg.CoreRegs) ExecStep {
	value := regs.GetS(i.Src)
	var hash []byte
	var target reg.RegR
	switch i.Op {
	case INSTR_RIPEMD:
		target = reg.R160
		if value != nil {
			h := ripemd160.New()
			_, _ = h.Write(value)
			hash = h.Sum(nil)
			slices.Reverse(hash)
		}
	case INSTR_SHA256:
		target = reg.R256
		if value != nil {
			digest := sha256.Sum256(value)
			hash = digest[:]
		}
	case INSTR_SHA512:
		target = reg.R512
		if value != nil {
			digest := sha512.Sum512(value)
			hash = digest[:]
		}
	default:
		return ExecStep{Kind: ExecStepFail}
	}
	regs.SetN(reg.RegAFRR, uint8(target), i.Dst, hash)
	if value == nil {
		regs.St0 = false
	}
	return ExecStep{Kind: ExecStepNext}
}

// secp256k1 instruction family.

// The upstream scalar registers are little endian; btcec's SetBytes takes
// big endian and reports when the input would otherwise be reduced modulo n.
func secpScalar(value []byte) (btcec.ModNScalar, bool) {
	var scalar btcec.ModNScalar
	var encoded [32]byte
	if len(value) != len(encoded) {
		return scalar, false
	}
	for pos, b := range value {
		encoded[len(encoded)-1-pos] = b
	}
	ok := scalar.SetBytes(&encoded) == 0 && !scalar.IsZero()
	return scalar, ok
}

// R512 points use uncompressed X || Y in big endian, without the 0x04
// serialization prefix. This differs from the scalar register byte order.
func secpPoint(value []byte) (btcec.JacobianPoint, bool) {
	var point btcec.JacobianPoint
	var encoded [65]byte
	if len(value) != len(encoded)-1 {
		return point, false
	}
	encoded[0] = 4
	copy(encoded[1:], value)
	key, err := btcec.ParsePubKey(encoded[:])
	if err != nil {
		return point, false
	}
	key.AsJacobian(&point)
	return point, true
}

// Exec applies ordinary public curve operations in the standalone VM. The
// btcec operations below are not constant-time: all operands must be public
// script data. Do not use this path for wallet private keys or secret scalars.
// Like upstream, failure clears the destination, leaves st0 unchanged, and
// continues.
func (i Secp256k1Op) Exec(regs *reg.CoreRegs) ExecStep {
	if !IsSecp256k1Op(i.Op) || !i.validOperands() {
		return ExecStep{Kind: ExecStepFail}
	}
	const r512 = uint8(reg.R512)
	var result btcec.JacobianPoint
	switch i.Op {
	case INSTR_SECP_GEN:
		scalar, ok := secpScalar(regs.GetN(reg.RegAFRR, uint8(reg.R256), i.Src))
		if ok {
			btcec.ScalarBaseMultNonConst(&scalar, &result)
		}
	case INSTR_SECP_MUL:
		family, kind := reg.RegAFRR, uint8(reg.R256)
		if i.ScalarInA {
			family, kind = reg.RegAFRA, uint8(reg.A256)
		}
		scalar, scalarOK := secpScalar(regs.GetN(family, kind, i.Scalar))
		if scalarOK {
			point, pointOK := secpPoint(regs.GetN(reg.RegAFRR, r512, i.Src))
			if pointOK {
				btcec.ScalarMultNonConst(&scalar, &point, &result)
			}
		}
	case INSTR_SECP_ADD:
		src, srcOK := secpPoint(regs.GetN(reg.RegAFRR, r512, i.Src))
		if srcOK {
			dst, dstOK := secpPoint(regs.GetN(reg.RegAFRR, r512, i.Dst))
			if dstOK {
				btcec.AddNonConst(&src, &dst, &result)
			}
		}
	case INSTR_SECP_NEG:
		if point, ok := secpPoint(regs.GetN(reg.RegAFRR, r512, i.Src)); ok {
			point.Y.Normalize().Negate(1).Normalize()
			result = point
		}
	}

	var output []byte
	if !result.Z.IsZero() {
		result.ToAffine()
		output = btcec.NewPublicKey(&result.X, &result.Y).SerializeUncompressed()[1:]
	}
	regs.SetN(reg.RegAFRR, r512, i.Dst, output)
	return ExecStep{Kind: ExecStepNext}
}
