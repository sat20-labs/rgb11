package anchors_test

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/anchors"
)

func TestRC2MultiContractMPC(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc4/core.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Vectors map[string]string `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	var first, second, messageA, messageB [32]byte
	for i := range first {
		first[i], second[i] = 1, 9 // Same slot at depth 3 with cofactor 0.
		messageA[i], messageB[i] = 0xAA, 0xBB
	}
	const entropy = 0x1122334455667788
	blockLimit := uint32(len(fixture.Vectors["mpc_multi_block"]) / 2)
	messages := map[[32]byte][32]byte{first: messageA, second: messageB}
	tree, err := anchors.NewMPCTreeWithEntropy(messages, anchors.MPCMinDepth, entropy, blockLimit)
	if err != nil {
		t.Fatal(err)
	}
	check := func(key string, raw []byte) {
		t.Helper()
		if got, want := hex.EncodeToString(raw), fixture.Vectors[key]; got != want {
			t.Fatalf("%s = %s, want %s", key, got, want)
		}
	}
	commitment := tree.Commitment()
	check("mpc_multi_commitment", commitment[:])
	check("mpc_multi_block", tree.StrictBytes())
	for _, item := range []struct {
		key      string
		protocol [32]byte
		message  [32]byte
	}{
		{"mpc_multi_first_proof", first, messageA},
		{"mpc_multi_second_proof", second, messageB},
	} {
		proof, err := tree.Proof(item.protocol)
		if err != nil {
			t.Fatal(err)
		}
		encoded := binary.LittleEndian.AppendUint32(nil, proof.Position)
		encoded = binary.LittleEndian.AppendUint16(encoded, proof.Cofactor)
		encoded = append(encoded, byte(len(proof.Path)))
		for _, node := range proof.Path {
			encoded = append(encoded, node[:]...)
		}
		check(item.key, encoded)
		convolved, err := anchors.ConvolveMPC(proof, item.protocol, item.message)
		if err != nil || convolved != commitment {
			t.Fatalf("convolve %s = %x, err=%v, want %x", item.key, convolved, err, commitment)
		}
	}

	proof, err := tree.Proof(first)
	if err != nil {
		t.Fatal(err)
	}
	proof.Position = 0
	for _, item := range []struct {
		key      string
		cofactor uint16
	}{
		{"mpc_cofactor_equals_width", 8},
		{"mpc_cofactor_exceeds_width", 9},
	} {
		proof.Cofactor = item.cofactor
		convolved, err := anchors.ConvolveMPC(proof, first, messageA)
		if err != nil {
			t.Fatalf("convolve %s: %v", item.key, err)
		}
		check(item.key, convolved[:])
	}

	if _, err := anchors.NewMPCTreeWithEntropy(messages, anchors.MPCMinDepth, entropy, blockLimit-1); !errors.Is(err, anchors.ErrMPCBlockTooLarge) {
		t.Fatalf("build with a limit one byte below the official block size: %v", err)
	}
	// These IDs collide modulo both 8 and 7, so depth 3 cannot fit them.
	colliding := map[[32]byte][32]byte{{1}: messageA, {57}: messageB}
	if _, err := anchors.NewMPCTree(colliding, anchors.MPCMinDepth, blockLimit); !errors.Is(err, anchors.ErrMPCBlockTooLarge) {
		t.Fatalf("build with collisions that require a larger block than the limit: %v", err)
	}
}
