package seals

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/sat20-labs/rgb11/consensus"
	strict "github.com/sat20-labs/rgb11/strict_encoding"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.2
// Upstream-Commit: f5a353e84719f0a8c076d0e7a6152222f1feb4e1
// Upstream-File: src/seals/txout/blind.rs
// Upstream-File-SHA256: 82eb02354b6e4ee841667401b74e564d417214f63aaac58d33ecebe59d79b899
// Translation-Revision: 2

var ErrInvalidTxID = errors.New("transaction ID must contain 32 bytes")

// BlindSeal is a revealed single-use seal. TxID uses Bitcoin wire byte order,
// matching the strict encoding of bitcoin::Txid in the frozen Rust source.
type BlindSeal struct {
	TxID     [32]byte
	Vout     uint32
	Blinding uint64
}

func NewBlindSeal(txid []byte, vout uint32, blinding uint64) (BlindSeal, error) {
	if len(txid) != 32 {
		return BlindSeal{}, ErrInvalidTxID
	}
	var seal BlindSeal
	copy(seal.TxID[:], txid)
	seal.Vout = vout
	seal.Blinding = blinding
	return seal, nil
}

func RandomBlindSeal(txid []byte, vout uint32) (BlindSeal, error) {
	var entropy [8]byte
	if _, err := io.ReadFull(rand.Reader, entropy[:]); err != nil {
		return BlindSeal{}, fmt.Errorf("generate seal blinding: %w", err)
	}
	return NewBlindSeal(txid, vout, binary.LittleEndian.Uint64(entropy[:]))
}

func (s BlindSeal) StrictEncode(w io.Writer) error {
	e := strict.NewEncoder(w)
	if err := e.Raw(s.TxID[:]); err != nil {
		return err
	}
	if err := e.U32(s.Vout); err != nil {
		return err
	}
	return e.U64(s.Blinding)
}

func (s BlindSeal) StrictBytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := s.StrictEncode(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s BlindSeal) Conceal() (consensus.SecretSeal, error) {
	encoded, err := s.StrictBytes()
	if err != nil {
		return consensus.SecretSeal{}, err
	}
	hash := consensus.TaggedHash(consensus.SecretSealCommitmentTag, encoded)
	return consensus.SecretSeal(hash), nil
}

var ErrInvalidGraphSeal = errors.New("invalid RGB11 graph seal")

// GraphBlindSeal is the BlindSeal<TxPtr> used by transition assignments. A
// nil TxID represents TxPtr::WitnessTx and is the normal blind-invoice form.
type GraphBlindSeal struct {
	TxID     *[32]byte
	Vout     uint32
	Blinding uint64
}

func NewWitnessBlindSeal(vout uint32, blinding uint64) GraphBlindSeal {
	return GraphBlindSeal{Vout: vout, Blinding: blinding}
}

func RandomWitnessBlindSeal(vout uint32) (GraphBlindSeal, error) {
	var entropy [8]byte
	if _, err := io.ReadFull(rand.Reader, entropy[:]); err != nil {
		return GraphBlindSeal{}, fmt.Errorf("generate seal blinding: %w", err)
	}
	return NewWitnessBlindSeal(vout, binary.LittleEndian.Uint64(entropy[:])), nil
}

func NewGraphBlindSeal(txid []byte, vout uint32, blinding uint64) (GraphBlindSeal, error) {
	if len(txid) != 32 {
		return GraphBlindSeal{}, ErrInvalidGraphSeal
	}
	var id [32]byte
	copy(id[:], txid)
	return GraphBlindSeal{TxID: &id, Vout: vout, Blinding: blinding}, nil
}

// Compare orders disclosed seals by transaction pointer, vout and blinding.
func (s GraphBlindSeal) Compare(other GraphBlindSeal) int {
	switch {
	case s.TxID == nil && other.TxID != nil:
		return -1
	case s.TxID != nil && other.TxID == nil:
		return 1
	case s.TxID != nil:
		if order := bytes.Compare(s.TxID[:], other.TxID[:]); order != 0 {
			return order
		}
	}
	if order := cmp.Compare(s.Vout, other.Vout); order != 0 {
		return order
	}
	return cmp.Compare(s.Blinding, other.Blinding)
}

func (s GraphBlindSeal) StrictEncode(w io.Writer) error {
	e := strict.NewEncoder(w)
	if s.TxID == nil {
		if err := e.U8(0); err != nil {
			return err
		}
	} else {
		if err := e.U8(1); err != nil {
			return err
		}
		if err := e.Raw(s.TxID[:]); err != nil {
			return err
		}
	}
	if err := e.U32(s.Vout); err != nil {
		return err
	}
	return e.U64(s.Blinding)
}

func (s GraphBlindSeal) StrictBytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := s.StrictEncode(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func DecodeGraphBlindSeal(data []byte) (GraphBlindSeal, error) {
	r := bytes.NewReader(data)
	var seal GraphBlindSeal
	switch len(data) {
	case 13:
		tag, err := r.ReadByte()
		if err != nil || tag != 0 {
			return GraphBlindSeal{}, ErrInvalidGraphSeal
		}
	case 45:
		tag, err := r.ReadByte()
		if err != nil || tag != 1 {
			return GraphBlindSeal{}, ErrInvalidGraphSeal
		}
		var txid [32]byte
		if _, err := io.ReadFull(r, txid[:]); err != nil {
			return GraphBlindSeal{}, ErrInvalidGraphSeal
		}
		seal.TxID = &txid
	default:
		return GraphBlindSeal{}, ErrInvalidGraphSeal
	}
	if err := binary.Read(r, binary.LittleEndian, &seal.Vout); err != nil {
		return GraphBlindSeal{}, ErrInvalidGraphSeal
	}
	if err := binary.Read(r, binary.LittleEndian, &seal.Blinding); err != nil || r.Len() != 0 {
		return GraphBlindSeal{}, ErrInvalidGraphSeal
	}
	return seal, nil
}

func (s GraphBlindSeal) Conceal() (consensus.SecretSeal, error) {
	encoded, err := s.StrictBytes()
	if err != nil {
		return consensus.SecretSeal{}, err
	}
	hash := consensus.TaggedHash(consensus.SecretSealCommitmentTag, encoded)
	return consensus.SecretSeal(hash), nil
}
