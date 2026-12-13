package data

import (
	"math/big"
	"slices"
)

// Upstream src/data/arithm.rs computes unsigned operations with checked
// u1024 arithmetic before applying the destination register width. Wrapping
// permits narrowing but does not override a failed checked u1024 operation.
type IntOp uint8

const (
	IntAdd IntOp = iota
	IntSub
	IntMul
	IntDiv
)

func (n *Number) uint1024() *big.Int {
	value := n.Bytes()
	slices.Reverse(value)
	return new(big.Int).SetBytes(value)
}

func (n *Number) IntUnsigned(rhs *Number, op IntOp, wrap bool) (*Number, bool) {
	if rhs == nil || n == nil || n.layout != rhs.layout || n.layout.Signed ||
		int(n.layout.Bytes)*8 > IntegerArithmeticBits {
		return nil, false
	}
	a, b := n.uint1024(), rhs.uint1024()
	result := new(big.Int)
	switch op {
	case IntAdd:
		result.Add(a, b)
	case IntSub:
		result.Sub(a, b)
	case IntMul:
		result.Mul(a, b)
	case IntDiv:
		if b.Sign() == 0 {
			return nil, false
		}
		result.Quo(a, b)
		wrap = false
	default:
		return nil, false
	}
	if result.Sign() < 0 || result.BitLen() > IntegerArithmeticBits ||
		(!wrap && result.BitLen() > int(n.layout.Bytes)*8) {
		return nil, false
	}
	value := result.Bytes()
	slices.Reverse(value)
	dest := make([]byte, int(n.layout.Bytes))
	copy(dest, value)
	return &Number{layout: n.layout, value: dest}, true
}

// signed1024 sign-extends from the source register's sign byte, matching the
// upstream Number-to-i1024 conversion. It does not treat the register as an
// already-extended unsigned magnitude.
func (n *Number) signed1024() *big.Int {
	value := n.uint1024()
	if n.value[len(n.value)-1]&0x80 != 0 {
		modulus := new(big.Int).Lsh(big.NewInt(1), uint(n.layout.Bytes)*8)
		value.Sub(value, modulus)
	}
	return value
}

func (n *Number) IntSigned(rhs *Number, op IntOp, wrap bool) (*Number, bool) {
	if rhs == nil || n == nil || n.layout != rhs.layout || int(n.layout.Bytes)*8 > IntegerArithmeticBits {
		return nil, false
	}
	a, b := n.signed1024(), rhs.signed1024()
	result := new(big.Int)
	switch op {
	case IntAdd:
		result.Add(a, b)
	case IntSub:
		result.Sub(a, b)
	case IntMul:
		result.Mul(a, b)
	case IntDiv:
		if b.Sign() == 0 {
			return nil, false
		}
		if wrap {
			result.Div(a, b)
		} else {
			result.Quo(a, b)
		}
		wrap = false
	default:
		return nil, false
	}
	bitLen := result.BitLen() + 1
	if result.Sign() < 0 {
		complement := new(big.Int).Neg(result)
		bitLen = complement.Sub(complement, big.NewInt(1)).BitLen() + 1
	}
	width := int(n.layout.Bytes) * 8
	if bitLen > IntegerArithmeticBits || (!wrap && bitLen > width) {
		return nil, false
	}
	modulus := new(big.Int).Lsh(big.NewInt(1), uint(width))
	value := result.Mod(result, modulus).Bytes()
	slices.Reverse(value)
	dest := make([]byte, int(n.layout.Bytes))
	copy(dest, value)
	return &Number{layout: IntLayout{Signed: true, Bytes: n.layout.Bytes}, value: dest}, true
}

// Rem implements the i128 remainder branch used by unsigned A registers.
// Like the upstream integer conversion, the i128 operands are sign extended;
// assigning the result to the A register retains the destination-width bytes.
func (n *Number) Rem(rhs *Number) []byte {
	if n == nil || rhs == nil || n.layout.Signed || rhs.layout.Signed ||
		n.layout.Bytes > 16 || rhs.layout.Bytes > 16 || rhs.IsZero() {
		return nil
	}
	v := new(big.Int).Rem(n.signed1024(), rhs.signed1024())
	modulus := new(big.Int).Lsh(big.NewInt(1), uint(rhs.layout.Bytes)*8)
	result := v.Mod(v, modulus).Bytes()
	slices.Reverse(result)
	out := make([]byte, rhs.layout.Bytes)
	copy(out, result)
	return out
}
