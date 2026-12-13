package isa

import (
	"errors"
	"github.com/sat20-labs/rgb11/aluvm/library"
)

// Upstream-Repository: rgb-protocol/rgb-aluvm
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 6625d7e33737378f401902dea79145df216971ec
// Upstream-File: src/isa/bytecode.rs

// ControlFlowOp bytecode from rgb-aluvm rc.3 src/isa/bytecode.rs.
var ErrUnsupportedInstr = errors.New("unsupported AluVM instruction")

func IsControlFlowOp(op uint8) bool { return op >= INSTR_FAIL && op <= INSTR_RET }

func DecodeControlFlowOp(r *library.Cursor) (ControlFlowOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return ControlFlowOp{}, err
	}
	i := ControlFlowOp{Op: op}
	switch op {
	case INSTR_FAIL, INSTR_TEST, INSTR_RET:
	case INSTR_JMP, INSTR_JIF, INSTR_ROUTINE:
		i.Pos, err = r.ReadU16()
	case INSTR_CALL, INSTR_EXEC:
		pos, err := r.ReadU16()
		if err != nil {
			return ControlFlowOp{}, err
		}
		lib, err := r.ReadLib()
		return ControlFlowOp{Op: op, Site: library.LibSiteWith(pos, lib)}, err
	default:
		return ControlFlowOp{}, ErrUnsupportedInstr
	}
	return i, err
}

func (i ControlFlowOp) Encode(w *library.Cursor) error {
	if !IsControlFlowOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	switch i.Op {
	case INSTR_JMP, INSTR_JIF, INSTR_ROUTINE:
		return w.WriteBits(uint32(i.Pos), 16)
	case INSTR_CALL, INSTR_EXEC:
		if err := w.WriteBits(uint32(i.Site.Pos), 16); err != nil {
			return err
		}
		return w.WriteLib(i.Site.Lib)
	default:
		return nil
	}
}

// put instruction family.

func DecodePutOp(r *library.Cursor) (PutOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return PutOp{}, err
	}
	i := PutOp{Op: op}
	family, ok := i.family()
	if !ok {
		return PutOp{}, ErrUnsupportedInstr
	}
	kind, err := r.ReadBits(3)
	if err != nil {
		return PutOp{}, err
	}
	index, err := r.ReadBits(5)
	if err != nil {
		return PutOp{}, err
	}
	i.Reg, i.Index = uint8(kind), uint8(index)
	if !i.clears() {
		// Upstream decodes an unreadable numeric operand as an unset value.
		i.Value, _ = r.ReadNumber(family.Bytes(i.Reg))
	}
	return i, nil
}

func (i PutOp) Encode(w *library.Cursor) error {
	family, ok := i.family()
	if !ok {
		return ErrUnsupportedInstr
	}
	if i.Reg >= 8 || i.Index >= 32 {
		return library.ErrBitWidth
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	if err := w.WriteBits(uint32(i.Reg), 3); err != nil {
		return err
	}
	if err := w.WriteBits(uint32(i.Index), 5); err != nil {
		return err
	}
	if i.clears() {
		return nil
	}
	if len(i.Value) != int(family.Bytes(i.Reg)) {
		return ErrPutNoNumber
	}
	return w.WriteNumber(i.Value)
}

// move instruction family.

func DecodeMoveOp(r *library.Cursor) (MoveOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return MoveOp{}, err
	}
	if !IsMoveOp(op) {
		return MoveOp{}, ErrUnsupportedInstr
	}
	first, err := r.ReadBits(3)
	if err != nil {
		return MoveOp{}, err
	}
	srcIndex, err := r.ReadBits(5)
	if err != nil {
		return MoveOp{}, err
	}
	if op == INSTR_MOV {
		dstIndex, err := r.ReadBits(5)
		if err != nil {
			return MoveOp{}, err
		}
		bank, err := r.ReadBits(3)
		return MoveOp{Op: op, SubOp: uint8(first), SrcReg: uint8(bank), SrcIndex: uint8(srcIndex),
			DstReg: uint8(bank), DstIndex: uint8(dstIndex)}, err
	}
	dstReg, err := r.ReadBits(3)
	if err != nil {
		return MoveOp{}, err
	}
	dstIndex, err := r.ReadBits(5)
	return MoveOp{Op: op, SrcReg: uint8(first), SrcIndex: uint8(srcIndex),
		DstReg: uint8(dstReg), DstIndex: uint8(dstIndex)}, err
}

