package data

import (
	"cmp"
	"encoding/binary"
	"math/big"
)

// FloatLayout follows the binary32 and binary64 layouts in rgb-aluvm
// rc.3 src/data/number.rs. No other IEEE register layout is handled here.
type FloatLayout uint8

const (
	IeeeSingle FloatLayout = 4
	IeeeDouble FloatLayout = 5
)

// RoundingFlag is the official two-bit floating-point rounding mode.
type RoundingFlag uint8

const (
	TowardsZero RoundingFlag = iota
	TowardsNearest
	Floor
	Ceil
)

type FloatOp uint8

const (
	FloatAdd FloatOp = iota
	FloatSub
	FloatMul
	FloatDiv
)

type ieeeFloat struct {
	fraction, exponent uint
}

func (l FloatLayout) format() (ieeeFloat, bool) {
	switch l {
	case IeeeSingle:
		return ieeeFloat{fraction: 23, exponent: 8}, true
	case IeeeDouble:
		return ieeeFloat{fraction: 52, exponent: 11}, true
	default:
		return ieeeFloat{}, false
	}
}

func (f ieeeFloat) signMask() uint64     { return uint64(1) << (f.fraction + f.exponent) }
func (f ieeeFloat) exponentMask() uint64 { return (uint64(1) << f.exponent) - 1 }
func (f ieeeFloat) fractionMask() uint64 { return (uint64(1) << f.fraction) - 1 }
func (f ieeeFloat) bias() int            { return int(f.exponentMask() >> 1) }
func (f ieeeFloat) bytes() int           { return int((1 + f.fraction + f.exponent) / 8) }

func (f ieeeFloat) read(value []byte) (uint64, bool) {
	if len(value) != f.bytes() {
		return 0, false
	}
	if f.bytes() == 4 {
		return uint64(binary.LittleEndian.Uint32(value)), true
	}
	return binary.LittleEndian.Uint64(value), true
}

func (f ieeeFloat) encode(value uint64) []byte {
	if f.bytes() == 4 {
		return binary.LittleEndian.AppendUint32(nil, uint32(value))
	}
	return binary.LittleEndian.AppendUint64(nil, value)
}

func (f ieeeFloat) exponentOf(value uint64) uint64 {
	return (value >> f.fraction) & f.exponentMask()
}

func (f ieeeFloat) isSpecial(value uint64) bool { return f.exponentOf(value) == f.exponentMask() }
func (f ieeeFloat) isNaN(value uint64) bool     { return f.isSpecial(value) && value&f.fractionMask() != 0 }
func (f ieeeFloat) isZero(value uint64) bool    { return value&^f.signMask() == 0 }

// RegisterValue matches the official conversion from the stored APFloat to
// MaybeNumber: NaN becomes absent and either zero sign becomes positive zero.
func (l FloatLayout) RegisterValue(value []byte) []byte {
	f, ok := l.format()
	if !ok {
		return nil
	}
	bits, ok := f.read(value)
	if !ok || f.isNaN(bits) {
		return nil
	}
	if f.isZero(bits) {
		bits = 0
	}
	return f.encode(bits)
}

// Compare follows Number::cmp and Number::rounding_cmp in rc.3 arithm.rs.
// Inputs are treated like values read from floating-point registers.
func (l FloatLayout) Compare(left, right []byte, rounding bool) (int, bool) {
	f, ok := l.format()
	if !ok {
		return 0, false
	}
	a, aOK := f.read(left)
	b, bOK := f.read(right)
	if !aOK || !bOK || f.isNaN(a) || f.isNaN(b) {
		return 0, false
	}
	if f.isZero(a) {
		a = 0
	}
	if f.isZero(b) {
		b = 0
	}
	if rounding {
		// Upstream XOR uses significand_pos().end and returns a Number
		// with unsigned u1024 layout, so this is not a tolerance test.
		bit := uint64(1) << f.fraction
		return cmp.Compare(a^bit, b^bit), true
	}
	negativeA, negativeB := a&f.signMask() != 0, b&f.signMask() != 0
	if negativeA != negativeB {
		if negativeA {
			return -1, true
		}
		return 1, true
	}
	if negativeA {
		return cmp.Compare(b, a), true
	}
	return cmp.Compare(a, b), true
}

// Neg and Abs mirror Number's floating sign operation. Signed zeros are
// canonicalized by the register read, and NaN is absent.
func (l FloatLayout) Neg(value []byte) []byte { return l.floatSign(value, true) }
func (l FloatLayout) Abs(value []byte) []byte { return l.floatSign(value, false) }

func (l FloatLayout) floatSign(value []byte, negate bool) []byte {
	f, ok := l.format()
	if !ok {
		return nil
	}
	bits, ok := f.read(value)
	if !ok || f.isNaN(bits) {
		return nil
	}
	sign := f.signMask()
	if !negate || bits&sign != 0 || f.isZero(bits) {
		return f.encode(bits &^ sign)
	}
	return f.encode(bits | sign)
}

func (f ieeeFloat) finiteParts(value uint64) (uint64, int) {
	exponentField := f.exponentOf(value)
	significand := value & f.fractionMask()
	exponent := 1 - f.bias() - int(f.fraction)
	if exponentField != 0 {
		significand |= uint64(1) << f.fraction
		exponent = int(exponentField) - f.bias() - int(f.fraction)
	}
	return significand, exponent
}

