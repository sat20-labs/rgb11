package data

import (
	"bytes"
	"testing"
)

func TestIntUnsignedOverflowBeforeWidthWrap(t *testing.T) {
	layout := IntLayout{Bytes: 128}
	max, _ := NumberWith(bytes.Repeat([]byte{0xff}, 128), layout)
	one := make([]byte, 128)
	one[0] = 1
	unit, _ := NumberWith(one, layout)
	if got, ok := max.IntUnsigned(unit, IntAdd, true); ok || got != nil {
		t.Fatal("1024-bit checked add must fail before width wrapping")
	}
	layout = IntLayout{Bytes: 1}
	top, _ := NumberWith([]byte{0xff}, layout)
	bottom, _ := NumberWith([]byte{1}, layout)
	if got, ok := top.IntUnsigned(bottom, IntAdd, true); !ok || !got.IsZero() {
		t.Fatal("a representable intermediate should wrap at the destination size")
	}
}

func TestIntSignedOverflowBeforeWidthWrap(t *testing.T) {
	layout := IntLayout{Bytes: 128}
	maximum := bytes.Repeat([]byte{0xff}, 128)
	maximum[127] = 0x7f
	max, _ := NumberWith(maximum, layout)
	one := make([]byte, 128)
	one[0] = 1
	unit, _ := NumberWith(one, layout)
	if got, ok := max.IntSigned(unit, IntAdd, true); ok || got != nil {
		t.Fatal("1024-bit checked signed add must fail before width wrapping")
	}
	minimum := make([]byte, 128)
	minimum[127] = 0x80
	min, _ := NumberWith(minimum, layout)
	negativeOne, _ := NumberWith(bytes.Repeat([]byte{0xff}, 128), layout)
	if got, ok := min.IntSigned(negativeOne, IntDiv, true); ok || got != nil {
		t.Fatal("minimum divided by -1 must fail")
	}
}
