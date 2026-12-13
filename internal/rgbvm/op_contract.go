// Package rgbvm implements the RGB contract ISA for pinned official scripts.
package rgbvm

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/ecdsa"
	"github.com/sat20-labs/rgb11/aluvm/isa"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// rgb-consensus 0.11.2-rc.3, src/vm/opcodes.rs and src/vm/op_contract.rs.
// Only the instructions used by the currently enabled official scripts are enabled here.
const (
	instrCNG = 0xc2
	instrLDP = 0xc4
	instrLDS = 0xc5
	instrLDG = 0xc8
	instrLDC = 0xc9
	instrLDM = 0xca
	instrSVS = 0xd0
	instrSAS = 0xd1
	instrSPS = 0xd2
	instrVTS = 0xd3
	instrPLC = 0xd4
)

type contractOp struct {
	opcode byte
	ty     uint16
	src    uint8
	dst    uint8
}

func decodeContractOp(cursor *library.Cursor) (contractOp, error) {
	op, err := cursor.ReadU8()
	if err != nil {
		return contractOp{}, err
	}
	switch op {
	case instrVTS:
		src, err := cursor.ReadBits(4)
		if err != nil {
			return contractOp{}, err
		}
		// The high nibble is padding, discarded by the upstream decoder.
		if _, err := cursor.ReadBits(4); err != nil {
			return contractOp{}, err
		}
		return contractOp{opcode: op, src: uint8(src)}, nil
	case instrPLC:
		amount, err := cursor.ReadBits(4)
		if err != nil {
			return contractOp{}, err
		}
		beforeBlock, err := cursor.ReadBits(4)
		if err != nil {
			return contractOp{}, err
		}
		return contractOp{opcode: op, src: uint8(amount), dst: uint8(beforeBlock)}, nil
	case instrCNG, instrLDP, instrLDS, instrLDG, instrLDC, instrLDM, instrSVS, instrSAS, instrSPS:
	default:
		return contractOp{}, fmt.Errorf("unsupported RGB contract instruction 0x%02x", op)
	}
	ty, err := cursor.ReadU16()
	if err != nil {
		return contractOp{}, err
	}
	instr := contractOp{opcode: op, ty: ty}
	if op == instrLDP || op == instrLDS || op == instrLDG || op == instrLDC {
		src, err := cursor.ReadBits(4)
		if err != nil {
			return contractOp{}, err
		}
		dst, err := cursor.ReadBits(4)
		if err != nil {
			return contractOp{}, err
		}
		instr.src, instr.dst = uint8(src), uint8(dst)
	}
	if op == instrCNG || op == instrLDM {
		used := uint8(4)
		if op == instrCNG {
			used = 5
		}
		dst, err := cursor.ReadBits(used)
		if err != nil {
			return contractOp{}, err
		}
		// These opcodes discard their trailing padding bits.
		if _, err := cursor.ReadBits(8 - used); err != nil {
			return contractOp{}, err
		}
		instr.dst = uint8(dst)
	}
	return instr, nil
}

// OpContext is the current operation, not the complete contract state.
// Its inputs have already been resolved and validated by the caller.
type OpContext struct {
	Global          func(uint16, uint8) ([]byte, bool)
	GlobalCount     func(uint16) int
	Metadata        func(uint16) ([]byte, bool)
	PrevState       func(uint16) []uint64
	OwnedState      func(uint16) []uint64
	PrevStructured  func(uint16) [][]byte
	OwnedStructured func(uint16) [][]byte
	ContractGlobal  func(uint16, uint32) ([]byte, bool)
	IsTransition    bool
	OperationID     [32]byte
	WitnessTxID     [32]byte
	Signature       []byte
	PushLockClaim   func(LockClaim)
}

// LockClaim is a VM obligation. Pushing it does not resolve chain evidence.
type LockClaim struct {
	OperationID [32]byte
	WitnessTxID [32]byte
	Amount      uint64
	BeforeBlock uint64
}

func (ctx OpContext) Step(cursor *library.Cursor, regs *reg.CoreRegs) (isa.ExecStep, uint64, error) {
	instr, err := decodeContractOp(cursor)
	if err != nil {
		return isa.ExecStep{}, 0, err
	}
	return instr.exec(regs, ctx), instr.complexity(), nil
}

func (op contractOp) complexity() uint64 {
	switch op.opcode {
	case instrCNG:
		return 2
	case instrLDP, instrLDS, instrLDG, instrLDC:
		return 8
	case instrLDM:
		return 6
	case instrVTS:
		return 512
	default:
		return 20
	}
}

