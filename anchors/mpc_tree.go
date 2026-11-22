package anchors

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/sat20-labs/rgb11/consensus"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.2
// Upstream-Commit: f5a353e84719f0a8c076d0e7a6152222f1feb4e1
// Upstream-File: src/commit_verify/mpc/tree.rs
// Upstream-File: src/commit_verify/mpc/block.rs
// Upstream-File: src/commit_verify/mpc/atoms.rs

const MPCMinDepth = 3
const mpcCofactorAttempts = 500
const mpcBlockHeaderSize = 1 + 2 + 4

var ErrInvalidMPCTree = errors.New("RGB11 messages do not fit the LNPBP-4 tree")
var ErrMPCBlockTooLarge = errors.New("RGB11 MerkleBlock exceeds size limit")

type mpcLeaf struct {
	protocol [32]byte
	message  [32]byte
}

// MPCTree commits protocol IDs and messages (RGB contract IDs and bundle IDs).
type MPCTree struct {
	depth    uint8
	cofactor uint16
	entropy  uint64
	leaves   map[uint32]mpcLeaf
	levels   [][][32]byte // indexed by depth, root first
}

// NewMPCTree builds an MPC tree with random entropy. maxBlockBytes bounds the
// size of the complete MerkleBlock returned by StrictBytes.
func NewMPCTree(messages map[[32]byte][32]byte, minDepth uint8, maxBlockBytes uint32) (*MPCTree, error) {
	var entropy [8]byte
	if _, err := io.ReadFull(rand.Reader, entropy[:]); err != nil {
		return nil, err
	}
	return NewMPCTreeWithEntropy(messages, minDepth, binary.LittleEndian.Uint64(entropy[:]), maxBlockBytes)
}

// NewMPCTreeWithEntropy rebuilds an MPC tree with entropy from an existing
// PSBT or other caller-provided source. It enforces the same MerkleBlock limit.
func NewMPCTreeWithEntropy(messages map[[32]byte][32]byte, minDepth uint8, entropy uint64, maxBlockBytes uint32) (*MPCTree, error) {
	messageCount := len(messages)
	if (messageCount == 0 && minDepth == 0) || messageCount > 0xffffff {
		return nil, ErrInvalidMPCTree
	}
	limit := min(uint64(maxBlockBytes), uint64(math.MaxInt))
	leaves := make(map[uint32]mpcLeaf)
	previousWidth := uint32(1)
	for depth := minDepth; depth <= mpcMaxDepth; depth++ {
		width := uint32(1) << depth
		if width >= uint32(messageCount) {
			// Later depths can only increase the size of the complete block.
			if mpcBlockSize(width, messageCount) > limit {
				return nil, ErrMPCBlockTooLarge
			}
			for cofactor := uint16(0); cofactor <= uint16(min(previousWidth, mpcCofactorAttempts)); cofactor++ {
				clear(leaves)
				for protocol, message := range messages {
					position := protocolPosition(protocol, width, cofactor)
					if _, occupied := leaves[position]; occupied {
						break
					}
					leaves[position] = mpcLeaf{protocol: protocol, message: message}
				}
				if len(leaves) == messageCount {
					tree := &MPCTree{depth: depth, cofactor: cofactor, entropy: entropy, leaves: leaves}
					tree.hashLevels(width)
					return tree, nil
				}
			}
		}
		previousWidth = width
	}
	return nil, ErrInvalidMPCTree
}

func (t *MPCTree) hashLevels(width uint32) {
	t.levels = make([][][32]byte, int(t.depth)+1)
	leafHashes := make([][32]byte, width)
	for pos := range leafHashes {
		if leaf, ok := t.leaves[uint32(pos)]; ok {
			leafHashes[pos] = mpcMessageHash(leaf.protocol, leaf.message)
			continue
		}
		var encoded [13]byte
		encoded[0] = 0x11 // Leaf::Entropy
		binary.LittleEndian.PutUint64(encoded[1:9], t.entropy)
		binary.LittleEndian.PutUint32(encoded[9:], uint32(pos))
		leafHashes[pos] = consensus.MerkleLeafHash(encoded[:])
	}
	t.levels[t.depth] = leafHashes
	for level := int(t.depth) - 1; level >= 0; level-- {
		children := t.levels[level+1]
		parents := make([][32]byte, len(children)/2)
		for index := range parents {
			parents[index] = consensus.MerkleBranchHash(uint8(level), width, children[2*index], children[2*index+1])
		}
		t.levels[level] = parents
	}
}

func (t *MPCTree) Commitment() [32]byte {
	return mpcCommitment(t.depth, t.cofactor, t.levels[0][0])
}

func (t *MPCTree) Entropy() uint64 { return t.entropy }

func (t *MPCTree) Proof(protocol [32]byte) (MPCProof, error) {
	width := uint32(1) << t.depth
	position := protocolPosition(protocol, width, t.cofactor)
	if leaf, ok := t.leaves[position]; !ok || leaf.protocol != protocol {
		return MPCProof{}, ErrInvalidMPCProof
	}
	path := make([][32]byte, t.depth)
	for level := int(t.depth); level > 0; level-- {
		index := position >> (int(t.depth) - level)
		path[level-1] = t.levels[level][index^1]
	}
	return MPCProof{Position: position, Cofactor: t.cofactor, Path: path}, nil
}

func mpcBlockSize(width uint32, messageCount int) uint64 {
	const concealedSize = 1 + 1 + 32 // Tag, depth, hash.
	const leafSize = 1 + 32 + 32     // Tag, protocol ID, message.
	const entropySize = 1 + 8        // Option tag and entropy.
	return mpcBlockHeaderSize + concealedSize*uint64(width) +
		(leafSize-concealedSize)*uint64(messageCount) + entropySize
}

// StrictBytes encodes the complete MerkleBlock used in the MPC PSBT proof
// field. A recipient receives only its MerkleProof from Proof.
func (t *MPCTree) StrictBytes() []byte {
	leaves := t.levels[t.depth]
	encoded := make([]byte, mpcBlockHeaderSize, int(mpcBlockSize(uint32(len(leaves)), len(t.leaves))))
	encoded[0] = t.depth
	binary.LittleEndian.PutUint16(encoded[1:3], t.cofactor)
	binary.LittleEndian.PutUint32(encoded[3:7], uint32(len(leaves)))
	for pos, hash := range leaves {
		if leaf, ok := t.leaves[uint32(pos)]; ok {
			encoded = append(encoded, 1) // TreeNode::CommitmentLeaf
			encoded = append(encoded, leaf.protocol[:]...)
			encoded = append(encoded, leaf.message[:]...)
			continue
		}
		encoded = append(encoded, 0, t.depth) // TreeNode::ConcealedNode
		encoded = append(encoded, hash[:]...)
	}
	encoded = append(encoded, 1) // Option<u64>::Some
	return binary.LittleEndian.AppendUint64(encoded, t.entropy)
}
