package strict_encoding

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// Upstream-Repository: rgb-protocol/rgb-strict-encoding
// Upstream-Version: 1.0.7
// Upstream-Commit: 2aec07194b83250f9aab86d7fa35c241cb3d2da4
// Upstream-File: rust/src/reader.rs
// Upstream-File-SHA256: a7d555d7b7aa3364ef33a8985c0d96b4fc242e58cead0072c588f1f69f6ba83b
// Translation-Revision: 3

type StreamReader struct {
	r io.Reader
}

func NewStreamReader(r io.Reader) *StreamReader { return &StreamReader{r: r} }

// ReadRaw reads exactly size bytes without allocating the entire declared size up front.
// Upstream: rgb-strict-encoding 1.0.7, rust/src/reader.rs (StreamReader::read_raw).
// Go uses a signed length for io.LimitReader, and slice lengths must fit int.
func (d *StreamReader) ReadRaw(size uint64) ([]byte, error) {
	if size > uint64(^uint(0)>>1) {
		return nil, ErrOutOfBounds
	}
	const preallocBudget = 1 << 16
	// Small reads stay on ReadFull: it avoids growing a buffer for scalar
	// fields without allocating beyond the official preallocation bound.
	if size <= 4096 {
		b := make([]byte, int(size))
		_, err := io.ReadFull(d.r, b)
		if err != nil {
			return nil, rawReadError(err)
		}
		return b, nil
	}
	var buf bytes.Buffer
	buf.Grow(int(min(size, preallocBudget)))
	if _, err := buf.ReadFrom(io.LimitReader(d.r, int64(size))); err != nil {
		return nil, rawReadError(err)
	}
	if uint64(buf.Len()) != size {
		return nil, ErrUnexpectedEOF
	}
	return buf.Bytes(), nil
}

func rawReadError(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrUnexpectedEOF
	}
	return err
}

func (d *StreamReader) U8() (uint8, error) {
	buf, err := d.ReadRaw(1)
	if err != nil {
		return 0, err
	}
	return buf[0], nil
}

func (d *StreamReader) U16() (uint16, error) {
	buf, err := d.ReadRaw(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(buf), nil
}

func (d *StreamReader) U24() (uint32, error) {
	buf, err := d.ReadRaw(3)
	if err != nil {
		return 0, err
	}
	return uint32(buf[0]) | uint32(buf[1])<<8 | uint32(buf[2])<<16, nil
}

func (d *StreamReader) U32() (uint32, error) {
	buf, err := d.ReadRaw(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(buf), nil
}

func (d *StreamReader) U64() (uint64, error) {
	buf, err := d.ReadRaw(8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(buf), nil
}

func (d *StreamReader) Bool() (bool, error) {
	v, err := d.U8()
	if err != nil {
		return false, err
	}
	switch v {
	case 0:
		return false, nil
	case 1:
		return true, nil
	default:
		return false, ErrInvalidBool
	}
}

func (d *StreamReader) Length(max uint64) (uint64, error) {
	var value uint64
	var err error
	switch {
	case max <= 0xFF:
		var v uint8
		v, err = d.U8()
		value = uint64(v)
	case max <= 0xFFFF:
		var v uint16
		v, err = d.U16()
		value = uint64(v)
	case max <= 0xFFFFFF:
		var v uint32
		v, err = d.U24()
		value = uint64(v)
	case max <= 0xFFFFFFFF:
		var v uint32
		v, err = d.U32()
		value = uint64(v)
	default:
		value, err = d.U64()
	}
	if err != nil {
		return 0, err
	}
	if value > max {
		return 0, ErrOutOfBounds
	}
	return value, nil
}

func (d *StreamReader) Bytes(min, max uint64) ([]byte, error) {
	length, err := d.Length(max)
	if err != nil {
		return nil, err
	}
	if length < min {
		return nil, ErrOutOfBounds
	}
	return d.ReadRaw(length)
}

func (d *StreamReader) String(min, max uint64) (string, error) {
	b, err := d.Bytes(min, max)
	return string(b), err
}

func (d *StreamReader) Option(decode func(*StreamReader) error) (bool, error) {
	tag, err := d.U8()
	if err != nil {
		return false, err
	}
	switch tag {
	case 0:
		return false, nil
	case 1:
		if decode == nil {
			return false, ErrInvalidOptionTag
		}
		return true, decode(d)
	default:
		return false, ErrInvalidOptionTag
	}
}