func (i MoveOp) Encode(w *library.Cursor) error {
	if !IsMoveOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if i.SubOp >= 8 || i.SrcReg >= 8 || i.DstReg >= 8 || i.SrcIndex >= 32 || i.DstIndex >= 32 ||
		(i.Op == INSTR_MOV && i.SrcReg != i.DstReg) {
		return library.ErrBitWidth
	}
	first, second, third, fourth := i.SrcReg, i.SrcIndex, i.DstReg, i.DstIndex
	thirdWidth, fourthWidth := uint8(3), uint8(5)
	if i.Op == INSTR_MOV {
		first, third, fourth = i.SubOp, i.DstIndex, i.SrcReg
		thirdWidth, fourthWidth = 5, 3
	}
	for _, field := range []struct{ data, width uint8 }{
		{i.Op, 8}, {first, 3}, {second, 5}, {third, thirdWidth}, {fourth, fourthWidth},
	} {
		if err := w.WriteBits(uint32(field.data), field.width); err != nil {
			return err
		}
	}
	return nil
}

// cmp instruction family.

func cmpWidths(op uint8) []uint8 {
	switch op {
	case INSTR_LGT, INSTR_CMP:
		return []uint8{2, 1, 5, 5, 3}
	case INSTR_ST:
		return []uint8{2, 3, 3}
	case INSTR_STINV:
		return nil
	default:
		return []uint8{3, 5}
	}
}

func DecodeCmpOp(r *library.Cursor) (CmpOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return CmpOp{}, err
	}
	if !IsCmpOp(op) {
		return CmpOp{}, ErrUnsupportedInstr
	}
	var fields [5]uint8
	for i, width := range cmpWidths(op) {
		v, err := r.ReadBits(width)
		if err != nil {
			return CmpOp{}, err
		}
		fields[i] = uint8(v)
	}
	switch op {
	case INSTR_LGT, INSTR_CMP:
		return CmpOp{Op: op, SubOp: fields[0], Flag: fields[1], Index1: fields[2], Index2: fields[3], Reg: fields[4]}, nil
	case INSTR_ST:
		return CmpOp{Op: op, Flag: fields[0], Reg: fields[1], Index1: fields[2]}, nil
	default:
		return CmpOp{Op: op, Reg: fields[0], Index1: fields[1]}, nil
	}
}

func (i CmpOp) Encode(w *library.Cursor) error {
	if !IsCmpOp(i.Op) {
		return ErrUnsupportedInstr
	}
	var fields [5]uint8
	switch i.Op {
	case INSTR_LGT, INSTR_CMP:
		fields = [5]uint8{i.SubOp, i.Flag, i.Index1, i.Index2, i.Reg}
	case INSTR_ST:
		fields = [5]uint8{i.Flag, i.Reg, i.Index1}
	default:
		fields = [5]uint8{i.Reg, i.Index1}
	}
	widths := cmpWidths(i.Op)
	for pos, width := range widths {
		if uint16(fields[pos]) >= uint16(1)<<width {
			return library.ErrBitWidth
		}
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	for pos, width := range widths {
		if err := w.WriteBits(uint32(fields[pos]), width); err != nil {
			return err
		}
	}
	return nil
}

// arithmetic instruction family.

func DecodeArithmeticOp(r *library.Cursor) (ArithmeticOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return ArithmeticOp{}, err
	}
	if !IsArithmeticOp(op) {
		return ArithmeticOp{}, ErrUnsupportedInstr
	}
	i := ArithmeticOp{Op: op}
	fields, err := i.fields()
	if err != nil {
		return ArithmeticOp{}, err
	}
	for _, f := range fields {
		v, err := r.ReadBits(f.width)
		if err != nil {
			return ArithmeticOp{}, err
		}
		*f.value = uint8(v)
	}
	i.Float = i.Float || (op <= INSTR_DIV && i.Reg2 != 0)
	if op <= INSTR_DIV {
		i.Reg2 = 0
	}
	if op == INSTR_STP {
		i.Step, i.Reg2 = int8(i.Reg2), 0
	}
	return i, nil
}

