package consignment

import "github.com/sat20-labs/rgb11/strict_types"

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 47019e182d2203a9adde37a3632a744de8075d84
// Upstream-File: src/containers/anchors.rs

// witnessBundle represents the four fields of the current WitnessBundle.
// Use the original strict values for hashing and decoding; this is not a
// second wire representation.
type witnessBundle struct {
	tx, spvProof, anchor, bundle             strict_types.Value
	hasTx, hasSpvProof, hasAnchor, hasBundle bool
}

func readWitnessBundle(value strict_types.Value) (w witnessBundle) {
	w.tx, w.hasTx = value.Field("tx")
	w.spvProof, w.hasSpvProof = value.Field("spvProof")
	w.anchor, w.hasAnchor = value.Field("anchor")
	w.bundle, w.hasBundle = value.Field("bundle")
	return w
}

// publicWitness adapts v1's mandatory transaction to the existing Bitcoin
// resolver input without introducing a PubWitness field in the v1 format.
func (w *witnessBundle) publicWitness(value strict_types.Value) (strict_types.Value, bool) {
	if w.hasTx {
		return strict_types.Value{Kind: strict_types.ValueUnion, Name: "tx", Tag: 1, Inner: &w.tx}, true
	}
	return readWitnessBundleV0(value).pubWitnessValue()
}
