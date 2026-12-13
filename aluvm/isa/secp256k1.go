package isa

import (
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// Secp256k1Op follows rgb-aluvm rc.3 src/isa/{instr,bytecode,exec}.rs
// with the upstream secp256k1 feature enabled.
type Secp256k1Op struct {
	Op        uint8
	ScalarInA bool
	Scalar    uint8
	Src       uint8
	Dst       uint8
}

func IsSecp256k1Op(op uint8) bool { return op >= INSTR_SECP_GEN && op <= INSTR_SECP_NEG }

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
