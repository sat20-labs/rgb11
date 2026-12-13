package consignment

import (
	"bytes"
	"fmt"
	"math"

	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/anchors"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Layout follows rgb-consensus rc.3 src/validation/commitments.rs. Strict
// values are adapted here pending the typed commitment model.
func anchorCommitment(anchor strict_types.Value, contractID, bundleID [32]byte) (strict_types.Value, [32]byte, error) {
	mpcProof, dbcProof, err := decodeAnchor(anchor)
	if err != nil {
		return strict_types.Value{}, [32]byte{}, err
	}
	commitment, err := anchors.ConvolveMPC(mpcProof, contractID, bundleID)
	if err != nil {
		return strict_types.Value{}, [32]byte{}, fmt.Errorf("%w: %v", ErrBundleAnchor, err)
	}
	return dbcProof, commitment, nil
}

// validateAnchor checks the witness commitment once per bundle. Individual
// transitions check their own input seals separately.
func validateAnchor(tx *wire.MsgTx, dbcProof strict_types.Value, commitment [32]byte) (CarrierBinding, error) {
	if err := verifyDBC(tx, dbcProof, commitment); err != nil {
		return CarrierBinding{}, err
	}
	return decodeCarrierBinding(dbcProof, commitment)
}

func decodeAnchor(value strict_types.Value) (anchors.MPCProof, strict_types.Value, error) {
	value = value.Unwrap()
	mpcValue, mpcOK := value.Field("mpcProof")
	dbcValue, dbcOK := value.Field("dbcProof")
	posValue, posOK := mpcValue.Unwrap().Field("pos")
	cofactorValue, cofactorOK := mpcValue.Unwrap().Field("cofactor")
	pathValue, pathOK := mpcValue.Unwrap().Field("path")
	pos, posNumberOK := unsignedNumber(posValue)
	cofactor, cofactorNumberOK := unsignedNumber(cofactorValue)
	pathValue = pathValue.Unwrap()
	if !mpcOK || !dbcOK || !posOK || !cofactorOK || !pathOK || !posNumberOK || pos > math.MaxUint32 ||
		!cofactorNumberOK || cofactor > math.MaxUint16 || pathValue.Kind != strict_types.ValueList {
		return anchors.MPCProof{}, strict_types.Value{}, ErrBundleAnchor
	}
	proof := anchors.MPCProof{Position: uint32(pos), Cofactor: uint16(cofactor), Path: make([][32]byte, 0, len(pathValue.Items))}
	for _, item := range pathValue.Items {
		raw, ok := item.Bytes()
		if !ok || len(raw) != 32 {
			return anchors.MPCProof{}, strict_types.Value{}, ErrBundleAnchor
		}
		var hash [32]byte
		copy(hash[:], raw)
		proof.Path = append(proof.Path, hash)
	}
	return proof, dbcValue.Unwrap(), nil
}

func verifyDBC(tx *wire.MsgTx, proof strict_types.Value, commitment [32]byte) error {
	if proof.Kind != strict_types.ValueUnion {
		return ErrBundleAnchor
	}
	carrier := firstCarrier(tx)
	if carrier == nil {
		return ErrBundleAnchor
	}
	switch proof.Name {
	case "opret":
		if err := anchors.VerifyOpretScript(carrier.PkScript, commitment); err != nil {
			return fmt.Errorf("%w: %v", ErrBundleAnchor, err)
		}
	case "tapret":
		if proof.Inner == nil || len(carrier.PkScript) != 34 || carrier.PkScript[0] != 0x51 || carrier.PkScript[1] != 0x20 {
			return ErrBundleAnchor
		}
		internal, nonce, partner, err := decodeTapretProof(proof.Inner.Unwrap())
		if err != nil {
			return err
		}
		outputKey, err := anchors.TapretOutputKeyWithPartner(internal, commitment, nonce, partner)
		if err != nil || !bytes.Equal(carrier.PkScript[2:], outputKey[:]) {
			return ErrBundleAnchor
		}
	default:
		return ErrBundleAnchor
	}
	return nil
}

func decodeCarrierBinding(proof strict_types.Value, commitment [32]byte) (CarrierBinding, error) {
	if proof.Kind != strict_types.ValueUnion {
		return CarrierBinding{}, ErrBundleAnchor
	}
	switch proof.Name {
	case "opret":
		return CarrierBinding{CommitmentMethod: "opret1st"}, nil
	case "tapret":
		if proof.Inner == nil {
			return CarrierBinding{}, ErrBundleAnchor
		}
		internal, nonce, partner, err := decodeTapretProof(proof.Inner.Unwrap())
		if err != nil {
			return CarrierBinding{}, err
		}
		root, err := anchors.TapretMerkleRoot(commitment, nonce, partner)
		if err != nil {
			return CarrierBinding{}, err
		}
		return CarrierBinding{
			CommitmentMethod: "tapret1st", InternalKey: internal, TapretRoot: root,
			TapretProof: append([]byte(nil), proof.Encoded...),
		}, nil
	default:
		return CarrierBinding{}, ErrBundleAnchor
	}
}

func firstCarrier(tx *wire.MsgTx) *wire.TxOut {
	for _, output := range tx.TxOut {
		if (len(output.PkScript) > 0 && output.PkScript[0] == 0x6a) ||
			(len(output.PkScript) == 34 && output.PkScript[0] == 0x51 && output.PkScript[1] == 0x20) {
			return output
		}
	}
	return nil
}
