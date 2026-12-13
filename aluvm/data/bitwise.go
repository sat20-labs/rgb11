package data

import (
	"math/bits"
	"slices"
)

// Integer bitwise primitives from rgb-aluvm rc.3 src/data/bitwise.rs.
type BitOp uint8

const (
	BitAnd BitOp = iota
	BitOr
	BitXor
)

// Bitwise combines the checked u1024 representations and returns the low bytes
// for the original layout. Wider raw registers with high bits set are outside
// the upstream u1024 conversion domain.
func (n *Number) Bitwise(rhs *Number, op BitOp) (*Number, bool) {
	if n == nil || rhs == nil || n.layout != rhs.layout || op > BitXor {
		return nil, false
	}
	limit := min(int(n.layout.Bytes), IntegerArithmeticBits/8)
	for _, operand := range []*Number{n, rhs} {
		for _, b := range operand.value[limit:] {
			if b != 0 {
				return nil, false
			}
		}
	}
	value := make([]byte, len(n.value))
	for i := range limit {
		switch op {
		case BitAnd:
			value[i] = n.value[i] & rhs.value[i]
		case BitOr:
			value[i] = n.value[i] | rhs.value[i]
		case BitXor:
			value[i] = n.value[i] ^ rhs.value[i]
		}
	}
	return &Number{layout: n.layout, value: value}, true
}

func (n *Number) Not() *Number {
	value := n.Bytes()
	for i := range value {
		value[i] = ^value[i]
	}
	return &Number{layout: n.layout, value: value}
}

func (n *Number) ReverseBits() *Number {
	value := n.Bytes()
	slices.Reverse(value)
	for i := range value {
		value[i] = bits.Reverse8(value[i])
	}
	return &Number{layout: n.layout, value: value}
}

// Shift uses the little-endian word and carry ordering in src/isa/exec.rs.
// A-register shifts also have the upstream fixed u1024/i1024 count limit.
func (n *Number) Shift(count uint16, right, arithmetic, rotate, checked1024 bool) *Number {
	size := len(n.value)
	width := size * 8
	distance := int(count)
	var fill byte
	if arithmetic && n.value[size-1]&0x80 != 0 {
		fill = 0xff
	}
	result := make([]byte, size)
	if !rotate && checked1024 && distance >= IntegerArithmeticBits {
		return &Number{layout: n.layout, value: result}
	}
	if rotate {
		distance %= width
	}
	words, sub := distance/8, distance%8
	at := func(i int) byte {
		if rotate {
			i %= size
			if i < 0 {
				i += size
			}
		}
		if i < 0 {
			return 0
		}
		if i >= size {
			if right {
				return fill
			}
			return 0
		}
		return n.value[i]
	}
	for i := range result {
		if right {
			result[i] = at(i+words) >> sub
			if sub != 0 {
				result[i] |= at(i+words+1) << (8 - sub)
			}
		} else {
			result[i] = at(i-words) << sub
			if sub != 0 {
				result[i] |= at(i-words-1) >> (8 - sub)
			}
		}
	}
	return &Number{layout: n.layout, value: result}
}
