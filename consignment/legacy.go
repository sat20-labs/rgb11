package consignment

import (
	"fmt"

	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

const containerVerV0 uint8 = 0

// consignmentV0 carries the additional committed fields of the legacy format.
type consignmentV0 struct {
	consignment
	terminals, schema, types, scripts  strict_types.Value
	hasTerminals, hasTypes, hasScripts bool
}

func readConsignmentV0(value strict_types.Value, common consignment) (v consignmentV0) {
	v.consignment = common
	v.terminals, v.hasTerminals = value.Field("terminals")
	v.schema, _ = value.Field("schema")
	v.types, v.hasTypes = value.Field("types")
	v.scripts, v.hasScripts = value.Field("scripts")
	return v
}

type witnessBundleV0 struct {
	pubWitness, anchor, bundle          strict_types.Value
	hasPubWitness, hasAnchor, hasBundle bool
}

func readWitnessBundleV0(value strict_types.Value) (w witnessBundleV0) {
	w.pubWitness, w.hasPubWitness = value.Field("pubWitness")
	w.anchor, w.hasAnchor = value.Field("anchor")
	w.bundle, w.hasBundle = value.Field("bundle")
	return w
}

func (w witnessBundleV0) pubWitnessValue() (strict_types.Value, bool) {
	return w.pubWitness, w.hasPubWitness
}

// UpgradeV0 implements the official ConsignmentV0::into_v1 transformation.
// V1 drops the legacy terminals, schema, types and scripts.
// V0 txid-only witnesses require independent Bitcoin resolution.
func UpgradeV0(value strict_types.Value, resolver BitcoinResolver) (strict_types.Value, error) {
	return upgradeV0(value, resolver, false)
}

func upgradeV0(value strict_types.Value, resolver BitcoinResolver, versionsChecked bool) (strict_types.Value, error) {
	value = value.Clone()
	legacy := readConsignmentV0(value, readConsignment(value))
	version := legacy.version
	if !legacy.hasVersion || version.Unwrap().Kind != strict_types.ValueEnum || version.Unwrap().Tag != containerVerV0 {
		return strict_types.Value{}, ErrContainerVersion
	}
	registry, err := strict_types.RC2Registry()
	if err != nil {
		return strict_types.Value{}, err
	}
	genesis, transfer := legacy.genesis, legacy.transfer
	bundles, ok := legacy.witnessBundles()
	if !legacy.hasGenesis || !legacy.hasTransfer || !ok {
		return strict_types.Value{}, ErrContainerType
	}
	if !versionsChecked {
		if err := validateOperationVersions(value); err != nil {
			return strict_types.Value{}, err
		}
	}
	// The assignment representation changed, but its strict wire layout did not.
	genesis, err = registry.Decode("RGBCommit", "Genesis", genesis.Encoded)
	if err != nil {
		return strict_types.Value{}, err
	}
	converted := make([]strict_types.Value, 0, len(bundles))
	for _, raw := range bundles {
		bundle := readWitnessBundleV0(raw)
		witness := bundle.pubWitness.Unwrap()
		if !bundle.hasPubWitness || !bundle.hasAnchor || !bundle.hasBundle || witness.Kind != strict_types.ValueUnion || witness.Inner == nil {
			return strict_types.Value{}, ErrContainerType
		}
		var tx strict_types.Value
		switch witness.Name {
		case "tx":
			tx = *witness.Inner
		case "txid":
			resolved, _, _, err := resolveWitness(witness, resolver)
			if err != nil {
				return strict_types.Value{}, err
			}
			// Use the existing canonical Bitcoin strict encoder, not Bitcoin wire bytes.
			rawTx, encodeErr := operations.StrictBitcoinTx(resolved)
			if encodeErr != nil {
				return strict_types.Value{}, encodeErr
			}
			tx, err = registry.Decode("Bitcoin", "Tx", rawTx)
			if err != nil {
				return strict_types.Value{}, err
			}
		default:
			return strict_types.Value{}, ErrWitnessUnresolved
		}
		raw := append(append([]byte(nil), tx.Encoded...), 0) // Option<SpvProof>::None
		raw = append(raw, bundle.anchor.Encoded...)
		raw = append(raw, bundle.bundle.Encoded...)
		rebuilt, err := registry.Decode("RGBStd", "WitnessBundle", raw)
		if err != nil {
			return strict_types.Value{}, err
		}
		converted = append(converted, rebuilt)
	}
	result := strict_types.Value{Kind: strict_types.ValueStruct, Fields: []strict_types.Field{
		{Name: "version", Value: strict_types.Value{Kind: strict_types.ValueEnum, Tag: 1}},
		{Name: "transfer", Value: transfer},
		{Name: "genesis", Value: genesis}, {Name: "bundles", Value: strict_types.Value{Kind: strict_types.ValueList, Items: converted}},
	}}
	isTransfer, ok := transfer.Bool()
	if !ok {
		return strict_types.Value{}, ErrContainerType
	}
	name := "Consignmentfalse"
	if isTransfer {
		name = "Consignmenttrue"
	}
	raw, err := registry.Encode("RGBStd", name, result)
	if err != nil {
		return strict_types.Value{}, fmt.Errorf("upgrade v0: %w", err)
	}
	return registry.Decode("RGBStd", name, raw)
}
