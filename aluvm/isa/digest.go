package isa

import (
	"crypto/sha256"
	"crypto/sha512"
	"slices"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
	"golang.org/x/crypto/ripemd160"
)

// DigestOp implements the active dispatch range of rgb-aluvm rc.3
// src/isa/bytecode.rs. The source defines a Blake3 variant but does not
// include its opcode in DigestOp::instr_range.
type DigestOp struct {
	Op  uint8
	Src uint8
	Dst uint8
}

func IsDigestOp(op uint8) bool { return op >= INSTR_RIPEMD && op <= INSTR_SHA512 }

func DecodeDigestOp(r *library.Cursor) (DigestOp, error) {
	op, err := r.ReadU8()
	if err != nil {
		return DigestOp{}, err
	}
	if !IsDigestOp(op) {
		return DigestOp{}, ErrUnsupportedInstr
	}
	src, err := r.ReadBits(4)
	if err != nil {
		return DigestOp{}, err
	}
	dst, err := r.ReadBits(4)
	return DigestOp{Op: op, Src: uint8(src), Dst: uint8(dst)}, err
}

func (i DigestOp) Encode(w *library.Cursor) error {
	if !IsDigestOp(i.Op) {
		return ErrUnsupportedInstr
	}
	if i.Src >= 16 || i.Dst >= 16 {
		return library.ErrBitWidth
	}
	if err := w.WriteBits(uint32(i.Op), 8); err != nil {
		return err
	}
	return w.WriteBits(uint32(i.Src|i.Dst<<4), 8)
}

func (i DigestOp) Exec(regs *reg.CoreRegs) ExecStep {
	value := regs.GetS(i.Src)
	var hash []byte
	var target reg.RegR
	switch i.Op {
	case INSTR_RIPEMD:
		target = reg.R160
		if value != nil {
			h := ripemd160.New()
			_, _ = h.Write(value)
			hash = h.Sum(nil)
			slices.Reverse(hash)
		}
	case INSTR_SHA256:
		target = reg.R256
		if value != nil {
			digest := sha256.Sum256(value)
			hash = digest[:]
		}
	case INSTR_SHA512:
		target = reg.R512
		if value != nil {
			digest := sha512.Sum512(value)
			hash = digest[:]
		}
	default:
		return ExecStep{Kind: ExecStepFail}
	}
	regs.SetN(reg.RegAFRR, uint8(target), i.Dst, hash)
	if value == nil {
		regs.St0 = false
	}
	return ExecStep{Kind: ExecStepNext}
}
