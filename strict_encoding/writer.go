// Package strict_encoding implements the deterministic binary primitives used
// by RGB strict-encoding 1.0.4. Composite RGB types explicitly call these
// primitives in the same field order as the frozen Rust source.
package strict_encoding

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Upstream-Repository: rgb-protocol/rgb-strict-encoding
// Upstream-Version: 1.0.7
// Upstream-Commit: 2aec07194b83250f9aab86d7fa35c241cb3d2da4
// Upstream-File: rust/src/writer.rs
// Upstream-File-SHA256: 35d1cb92b38229440f86eac235bc5abd4f940e8ee3dc7fa5c9a1198611b59b08
// Translation-Revision: 3

type StreamWriter struct {
	w io.Writer
}

func NewStreamWriter(w io.Writer) *StreamWriter { return &StreamWriter{w: w} }

func (e *StreamWriter) WriteRaw(data []byte) error {
	_, err := e.w.Write(data)
	return err
}

func (e *StreamWriter) U8(v uint8) error { return e.WriteRaw([]byte{v}) }

func (e *StreamWriter) U16(v uint16) error {
	var buf [2]byte
	binary.LittleEndian.PutUint16(buf[:], v)
	return e.WriteRaw(buf[:])
}

func (e *StreamWriter) U24(v uint32) error {
	if v > 0xFFFFFF {
		return ErrOutOfBounds
	}
	return e.WriteRaw([]byte{byte(v), byte(v >> 8), byte(v >> 16)})
}

func (e *StreamWriter) U32(v uint32) error {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	return e.WriteRaw(buf[:])
}

func (e *StreamWriter) U64(v uint64) error {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], v)
	return e.WriteRaw(buf[:])
}

func (e *StreamWriter) Bool(v bool) error {
	if v {
		return e.U8(1)
	}
	return e.U8(0)
}

// Length writes the collection length using the width selected by the
// collection's declared maximum, matching WriteRaw::write_raw_len.
func (e *StreamWriter) Length(length, max uint64) error {
	if length > max {
		return ErrOutOfBounds
	}
	switch {
	case max <= 0xFF:
		return e.U8(uint8(length))
	case max <= 0xFFFF:
		return e.U16(uint16(length))
	case max <= 0xFFFFFF:
		return e.U24(uint32(length))
	case max <= 0xFFFFFFFF:
		return e.U32(uint32(length))
	default:
		return e.U64(length)
	}
}

func (e *StreamWriter) Bytes(data []byte, min, max uint64) error {
	if uint64(len(data)) < min || uint64(len(data)) > max {
		return ErrOutOfBounds
	}
	if err := e.Length(uint64(len(data)), max); err != nil {
		return err
	}
	return e.WriteRaw(data)
}

func (e *StreamWriter) String(value string, min, max uint64) error {
	return e.Bytes([]byte(value), min, max)
}

func (e *StreamWriter) Option(present bool, encode func(*StreamWriter) error) error {
	if !present {
		return e.U8(0)
	}
	if encode == nil {
		return fmt.Errorf("strict encoding option: nil encoder")
	}
	if err := e.U8(1); err != nil {
		return err
	}
	return encode(e)
}
