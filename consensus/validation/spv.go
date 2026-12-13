package validation

import (
	"bytes"
	"errors"
	"io"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

// Upstream: rgb-protocol/rgb-consensus 0.11.2-rc.3,
// af951d80890258cbecaafa15bcd81c7c323fe70d, src/validation/spv.rs.

const SpvMerkleMaxLen = 32

var (
	ErrSpvPositionOutOfBounds  = errors.New("SPV transaction position outside merkle path")
	ErrSpvMerkleRootMismatch   = errors.New("SPV merkle root does not match block header")
	ErrSpvInnerNodeTransaction = errors.New("SPV merkle inner node decodes as a transaction")
	ErrSpvInvalidProof         = errors.New("invalid SPV proof")
)

type SpvProof struct {
	BlockHeight uint32
	Pos         uint32
	Merkle      []chainhash.Hash
}

// Validate verifies inclusion against a header from the resolver's best chain.
// It does not establish chain membership or finality of the header itself.
func (p SpvProof) Validate(txid chainhash.Hash, header *wire.BlockHeader) error {
	if p.BlockHeight == 0 || len(p.Merkle) > SpvMerkleMaxLen || header == nil {
		return ErrSpvInvalidProof
	}
	hash, pos := txid, p.Pos
	for _, sibling := range p.Merkle {
		left, right := hash, sibling
		if pos&1 != 0 {
			left, right = right, left
		}
		var node [64]byte
		copy(node[:32], left[:])
		copy(node[32:], right[:])
		if decodesTransaction(node) {
			return ErrSpvInnerNodeTransaction
		}
		hash = chainhash.DoubleHashH(node[:])
		pos >>= 1
	}
	if pos != 0 {
		return ErrSpvPositionOutOfBounds
	}
	if hash != header.MerkleRoot {
		return ErrSpvMerkleRootMismatch
	}
	return nil
}

// decodesTransaction matches the finite Bitcoin transaction decoder needed by
// Validate. The 64-byte probe does not allocate slices from length prefixes.
func decodesTransaction(node [64]byte) bool {
	r := bytes.NewReader(node[4:]) // version is a fixed-width, unrestricted i32
	readCount := func() (uint64, bool) {
		count, err := wire.ReadVarInt(r, 0)
		return count, err == nil
	}
	skip := func(n uint64) bool {
		if n > uint64(r.Len()) {
			return false
		}
		_, err := r.Seek(int64(n), io.SeekCurrent)
		return err == nil
	}
	readScript := func() bool {
		size, ok := readCount()
		return ok && skip(size)
	}
	inputs, ok := readCount()
	if !ok {
		return false
	}
	segwit := inputs == 0
	if segwit {
		flag, err := r.ReadByte()
		if err != nil || flag != 1 {
			return false
		}
		inputs, ok = readCount()
		if !ok {
			return false
		}
	}
	if inputs > uint64(r.Len())/41 {
		return false
	}
	for range inputs {
		if !skip(36) || !readScript() || !skip(4) {
			return false
		}
	}
	outputs, ok := readCount()
	if !ok || outputs > uint64(r.Len())/9 {
		return false
	}
	for range outputs {
		if !skip(8) || !readScript() {
			return false
		}
	}
	if segwit {
		hasWitness := false
		for range inputs {
			items, ok := readCount()
			if !ok || items > uint64(r.Len()) {
				return false
			}
			hasWitness = hasWitness || items != 0
			for range items {
				if !readScript() {
					return false
				}
			}
		}
		if inputs != 0 && !hasWitness {
			return false
		}
	}
	return r.Len() == 4 // lock time, and no bytes left over after it
}
