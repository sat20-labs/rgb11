package data

import "bytes"

// Integer-only portion of rgb-aluvm 0.11.2-rc.3 src/data/number.rs.
// Multi-width floating-point layouts are deliberately not represented yet.
type IntLayout struct {
	Signed bool
	Bytes  uint16
}

type Number struct {
	layout IntLayout
	value  []byte
}

const IntegerArithmeticBits = 1024

func NumberWith(value []byte, layout IntLayout) (*Number, bool) {
	if layout.Bytes == 0 || len(value) != int(layout.Bytes) {
		return nil, false
	}
	return &Number{layout: layout, value: bytes.Clone(value)}, true
}

func (n *Number) Layout() IntLayout { return n.layout }
func (n *Number) Bytes() []byte     { return bytes.Clone(n.value) }

func (n *Number) IsZero() bool {
	for _, b := range n.value {
		if b != 0 {
			return false
		}
	}
	return true
}

// ReshapeUnsigned matches the integer branch of Number::reshape with an
// unsigned source. It returns the truncated bytes even when it reports loss.
func (n *Number) ReshapeUnsigned(to IntLayout) bool {
	size := int(to.Bytes)
	fits := true
	for _, b := range n.value[min(size, len(n.value)):] {
		if b != 0 {
			fits = false
			break
		}
	}
	value := make([]byte, size)
	copy(value, n.value)
	n.value, n.layout = value, to
	return fits
}
