package consignment

import (
	"errors"
	"fmt"
	"math"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/consensus/validation"
	"github.com/sat20-labs/rgb11/strict_types"
)

// BlockHeaderResolver is the optional header method of the upstream
// ResolveWitness trait. The caller must supply the best-chain header at the
// height on the chain already checked by CheckRGB11ChainNet.
type BlockHeaderResolver interface {
	GetBlockHeader(height uint32) (*wire.BlockHeader, error)
}

var ErrBlockHeaderNotSupported = errors.New("RGB11 resolver does not support block headers")

type InvalidSpvProof struct {
	BundleID [32]byte
	TxID     [32]byte
}

func getBlockHeader(resolver BitcoinResolver, height uint32) (*wire.BlockHeader, error) {
	r, ok := resolver.(BlockHeaderResolver)
	if !ok {
		return nil, ErrBlockHeaderNotSupported
	}
	return r.GetBlockHeader(height)
}

func decodeSpvProof(witnessBundle *witnessBundle) (*validation.SpvProof, error) {
	if !witnessBundle.hasSpvProof {
		return nil, nil
	}
	opt := witnessBundle.spvProof.Unwrap()
	if opt.Kind == strict_types.ValueUnion && opt.Name == "none" {
		return nil, nil
	}
	if opt.Kind != strict_types.ValueUnion || opt.Name != "some" || opt.Inner == nil {
		return nil, validation.ErrSpvInvalidProof
	}
	proof := opt.Inner.Unwrap()
	blockHeight, hasHeight := proof.Field("blockHeight")
	pos, hasPos := proof.Field("pos")
	merkle, hasMerkle := proof.Field("merkle")
	height, heightOK := unsignedNumber(blockHeight)
	position, posOK := unsignedNumber(pos)
	merkle = merkle.Unwrap()
	if !hasHeight || !heightOK || height == 0 || height > math.MaxUint32 || !hasPos ||
		!posOK || position > math.MaxUint32 || !hasMerkle || merkle.Kind != strict_types.ValueList ||
		len(merkle.Items) > validation.SpvMerkleMaxLen {
		return nil, validation.ErrSpvInvalidProof
	}
	siblings := make([]chainhash.Hash, 0, len(merkle.Items))
	for _, item := range merkle.Items {
		hash, ok := item.Bytes()
		if !ok || len(hash) != chainhash.HashSize {
			return nil, validation.ErrSpvInvalidProof
		}
		siblings = append(siblings, chainhash.Hash(hash))
	}
	return &validation.SpvProof{BlockHeight: uint32(height), Pos: uint32(position), Merkle: siblings}, nil
}

// resolveBundleWitness implements the SPV branch in upstream WitnessTask::resolve.
// A fetched but stale/invalid proof falls back to ordinary witness resolution.
// Header provider errors other than NotSupported are not hidden by a fallback.
func resolveBundleWitness(bundle *witnessBundle, publicWitness, chainNet strict_types.Value,
	bundleID [32]byte, resolver BitcoinResolver, allowPrepared bool,
) (*wire.MsgTx, [32]byte, WitnessEvidence, *InvalidSpvProof, error) {
	proof, err := decodeSpvProof(bundle)
	if err != nil {
		return nil, [32]byte{}, WitnessEvidence{}, nil, err
	}
	witness := func() (*wire.MsgTx, [32]byte, error) {
		tx, id, _, err := resolvePreparedWitness(publicWitness, nil)
		return tx, id, err
	}
	fallback := func() (*wire.MsgTx, [32]byte, WitnessEvidence, error) {
		return resolveWitnessWithMode(publicWitness, resolver, allowPrepared)
	}
	return resolveWitnessProof(proof, spvMinTime(chainNet), bundleID, resolver, witness, fallback)
}

func spvMinTime(chainNet strict_types.Value) int64 {
	net := chainNet.Unwrap()
	if net.Tag == 5 || net.Tag == 6 {
		return 1296692202
	}
	return 1231006505
}

// resolveWitnessProof uses the embedded transaction only for valid SPV
// evidence. The pending validation path already proved its txid-bound fields
// and supplies only that txid, so it does not parse the transaction again.
func resolveWitnessProof(proof *validation.SpvProof, minTime int64, bundleID [32]byte, resolver BitcoinResolver,
	witness func() (*wire.MsgTx, [32]byte, error),
	fallback func() (*wire.MsgTx, [32]byte, WitnessEvidence, error),
) (*wire.MsgTx, [32]byte, WitnessEvidence, *InvalidSpvProof, error) {
	var warning *InvalidSpvProof
	if proof != nil && resolver != nil {
		header, err := getBlockHeader(resolver, proof.BlockHeight)
		switch {
		case errors.Is(err, ErrBlockHeaderNotSupported):
			// Older resolvers still use the full-transaction path.
		case err != nil:
			return nil, [32]byte{}, WitnessEvidence{}, nil, fmt.Errorf("%w: %w", ErrWitnessUnresolved, err)
		case header == nil:
			return nil, [32]byte{}, WitnessEvidence{}, nil, ErrWitnessUnresolved
		default:
			embedded, txid, err := witness()
			if err != nil {
				return nil, txid, WitnessEvidence{}, nil, err
			}
			if proof.Validate(chainhash.Hash(txid), header) == nil && header.Timestamp.Unix() >= minTime {
				return embedded, txid, WitnessEvidence{State: WitnessMined, BlockHeight: proof.BlockHeight,
					BlockHash: header.BlockHash().String()}, nil, nil
			}
			warning = &InvalidSpvProof{BundleID: bundleID, TxID: txid}
		}
	}
	tx, id, facts, err := fallback()
	return tx, id, facts, warning, err
}
