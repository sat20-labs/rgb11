package library

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

// Port of rgb-aluvm 0.11.2-rc.3, src/library/cursor.rs.
// SPDX-License-Identifier: Apache-2.0

var (
	ErrCodeEof   = errors.New("AluVM bytecode ended")
	ErrBitWidth  = errors.New("AluVM bit width out of bounds")
	ErrLibAbsent = errors.New("AluVM library absent from dependency segment")
)

type Cursor struct {
	bytecode []byte
	bitPos   uint8
	bytePos  uint16
	data     []byte
	libs     LibSeg
}

// CursorWith uses Go slices instead of Rust's AsRef/AsMut generic bounds.
// The caller owns the buffers, which must not be changed concurrently.
func CursorWith(bytecode, data []byte, libs LibSeg) (*Cursor, error) {
	if len(bytecode) > CODE_SEGMENT_MAX_LEN || len(data) > DATA_SEGMENT_MAX_LEN {
		return nil, ErrSegmentSize
	}
	return &Cursor{bytecode: bytecode, data: data, libs: libs}, nil
}

func (c *Cursor) Offset() (uint16, uint8) { return c.bytePos, c.bitPos }
func (c *Cursor) Pos() uint16             { return c.bytePos }
func (c *Cursor) IsEof() bool             { return int(c.bytePos) >= len(c.bytecode) }
func (c *Cursor) DataSegment() []byte     { return c.data }

func (c *Cursor) SeekCode(pos uint16) (uint16, error) {
	if int(pos) >= len(c.bytecode) {
		return 0, ErrCodeEof
	}
	old := c.bytePos
	c.bytePos = pos
	return old, nil
}

func (c *Cursor) PeekU8() (uint8, error) {
	if c.IsEof() {
		return 0, ErrCodeEof
	}
	return c.bytecode[c.bytePos], nil
}

func (c *Cursor) incBits(count uint8) error {
	pos := c.bitPos + count
	c.bitPos = pos % 8
	if uint32(c.bytePos)+uint32(pos/8) > math.MaxUint16 {
		return ErrCodeEof
	}
	c.bytePos += uint16(pos / 8)
	return nil
}

func (c *Cursor) ReadBits(count uint8) (uint32, error) {
	if count > 31 {
		return 0, ErrBitWidth
	}
	var value uint32
	for remaining := count; remaining > 0; {
		if c.IsEof() {
			return 0, ErrCodeEof
		}
		width := min(remaining, 8-c.bitPos)
		mask := (uint16(1) << width) - 1
		value |= uint32((uint16(c.bytecode[c.bytePos])>>c.bitPos)&mask) << (count - remaining)
		if err := c.incBits(width); err != nil {
			return 0, err
		}
		remaining -= width
	}
	return value, nil
}

func (c *Cursor) WriteBits(value uint32, count uint8) error {
	if count > 31 {
		return ErrBitWidth
	}
	// As in the upstream writer, callers of a fixed-width instruction operand
	// are responsible for converting to its bounded value before writing.
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], uint64(value)<<c.bitPos)
	n := (count + c.bitPos + 7) / 8
	for _, b := range raw[:n] {
		if c.IsEof() {
			return ErrCodeEof
		}
		c.bytecode[c.bytePos] |= b
		width := min(count, 8-c.bitPos)
		if err := c.incBits(width); err != nil {
			return err
		}
		count -= width
	}
	return nil
}

func (c *Cursor) ReadU8() (uint8, error) {
	v, err := c.ReadBits(8)
	return uint8(v), err
}

func (c *Cursor) ReadU16() (uint16, error) {
	v, err := c.ReadBits(16)
	return uint16(v), err
}

func (c *Cursor) ReadLib() (LibId, error) {
	i, err := c.ReadU8()
	if err != nil {
		return LibId{}, err
	}
	id, _ := c.libs.At(i)
	return id, nil
}

func (c *Cursor) WriteLib(id LibId) error {
	i, ok := c.libs.Index(id)
	if !ok {
		return ErrLibAbsent
	}
	return c.WriteBits(uint32(i), 8)
}

func (c *Cursor) ReadData() ([]byte, bool, error) {
	offset, err := c.ReadU16()
	if err != nil {
		return nil, false, err
	}
	size, err := c.ReadU16()
	if err != nil {
		return nil, false, err
	}
	end, max := int(offset)+int(size), len(c.data)
	return c.data[min(int(offset), max):min(end, max)], end > max, nil
}

func (c *Cursor) writeUnique(value []byte) (uint16, error) {
	pos := len(c.data)
	if len(value) == 0 {
		return uint16(pos), nil
	}
	if existing := bytes.Index(c.data, value); existing >= 0 {
		return uint16(existing), nil
	}
	if len(value) > DATA_SEGMENT_MAX_LEN-pos {
		return 0, ErrSegmentSize
	}
	c.data = append(c.data, value...)
	return uint16(pos), nil
}

func (c *Cursor) WriteData(value []byte) error {
	if len(value) >= math.MaxUint16 {
		return ErrSegmentSize
	}
	offset, err := c.writeUnique(value)
	if err != nil {
		return err
	}
	if err := c.WriteBits(uint32(offset), 16); err != nil {
		return err
	}
	return c.WriteBits(uint32(len(value)), 16)
}

// ReadNumber and WriteNumber are the byte-level portions of the Number
// operations. The caller supplies the register width and fully shaped bytes.
func (c *Cursor) ReadNumber(width uint16) ([]byte, error) {
	offset, err := c.ReadU16()
	if err != nil {
		return nil, err
	}
	end := int(offset) + int(width)
	if end > len(c.data) {
		return nil, ErrCodeEof
	}
	return bytes.Clone(c.data[int(offset):end]), nil
}

func (c *Cursor) WriteNumber(value []byte) error {
	offset, err := c.writeUnique(value)
	if err != nil {
		return err
	}
	return c.WriteBits(uint32(offset), 16)
}
