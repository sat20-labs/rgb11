package anchors

import (
	"bytes"
	"errors"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.1
// Upstream-Commit: 56fb6bad6e51908e296cc6c25ad2fecde3f6977f
// Upstream-File: src/dbc/opret/spk.rs
// Translation-Revision: 2

var ErrInvalidOpret = errors.New("invalid RGB11 opret commitment")

func OpretScript(commitment [32]byte) []byte {
	script := make([]byte, 34)
	script[0], script[1] = 0x6a, 0x20
	copy(script[2:], commitment[:])
	return script
}

func VerifyOpretScript(script []byte, commitment [32]byte) error {
	if len(script) != 34 || script[0] != 0x6a || script[1] != 0x20 || !bytes.Equal(script[2:], commitment[:]) {
		return ErrInvalidOpret
	}
	return nil
}
