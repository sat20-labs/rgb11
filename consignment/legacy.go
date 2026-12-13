package consignment

import (
	"fmt"

	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

// UpgradeV0 implements the official ConsignmentV0::into_v1 transformation.
// V1 drops the legacy terminals, schema, types and scripts.
// V0 txid-only witnesses require independent Bitcoin resolution.
func UpgradeV0(value strict_types.Value, resolver BitcoinResolver) (strict_types.Value, error) {
	return upgradeV0(value, resolver, false)
}

func upgradeV0(value strict_types.Value, resolver BitcoinResolver, versionsChecked bool) (strict_types.Value, error) {
	value = value.Clone()
	version, ok := value.Field("version")
	if !ok || version.Unwrap().Kind != strict_types.ValueEnum || version.Unwrap().Tag != 0 {
		return strict_types.Value{}, ErrContainerVersion
	}
	registry, err := strict_types.RC2Registry()
	if err != nil {
		return strict_types.Value{}, err
	}
	genesis, genOK := value.Field("genesis")
	transfer, txOK := value.Field("transfer")
	bundles, bundleOK := value.Field("bundles")
	bundles = bundles.Unwrap()
	if !genOK || !txOK || !bundleOK || bundles.Kind != strict_types.ValueList {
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
	converted := make([]strict_types.Value, 0, len(bundles.Items))
	for _, bundle := range bundles.Items {
		witness, wOK := bundle.Field("pubWitness")
		anchor, aOK := bundle.Field("anchor")
		transition, tOK := bundle.Field("bundle")
		witness = witness.Unwrap()
		if !wOK || !aOK || !tOK || witness.Kind != strict_types.ValueUnion || witness.Inner == nil {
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
		raw = append(raw, anchor.Encoded...)
		raw = append(raw, transition.Encoded...)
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