func (op contractOp) exec(regs *reg.CoreRegs, ctx OpContext) isa.ExecStep {
	fail := func() isa.ExecStep {
		regs.St0 = false
		return isa.ExecStep{Kind: isa.ExecStepStop}
	}
	switch op.opcode {
	case instrCNG:
		count := ctx.GlobalCount(op.ty)
		regs.SetN(reg.RegAFRA, uint8(reg.A8), op.dst, []byte{byte(count)})
	case instrLDP, instrLDS:
		rawIndex := regs.GetN(reg.RegAFRA, uint8(reg.A16), op.src)
		if len(rawIndex) != 2 {
			return fail()
		}
		index := int(binary.LittleEndian.Uint16(rawIndex))
		states := ctx.PrevStructured
		if op.opcode == instrLDS {
			states = ctx.OwnedStructured
		}
		raw := states(op.ty)
		if index >= len(raw) || !regs.SetS(op.dst, raw[index]) {
			return fail()
		}
	case instrLDG:
		index := regs.GetN(reg.RegAFRA, uint8(reg.A8), op.src)
		if len(index) != 1 {
			return fail()
		}
		raw, ok := ctx.Global(op.ty, index[0])
		if !ok || !regs.SetS(op.dst, raw) {
			return fail()
		}
	case instrLDC:
		index := regs.GetN(reg.RegAFRA, uint8(reg.A32), op.src)
		if len(index) != 4 {
			return fail()
		}
		depth := binary.LittleEndian.Uint32(index)
		if depth > 0x00ff_ffff {
			return fail()
		}
		raw, ok := ctx.ContractGlobal(op.ty, depth)
		if !ok || !regs.SetS(op.dst, raw) {
			return fail()
		}
	case instrLDM:
		raw, ok := ctx.Metadata(op.ty)
		if !ok || !regs.SetS(op.dst, raw) {
			return fail()
		}
	case instrVTS:
		if !ctx.IsTransition || !verifyTransitionSignature(regs.GetS(op.src), ctx.OperationID, ctx.Signature) {
			return fail()
		}
	case instrPLC:
		rawAmount := regs.GetN(reg.RegAFRA, uint8(reg.A64), op.src)
		if len(rawAmount) != 8 {
			return fail()
		}
		amount := binary.LittleEndian.Uint64(rawAmount)
		if amount == 0 {
			return fail()
		}
		beforeBlock := regs.GetN(reg.RegAFRA, uint8(reg.A64), op.dst)
		if len(beforeBlock) != 8 || !ctx.IsTransition || ctx.WitnessTxID == ([32]byte{}) || ctx.PushLockClaim == nil {
			return fail()
		}
		ctx.PushLockClaim(LockClaim{
			OperationID: ctx.OperationID, WitnessTxID: ctx.WitnessTxID,
			Amount: amount, BeforeBlock: binary.LittleEndian.Uint64(beforeBlock),
		})
	case instrSVS:
		in, ok := sumFungible(ctx.PrevState(op.ty), false)
		if !ok {
			return fail()
		}
		out, ok := sumFungible(ctx.OwnedState(op.ty), true)
		if !ok || in != out {
			return fail()
		}
	case instrSAS:
		raw := regs.GetN(reg.RegAFRA, uint8(reg.A64), 0)
		if len(raw) != 8 {
			return fail()
		}
		out, ok := sumFungible(ctx.OwnedState(op.ty), true)
		if !ok || binary.LittleEndian.Uint64(raw) != out {
			return fail()
		}
	case instrSPS:
		raw := regs.GetN(reg.RegAFRA, uint8(reg.A64), 0)
		if len(raw) != 8 {
			return fail()
		}
		in, ok := sumFungible(ctx.PrevState(op.ty), false)
		if !ok || binary.LittleEndian.Uint64(raw) != in {
			return fail()
		}
	default:
		return fail()
	}
	return isa.ExecStep{Kind: isa.ExecStepNext}
}

func sumFungible(values []uint64, nonzero bool) (uint64, bool) {
	var total uint64
	for _, amount := range values {
		if (nonzero && amount == 0) || math.MaxUint64-total < amount {
			return 0, false
		}
		total += amount
	}
	return total, true
}

// verifyTransitionSignature mirrors secp256k1::Signature::from_compact and
// verify in VTS. The operation ID is already a digest, not a transaction ID.
func verifyTransitionSignature(publicKey []byte, operationID [32]byte, compact []byte) bool {
	pubkey, err := btcec.ParsePubKey(publicKey)
	if err != nil || len(compact) != 64 {
		return false
	}
	var r, s btcec.ModNScalar
	if r.SetByteSlice(compact[:32]) || s.SetByteSlice(compact[32:]) || r.IsZero() || s.IsZero() || s.IsOverHalfOrder() {
		return false
	}
	return ecdsa.NewSignature(&r, &s).Verify(operationID[:], pubkey)
}