func (f ieeeFloat) rational(value uint64) *big.Rat {
	significand, exponent := f.finiteParts(value)
	var numerator, denominator big.Int
	numerator.SetUint64(significand)
	denominator.SetUint64(1)
	if exponent < 0 {
		denominator.Lsh(&denominator, uint(-exponent))
	} else {
		numerator.Lsh(&numerator, uint(exponent))
	}
	if value&f.signMask() != 0 {
		numerator.Neg(&numerator)
	}
	return new(big.Rat).SetFrac(&numerator, &denominator)
}

func floorLog2(numerator, denominator *big.Int) int {
	exp := numerator.BitLen() - denominator.BitLen()
	var shifted big.Int
	if exp >= 0 {
		if shifted.Lsh(denominator, uint(exp)).Cmp(numerator) > 0 {
			exp--
		}
	} else if shifted.Lsh(numerator, uint(-exp)).Cmp(denominator) < 0 {
		exp--
	}
	return exp
}

func incrementFloat(quotient, remainder, divisor *big.Int, negative bool, mode RoundingFlag) bool {
	switch mode {
	case TowardsNearest:
		var twice big.Int
		half := twice.Lsh(remainder, 1).Cmp(divisor)
		return half > 0 || half == 0 && quotient.Bit(0) == 1
	case Floor:
		return negative
	case Ceil:
		return !negative
	default:
		return false
	}
}

func (f ieeeFloat) overflow(sign uint64, mode RoundingFlag) []byte {
	// APFloat returns INEXACT alone when clamping to the largest finite
	// number. The infinity branch additionally reports OVERFLOW.
	negative := sign != 0
	if mode == TowardsZero || mode == Floor && !negative || mode == Ceil && negative {
		largest := (f.exponentMask()-1)<<f.fraction | f.fractionMask()
		return f.encode(sign | largest)
	}
	return nil
}

func (f ieeeFloat) round(value *big.Rat, mode RoundingFlag) []byte {
	if value.Sign() == 0 {
		return f.encode(0)
	}
	negative := value.Sign() < 0
	var sign uint64
	if negative {
		sign = f.signMask()
	}
	var numerator, denominator big.Int
	numerator.Abs(value.Num())
	denominator.Set(value.Denom())
	exponent := floorLog2(&numerator, &denominator)
	if exponent > f.bias() {
		return f.overflow(sign, mode)
	}
	exponent = max(exponent, 1-f.bias())
	shift := int(f.fraction) - exponent
	if shift >= 0 {
		numerator.Lsh(&numerator, uint(shift))
	} else {
		denominator.Lsh(&denominator, uint(-shift))
	}
	var quotient, remainder big.Int
	quotient.QuoRem(&numerator, &denominator, &remainder)
	inexact := remainder.Sign() != 0
	if inexact && incrementFloat(&quotient, &remainder, &denominator, negative, mode) {
		quotient.Add(&quotient, big.NewInt(1))
	}
	hidden := uint64(1) << f.fraction
	significand := quotient.Uint64()
	if significand < hidden {
		// Tininess is tested after rounding. An exact subnormal is OK;
		// an inexact subnormal (including a rounded zero) is UNDERFLOW.
		if inexact {
			return nil
		}
		return f.encode(sign | significand)
	}
	if significand >= 2*hidden {
		if exponent == f.bias() {
			return nil
		}
		exponent++
		significand >>= 1
	}
	return f.encode(sign | uint64(exponent+f.bias())<<f.fraction | (significand & f.fractionMask()))
}

// Calculate implements rc.3's APFloat binary32/binary64 arithmetic. It
// computes finite results as exact rationals and rounds once to the target
// layout, independently of the platform's floating-point mode. The fixed
// input widths bound all integer work. Like upstream MaybeNumber, nil
// denotes an unset value, NaN, or a status other than OK or INEXACT.
func (l FloatLayout) Calculate(op FloatOp, mode RoundingFlag, left, right []byte) []byte {
	f, ok := l.format()
	if !ok || op > FloatDiv || mode > Ceil {
		return nil
	}
	a, aOK := f.read(left)
	b, bOK := f.read(right)
	if !aOK || !bOK || f.isNaN(a) || f.isNaN(b) {
		return nil
	}
	// CoreRegs::get_n canonicalizes negative zero before doing arithmetic.
	if f.isZero(a) {
		a = 0
	}
	if f.isZero(b) {
		b = 0
	}
	if op == FloatSub {
		b ^= f.signMask()
		op = FloatAdd
	}
	aInf, bInf := f.isSpecial(a), f.isSpecial(b)
	infinity := f.exponentMask() << f.fraction
	productSign := (a ^ b) & f.signMask()
	switch op {
	case FloatAdd:
		if aInf {
			if bInf && productSign != 0 {
				return nil
			}
			return f.encode(a)
		}
		if bInf {
			return f.encode(b)
		}
	case FloatMul:
		if aInf || bInf {
			if f.isZero(a) || f.isZero(b) {
				return nil
			}
			return f.encode(productSign | infinity)
		}
	case FloatDiv:
		if aInf && bInf {
			return nil
		}
		if aInf {
			return f.encode(productSign | infinity)
		}
		if f.isZero(b) {
			return nil
		}
		if bInf {
			return f.encode(0)
		}
	}
	num, den := f.rational(a), f.rational(b)
	switch op {
	case FloatAdd:
		num.Add(num, den)
	case FloatMul:
		num.Mul(num, den)
	case FloatDiv:
		num.Quo(num, den)
	}
	return f.round(num, mode)
}
