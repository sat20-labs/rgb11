package data

import (
	"encoding/binary"
	"errors"
	"math"
	"math/big"
	"math/bits"
	"strconv"
)

// ToInt mirrors rc.3 Number::reshape for CFA to the common unsigned A
// registers. APFloat first converts toward zero to a signed i256. The VM then
// copies the low bytes to A without using the second reshape's fit result.
func (from FloatLayout) ToInt(value []byte, to IntLayout) (out []byte, exact, usable bool) {
	source, ok := from.format()
	if !ok || to.Signed || to.Bytes != 1 && to.Bytes != 2 && to.Bytes != 4 && to.Bytes != 8 {
		return nil, false, false
	}
	if value == nil {
		return nil, true, true // MaybeNumber::reshape
	}
	raw, ok := source.read(value)
	if !ok {
		return nil, false, false
	}
	if source.isNaN(raw) {
		return nil, true, true // An F-register NaN is absent.
	}
	low, exact := source.toSigned256Low(raw)
	var encoded [8]byte
	binary.LittleEndian.PutUint64(encoded[:], low)
	return encoded[:to.Bytes], exact, true
}

func (f ieeeFloat) toSigned256Low(value uint64) (uint64, bool) {
	negative := value&f.signMask() != 0
	var saturated uint64 = 0 // Low bits of the minimum i256, -2^255.
	if !negative {
		saturated = ^uint64(0) // Low bits of the maximum i256, 2^255-1.
	}
	if f.isSpecial(value) { // The only remaining special values are infinities.
		return saturated, false
	}
	significand, exponent := f.finiteParts(value)
	low, exact := uint64(0), true
	if exponent < 0 {
		shift := uint(-exponent)
		low = significand >> shift
		exact = low<<shift == significand
	} else {
		width := bits.Len64(significand) + exponent
		// The additional signed boundary is exactly -2^255, not all
		// negative values with a 256-bit magnitude.
		if width > 255 && !(negative && width == 256 && bits.OnesCount64(significand) == 1) {
			return saturated, false
		}
		low = significand << uint(exponent)
	}
	if negative {
		low = -low
	}
	return low, exact
}

// Reshape mirrors the binary32/binary64 float branch of rc.3
// Number::reshape. unchanged is the status written by CNF; usable is false
// when this implementation cannot supply the upstream instruction result.
func (from FloatLayout) Reshape(value []byte, to FloatLayout) (out []byte, unchanged, usable bool) {
	source, sourceOK := from.format()
	target, targetOK := to.format()
	if !sourceOK || !targetOK {
		return nil, false, false
	}
	if value == nil {
		// MaybeNumber::reshape treats an absent input as unchanged.
		return nil, true, true
	}
	raw, ok := source.read(value)
	if !ok {
		return nil, false, false
	}
	if source.isNaN(raw) {
		return nil, true, true
	}
	if source.isZero(raw) {
		return target.encode(0), from == to, true
	}
	if from == to {
		return source.encode(raw), true, true
	}
	if source.isSpecial(raw) {
		// The pinned formatter emits +Inf/-Inf, which its parser does not
		// accept. Rust panics in this branch, so Go stops the VM without
		// creating a converted value or continuing the script.
		return nil, false, false
	}
	decimal := source.apFloatDecimal(raw)
	encoded, err := strconv.ParseFloat(decimal, target.bytes()*8)
	// FromStr uses nearest-even and discards the APFloat numeric status.
	// Finite inputs overflowing the narrower target therefore produce inf.
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return nil, false, false
	}
	var targetBits uint64
	if target.bytes() == 4 {
		targetBits = uint64(math.Float32bits(float32(encoded)))
	} else {
		targetBits = math.Float64bits(encoded)
	}
	if target.isZero(targetBits) {
		targetBits = 0
	}
	return target.encode(targetBits), false, true
}

// apFloatDecimal mirrors the significant digits produced by
// amplify_apfloat 0.3.1's default Display, with an equivalent E exponent
// representation in place of cosmetic decimal point formatting.
func (f ieeeFloat) apFloatDecimal(value uint64) string {
	significand, exp := f.finiteParts(value)
	zeros := bits.TrailingZeros64(significand)
	significand >>= zeros
	exp += zeros
	var decimal, power big.Int
	decimal.SetUint64(significand)
	if exp > 0 {
		decimal.Lsh(&decimal, uint(exp))
		exp = 0
	} else if exp < 0 {
		// N * 2^-k == (N * 5^k) * 10^-k.
		power.Exp(big.NewInt(5), big.NewInt(int64(-exp)), nil)
		decimal.Mul(&decimal, &power)
	}
	precision := 2 + (int(f.fraction)+1)*59/196
	requiredBits := (precision*196 + 58) / 59
	discard := max(decimal.BitLen()-requiredBits, 0) * 59 / 196
	digits := decimal.String()
	digits = digits[:len(digits)-discard]
	exp += discard
	if len(digits) > precision {
		exp += len(digits) - precision
		if digits[precision] >= '5' {
			// Display rounds magnitude half-up, not ties-to-even.
			var leading uint64
			for i := range precision {
				leading = leading*10 + uint64(digits[i]-'0')
			}
			digits = strconv.FormatUint(leading+1, 10)
		} else {
			digits = digits[:precision]
		}
	}
	if value&f.signMask() != 0 {
		digits = "-" + digits
	}
	return digits + "E" + strconv.Itoa(exp)
}