type arithmeticField struct {
	value *uint8
	width uint8
}

func (i *ArithmeticOp) fields() ([]arithmeticField, error) {
	switch i.Op {
	case INSTR_ADD, INSTR_SUB, INSTR_MUL, INSTR_DIV:
		return []arithmeticField{{&i.Reg2, 1}, {&i.Flags, 2}, {&i.Src, 5}, {&i.Dst, 5}, {&i.Reg, 3}}, nil
	case INSTR_NEG, INSTR_ABS:
		return []arithmeticField{{&i.Reg, 4}, {&i.Dst, 4}}, nil
	case INSTR_STP:
		return []arithmeticField{{&i.Reg, 3}, {&i.Dst, 5}, {&i.Reg2, 8}}, nil
	case INSTR_REM:
		return []arithmeticField{{&i.Reg, 3}, {&i.Src, 5}, {&i.Reg2, 3}, {&i.Dst, 5}}, nil
	default:
		return nil, ErrUnsupportedInstr
	}
}

func (i ArithmeticOp) Encode(w *library.Cursor) error {
	if i.Op <= INSTR_DIV {
		i.Reg2 = 0
		if i.Float {
			i.Reg2 = 1
		}
	} else if i.Op == INSTR_STP {
		i.Reg2 = uint8(i.Step)
	}
	fields, err := i.fields()
	if err != nil {
		return err
	}
	for _, f := range fields {
		if uint32(*f.value) >= 1<<f.width {
			return library.ErrBitWidth
		}
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	for _, f := range fields {
		if err := w.WriteBits(uint32(*f.value), f.width); err != nil {
			return err
		}
	}
	return nil
}

// bitwise instruction family.

func bitwiseWidths(op uint8) []uint8 {
	switch op {
	case INSTR_AND, INSTR_OR, INSTR_XOR:
		return []uint8{4, 4, 4, 4}
	case INSTR_NOT:
		return []uint8{4, 4}
	default:
		return []uint8{3, 5}
	}
}

func DecodeBitwiseOp(r *library.Cursor) (BitwiseOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return BitwiseOp{}, err
	}
	if !IsBitwiseOp(op) {
		return BitwiseOp{}, ErrUnsupportedInstr
	}
	if op == INSTR_SHF || op == INSTR_SHC {
		return decodeShift(op, r)
	}
	var fields [4]uint8
	for i, width := range bitwiseWidths(op) {
		v, err := r.ReadBits(width)
		if err != nil {
			return BitwiseOp{}, err
		}
		fields[i] = uint8(v)
	}
	return BitwiseOp{Op: op, Reg: fields[0], Src1: fields[1], Src2: fields[2], Dst: fields[3]}, nil
}

