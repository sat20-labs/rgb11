package validation

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

// Normal two-transaction fixture from rgb-consensus rc.3 src/validation/spv.rs.
func TestSpvValidate(t *testing.T) {
	txid := chainhash.Hash([32]byte(bytes.Repeat([]byte{1}, 32)))
	sibling := chainhash.Hash([32]byte(bytes.Repeat([]byte{2}, 32)))
	leafPair := append(append([]byte{}, txid[:]...), sibling[:]...)
	header := &wire.BlockHeader{Version: 1, MerkleRoot: chainhash.DoubleHashH(leafPair),
		Timestamp: time.Unix(1231006505, 0), Bits: 0x1d00ffff}
	proof := SpvProof{BlockHeight: 1, Merkle: []chainhash.Hash{sibling}}
	if err := proof.Validate(txid, header); err != nil {
		t.Fatal(err)
	}
	proof.Pos = 1
	if err := proof.Validate(txid, header); !errors.Is(err, ErrSpvMerkleRootMismatch) {
		t.Fatalf("swapped position: %v", err)
	}
	for _, pos := range []uint32{2, 3, ^uint32(0)} {
		proof.Pos = pos
		if err := proof.Validate(txid, header); !errors.Is(err, ErrSpvPositionOutOfBounds) {
			t.Fatalf("position %d: %v", pos, err)
		}
	}
}
