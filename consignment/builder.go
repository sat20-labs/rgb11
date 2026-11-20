package consignment

import (
	"errors"

	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.2
// Upstream-Commit: a15396db9dee9ed097b770c0b42a2450cbe578c0
// Upstream-File: src/persistence/stock.rs
// Translation-Revision: 3

var ErrBuildConsignment = errors.New("unable to build RGB11 transfer consignment")

// BuildTransfer appends a witness bundle to validated contract history and
// checks that the requested beneficiaries are assigned state in the new bundle.
// Beneficiary selection is local to the builder.
func BuildTransfer(base *Container, witnessBundle strict_types.Value, beneficiaries [][32]byte) (*Container, error) {
	if base == nil || !base.StructuralValid || len(beneficiaries) > 0xffff {
		return nil, ErrBuildConsignment
	}
	bundleValue, ok := witnessBundle.Unwrap().Field("bundle")
	if !ok {
		return nil, ErrBuildConsignment
	}
	bundle, err := operations.CommitBundle(bundleValue)
	if err != nil {
		return nil, err
	}
	if len(beneficiaries) != 0 {
		wanted := make(map[[32]byte]struct{}, len(beneficiaries))
		for _, secret := range beneficiaries {
			if _, duplicate := wanted[secret]; duplicate {
				return nil, ErrBuildConsignment
			}
			wanted[secret] = struct{}{}
		}
		for _, transition := range bundle.Transitions {
			err := visitAssignments(transition, func(_ uint64, _ uint16, kind string, seal strict_types.Value) error {
				secret, err := operations.AssignmentSecret(kind, seal)
				if err == nil {
					delete(wanted, secret)
				}
				return err
			})
			if err != nil {
				return nil, err
			}
		}
		if len(wanted) != 0 {
			return nil, ErrBuildConsignment
		}
	}
	registry, err := valueRegistry(base.Value)
	if err != nil {
		return nil, err
	}

	value := base.Value.Clone()
	transfer := fieldPointer(&value, "transfer")
	bundles := fieldPointer(&value, "bundles")
	if transfer == nil || bundles == nil {
		return nil, ErrBuildConsignment
	}
	*transfer = strict_types.Value{Kind: strict_types.ValueEnum, Name: "true", Text: "true", Tag: 1}
	bundles = unwrapPointer(bundles)
	if bundles.Kind != strict_types.ValueList || len(bundles.Items) >= int(^uint32(0)) {
		return nil, ErrBuildConsignment
	}
	bundles.Items = append(bundles.Items, witnessBundle.Clone())
	encoded, err := registry.Encode("RGBStd", "Consignmenttrue", value)
	if err != nil {
		return nil, err
	}
	rebuilt, err := registry.Decode("RGBStd", "Consignmenttrue", encoded)
	if err != nil {
		return nil, err
	}
	result := *base
	result.Value = rebuilt
	result.Armor = nil
	result.ConsensusValid = false
	return &result, nil
}