func (i BitwiseOp) Encode(w *library.Cursor) error {
	if !IsBitwiseOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if i.Op == INSTR_SHF || i.Op == INSTR_SHC {
		return i.encodeShift(w)
	}
	values := [4]uint8{i.Reg, i.Src1, i.Src2, i.Dst}
	widths := bitwiseWidths(i.Op)
	for pos, width := range widths {
		if uint16(values[pos]) >= uint16(1)<<width {
			return library.ErrBitWidth
		}
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	for pos, width := range widths {
		if err := w.WriteBits(uint32(values[pos]), width); err != nil {
			return err
		}
	}
	return nil
}

func decodeShift(op uint8, r *library.Cursor) (BitwiseOp, error) {
	right, err := r.ReadBits(1)
	if err != nil {
		return BitwiseOp{}, err
	}
	a2, err := r.ReadBits(1)
	if err != nil {
		return BitwiseOp{}, err
	}
	shift, err := r.ReadBits(5)
	if err != nil {
		return BitwiseOp{}, err
	}
	kind, err := r.ReadBits(4)
	if err != nil {
		return BitwiseOp{}, err
	}
	index, err := r.ReadBits(5)
	if err != nil {
		return BitwiseOp{}, err
	}
	i := BitwiseOp{Op: op, Right: right != 0, ShiftA16: a2 != 0, Reg: uint8(kind), Src1: uint8(shift), Dst: uint8(index)}
	if op == INSTR_SHF && i.Right {
		i.Reg = uint8(kind>>1) + (uint8(kind&1) * 8)
		if kind&1 == 0 {
			i.Signed = shift&16 != 0
			i.Src1 &= 15
		}
	}
	return i, nil
}

func (i BitwiseOp) encodeShift(w *library.Cursor) error {
	if i.Reg >= 16 || i.Src1 >= 32 || i.Dst >= 32 {
		return library.ErrBitWidth
	}
	var right, a2 uint8
	if i.Right {
		right = 1
	}
	if i.ShiftA16 {
		a2 = 1
	}
	shift, kind := i.Src1, i.Reg
	if i.Op == INSTR_SHF && i.Right {
		if i.Reg < 8 {
			if shift >= 16 {
				return library.ErrBitWidth
			}
			kind = i.Reg << 1
			if i.Signed {
				shift |= 16
			}
		} else {
			kind = ((i.Reg - 8) << 1) | 1
		}
	}
	for _, f := range []struct{ bits, width uint8 }{{i.Op, 8}, {right, 1}, {a2, 1}, {shift, 5}, {kind, 4}, {i.Dst, 5}} {
		if err := w.WriteBits(uint32(f.bits), f.width); err != nil {
			return err
		}
	}
	return nil
}

// bytes instruction family.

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

// digest instruction family.

func DecodeDigestOp(r *library.Cursor) (DigestOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return DigestOp{}, err
	}
	if !IsDigestOp(op) {
		return DigestOp{}, ErrUnsupportedInstr
	}
	src, err := r.ReadBits(4)
	if err != nil {
		return DigestOp{}, err
	}
	dst, err := r.ReadBits(4)
	return DigestOp{Op: op, Src: uint8(src), Dst: uint8(dst)}, err
}

func (i DigestOp) Encode(w *library.Cursor) error {
	if !IsDigestOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if i.Src >= 16 || i.Dst >= 16 {
		return library.ErrBitWidth
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	return w.WriteBits(uint32(i.Src|i.Dst<<4), 8)
}

// secp256k1 instruction family.

func DecodeSecp256k1Op(r *library.Cursor) (Secp256k1Op, error) {
	op, err := r.ReadU8()
	if err != nil {
		return Secp256k1Op{}, err
	}
	if !IsSecp256k1Op(op) {
		return Secp256k1Op{}, ErrUnsupportedInstr
	}
	i := Secp256k1Op{Op: op}
	if op == INSTR_SECP_MUL {
		block, err := r.ReadBits(1)
		if err != nil {
			return Secp256k1Op{}, err
		}
		scalar, err := r.ReadBits(5)
		if err != nil {
			return Secp256k1Op{}, err
		}
		i.ScalarInA, i.Scalar = block != 0, uint8(scalar)
	}
	src, err := r.ReadBits(5)
	if err != nil {
		return Secp256k1Op{}, err
	}
	dst, err := r.ReadBits(i.dstWidth())
	if err != nil {
		return Secp256k1Op{}, err
	}
	i.Src, i.Dst = uint8(src), uint8(dst)
	return i, nil
}

func (i Secp256k1Op) dstWidth() uint8 {
	if i.Op == INSTR_SECP_MUL {
		return 5
	}
	return 3
}

func (i Secp256k1Op) validOperands() bool {
	return i.Src < 32 && i.Dst < 1<<i.dstWidth() &&
		(i.Op != INSTR_SECP_MUL || i.Scalar < 32)
}

func (i Secp256k1Op) Encode(w *library.Cursor) error {
	if !IsSecp256k1Op(i.Op) {
		return ErrUnsupportedInstr
	}
	if !i.validOperands() {
		return library.ErrBitWidth
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	if i.Op == INSTR_SECP_MUL {
		var block uint32
		if i.ScalarInA {
			block = 1
		}
		if err := w.WriteBits(block, 1); err != nil {
			return err
		}
		if err := w.WriteBits(uint32(i.Scalar), 5); err != nil {
			return err
		}
	}
	if err := w.WriteBits(uint32(i.Src), 5); err != nil {
		return err
	}
	return w.WriteBits(uint32(i.Dst), i.dstWidth())
}
