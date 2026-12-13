package consignment

import (
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/strict_types"
)

type spvResolver struct {
	vectorResolver
	header       *wire.BlockHeader
	headerErr    error
	headerReads  int
	witnessReads int
}

func (r *spvResolver) GetBlockHeader(height uint32) (*wire.BlockHeader, error) {
	r.headerReads++
	if height != 1 {
		return nil, errors.New("unexpected fixture height")
	}
	return r.header, r.headerErr
}

func (r *spvResolver) ResolveRGB11Witness(id [32]byte) (WitnessEvidence, error) {
	r.witnessReads++
	return r.vectorResolver.ResolveRGB11Witness(id)
}

func TestRC3SpvWitnessResolution(t *testing.T) {
	for _, test := range []struct {
		name                                string
		rootMismatch                        bool
		headerErr                           error
		wantWitness, wantMined, wantWarning int
		wantErr                             error
	}{
		{name: "best-chain header", wantMined: 1},
		{name: "stale proof", rootMismatch: true, wantWitness: 1, wantWarning: 1},
		{name: "headers unsupported", headerErr: ErrBlockHeaderNotSupported, wantWitness: 1},
		{name: "header lookup failed", headerErr: errors.New("fixture header lookup failed"), wantErr: ErrWitnessUnresolved},
	} {
		t.Run(test.name, func(t *testing.T) {
			container, base := loadValidationVector(t)
			root := chainhash.Hash(base.txid)
			if test.rootMismatch {
				root[0] ^= 1
			}
			resolver := &spvResolver{vectorResolver: base, header: &wire.BlockHeader{
				MerkleRoot: root, Timestamp: time.Unix(1231006505, 0),
			}, headerErr: test.headerErr}
			height, pos := uint64(1), uint64(0)
			proof := strict_types.Value{Kind: strict_types.ValueStruct, Fields: []strict_types.Field{
				{Name: "blockHeight", Value: strict_types.Value{Kind: strict_types.ValueNumber, Unsigned: &height}},
				{Name: "pos", Value: strict_types.Value{Kind: strict_types.ValueNumber, Unsigned: &pos}},
				{Name: "merkle", Value: strict_types.Value{Kind: strict_types.ValueList}},
			}}
			bundles, ok := container.Value.Field("bundles")
			if !ok || len(bundles.Items) != 1 {
				t.Fatal("expected one fixture bundle")
			}
			bundle := bundles.Items[0]
			for i := range bundle.Fields {
				if bundle.Fields[i].Name == "spvProof" {
					bundle.Fields[i].Value = strict_types.Value{
						Kind: strict_types.ValueUnion, Tag: 1, Name: "some", Inner: &proof,
					}
				}
			}
			pending, err := container.ValidateDeterministic()
			if err != nil || container.ConsensusValid || resolver.headerReads != 0 || resolver.witnessReads != 0 {
				t.Fatalf("offline phase resolved external facts: pending=%v, err=%v", pending != nil, err)
			}
			for _, evaluate := range []struct {
				name string
				run  func() (Validation, error)
			}{
				{"ordinary", func() (Validation, error) { return container.Validate(resolver) }},
				{"pending", func() (Validation, error) { return pending.Finalize(resolver, nil) }},
			} {
				t.Run(evaluate.name, func(t *testing.T) {
					resolver.headerReads, resolver.witnessReads = 0, 0
					report, err := evaluate.run()
					if !errors.Is(err, test.wantErr) {
						t.Fatalf("validation: %v, want %v", err, test.wantErr)
					}
					if resolver.headerReads != 1 || resolver.witnessReads != test.wantWitness ||
						report.MinedWitnesses != test.wantMined || len(report.InvalidSpvProofs) != test.wantWarning {
						t.Fatalf("header reads=%d, witness reads=%d, mined=%d, warnings=%d",
							resolver.headerReads, resolver.witnessReads, report.MinedWitnesses, len(report.InvalidSpvProofs))
					}
				})
			}

		})
	}
}
