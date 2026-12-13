package isa

import (
	"errors"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// Upstream-Repository: rgb-protocol/rgb-aluvm
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 6625d7e33737378f401902dea79145df216971ec
// Upstream-File: src/isa/instr.rs

// ControlFlowOp mirrors the variants in src/isa/instr.rs. Go uses the opcode
// as the discriminant and omits payloads for Fail, Test and Ret.
type ControlFlowOp struct {
	Op   uint8
	Pos  uint16
	Site library.LibSite
}

func (i ControlFlowOp) InstrByte() uint8 { return i.Op }

func (i ControlFlowOp) CallSite() (library.LibSite, bool) {
	switch i.Op {
	case INSTR_CALL, INSTR_EXEC:
		return i.Site, true
	default:
		return library.LibSite{}, false
	}
}

// put instruction family.

// PutOp layout and register behavior from rgb-aluvm 0.11.2-rc.3,
// src/isa/instr.rs, bytecode.rs, and exec.rs.
type PutOp struct {
	Op    uint8
	Reg   uint8
	Index uint8
	Value []byte
}

var ErrPutNoNumber = errors.New("AluVM put has no number of the register width")

func (i PutOp) family() (reg.RegAFR, bool) {
	switch i.Op {
	case INSTR_CLRA, INSTR_PUTA, INSTR_PUTIFA:
		return reg.RegAFRA, true
	case INSTR_CLRF, INSTR_PUTF:
		return reg.RegAFRF, true
	case INSTR_CLRR, INSTR_PUTR, INSTR_PUTIFR:
		return reg.RegAFRR, true
	default:
		return 0, false
	}
}

func (i PutOp) clears() bool { return i.Op <= INSTR_CLRR }

// move instruction family.

// MoveOp is the register-transfer instruction layout from rgb-aluvm
// 0.11.2-rc.3, src/isa/{instr,bytecode,exec}.rs.
type MoveOp struct {
	Op       uint8
	SubOp    uint8
	SrcReg   uint8
	SrcIndex uint8
	DstReg   uint8
	DstIndex uint8
}

const (
	MovA uint8 = iota
	DupA
	SwpA
	MovF
	DupF
	SwpF
	MovR
	DupR
)

func IsMoveOp(op uint8) bool { return op >= INSTR_MOV && op <= INSTR_CFA }

// cmp instruction family.

// CmpOp mirrors rgb-aluvm 0.11.2-rc.3 comparison bytecode. The implemented
// floating-point layouts are binary32 and binary64.
type CmpOp struct {
	Op     uint8
	SubOp  uint8
	Flag   uint8
	Reg    uint8
	Index1 uint8
	Index2 uint8
}

func IsCmpOp(op uint8) bool { return op >= INSTR_LGT && op <= INSTR_STINV }

// arithmetic instruction family.

// ArithmeticOp follows the upstream arithmetic operand layouts. The
// binary32 and binary64 float arithmetic paths mirror rc.3 APFloat.
type ArithmeticOp struct {
	Op    uint8
	Float bool
	Flags uint8
	Reg   uint8
	Src   uint8
	Dst   uint8
	Reg2  uint8
	Step  int8
}

func IsArithmeticOp(op uint8) bool { return op >= INSTR_ADD && op <= INSTR_REM }

// bitwise instruction family.

// BitwiseOp implements rgb-aluvm rc.3 src/isa/bytecode.rs and exec.rs.
type BitwiseOp struct {
	Op       uint8
	Reg      uint8
	Src1     uint8
	Src2     uint8
	Dst      uint8
	Right    bool
	ShiftA16 bool
	Signed   bool
}

func IsBitwiseOp(op uint8) bool {
	return op >= INSTR_AND && op <= INSTR_REVR
}

// bytes instruction family.

// BytesOp follows rgb-aluvm rc.3 src/isa/{instr,bytecode,exec}.rs.
// CON packs its two u4 source indexes into Args[0]; SPLT, INS and DEL
// keep their flags and offsets packed as in the upstream encoding.
type BytesOp struct {
	Op     uint8
	Args   [4]uint8
	Data   []byte
	Cutoff bool // read_data returned fewer bytes than requested
}

func IsBytesOp(op uint8) bool {
	return op >= INSTR_PUT && op <= INSTR_REV
}

// digest instruction family.

// DigestOp implements the active dispatch range of rgb-aluvm rc.3
// src/isa/bytecode.rs. The source defines a Blake3 variant but does not
// include its opcode in DigestOp::instr_range.
type DigestOp struct {
	Op  uint8
	Src uint8
	Dst uint8
}

func IsDigestOp(op uint8) bool { return op >= INSTR_RIPEMD && op <= INSTR_SHA512 }

// secp256k1 instruction family.

// Secp256k1Op follows rgb-aluvm rc.3 src/isa/{instr,bytecode,exec}.rs
// with the upstream secp256k1 feature enabled.
type Secp256k1Op struct {
	Op        uint8
	ScalarInA bool
	Scalar    uint8
	Src       uint8
	Dst       uint8
}

func IsSecp256k1Op(op uint8) bool { return op >= INSTR_SECP_GEN && op <= INSTR_SECP_NEG }
