package anchors

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"math/big"

	"github.com/sat20-labs/rgb11/consensus"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.2
// Upstream-Commit: f5a353e84719f0a8c076d0e7a6152222f1feb4e1
// Upstream-File: src/commit_verify/mpc/block.rs
// Upstream-File: src/commit_verify/mpc/tree.rs
// Translation-Revision: 2

const MPCCommitmentTag = "urn:ubideco:mpc:commitment#2024-01-31"
const mpcMaxDepth = 31

var ErrInvalidMPCProof = errors.New("invalid RGB11 LNPBP-4 proof")

type MPCProof struct {
	Position uint32
	Cofactor uint16
	Path     [][32]byte
}

// NewMPCProof creates a privacy-preserving proof skeleton for a single RGB
// protocol message. Partner subtree hashes are random commitments; they do not
// disclose or imply additional protocol messages.
func NewMPCProof(protocolID [32]byte, depth uint8) (MPCProof, error) {
	return NewMPCProofFrom(protocolID, depth, rand.Reader)
}

func NewMPCProofFrom(protocolID [32]byte, depth uint8, entropy io.Reader) (MPCProof, error) {
	if depth > mpcMaxDepth || entropy == nil {
		return MPCProof{}, ErrInvalidMPCProof
	}
	width := uint32(1) << depth
	proof := MPCProof{Position: protocolPosition(protocolID, width, 0), Path: make([][32]byte, depth)}
	for index := range proof.Path {
		if _, err := io.ReadFull(entropy, proof.Path[index][:]); err != nil {
			return MPCProof{}, err
		}
	}
	return proof, nil
}

// ConvolveMPC proves that message is committed under protocolID and returns
// the commitment that must be embedded by the Bitcoin DBC proof.
func ConvolveMPC(proof MPCProof, protocolID, message [32]byte) ([32]byte, error) {
	depth := len(proof.Path)
	if depth > mpcMaxDepth {
		return [32]byte{}, ErrInvalidMPCProof
	}
	width := uint32(1) << uint(depth)
	if protocolPosition(protocolID, width, proof.Cofactor) != proof.Position {
		return [32]byte{}, ErrInvalidMPCProof
	}

	current := mpcMessageHash(protocolID, message)
	for index := depth - 1; index >= 0; index-- {
		partner := proof.Path[index]
		shift := uint(depth - 1 - index)
		if (proof.Position>>shift)&1 == 0 {
			current = consensus.MerkleBranchHash(uint8(index), width, current, partner)
		} else {
			current = consensus.MerkleBranchHash(uint8(index), width, partner, current)
		}
	}
	return mpcCommitment(uint8(depth), proof.Cofactor, current), nil
}

func mpcMessageHash(protocolID, message [32]byte) [32]byte {
	var leaf [65]byte
	leaf[0] = 0x10 // Leaf::Inhabited
	copy(leaf[1:33], protocolID[:])
	copy(leaf[33:], message[:])
	return consensus.MerkleLeafHash(leaf[:])
}

func mpcCommitment(depth uint8, cofactor uint16, root [32]byte) [32]byte {
	var encoded [35]byte
	encoded[0] = depth
	binary.LittleEndian.PutUint16(encoded[1:3], cofactor)
	copy(encoded[3:], root[:])
	return consensus.TaggedHash(MPCCommitmentTag, encoded[:])
}

func protocolPosition(protocolID [32]byte, width uint32, cofactor uint16) uint32 {
	// The upstream saturates the subtraction and uses a divisor of at least 1.
	divisor := max(int64(width)-int64(cofactor), 1)
	bigEndian := make([]byte, len(protocolID))
	for index := range protocolID {
		bigEndian[len(protocolID)-1-index] = protocolID[index]
	}
	value := new(big.Int).SetBytes(bigEndian)
	value.Mod(value, new(big.Int).SetUint64(uint64(divisor)))
	return uint32(value.Uint64())
}
