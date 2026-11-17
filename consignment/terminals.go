package consignment

import (
	"errors"
	"math"

	"github.com/sat20-labs/rgb11/consensus"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.1
// Upstream-Commit: 56fb6bad6e51908e296cc6c25ad2fecde3f6977f
// Upstream-File: src/operation/bundle.rs
// Upstream-File: src/validation/validator.rs
// Translation-Revision: 2

var ErrTerminalMismatch = errors.New("RGB11 terminal does not identify an unspent bundle assignment")

func validateTerminals(value strict_types.Value, consumed map[schemas.InputRef]struct{}) error {
	version, _ := value.Field("version")
	if version.Unwrap().Tag != 1 {
		return nil
	}
	terminals, ok := value.Field("terminals")
	terminals = terminals.Unwrap()
	bundles, bundlesOK := value.Field("bundles")
	bundles = bundles.Unwrap()
	transfer, transferOK := value.Field("transfer")
	isTransfer, boolOK := transfer.Bool()
	if !ok || !bundlesOK || !transferOK || !boolOK || terminals.Kind != strict_types.ValueMap || bundles.Kind != strict_types.ValueList {
		return ErrContainerType
	}
	if !isTransfer && (len(terminals.Entries) != 0 || len(bundles.Items) != 0) {
		return ErrContainerType
	}
	// Index all assignments, including concealed ones, not only wallet outputs.
	index := make(map[[32]byte]map[string][]schemas.InputRef)
	for _, witness := range bundles.Items {
		bundleValue, ok := witness.Unwrap().Field("bundle")
		if !ok {
			return operations.ErrInvalidBundle
		}
		bundle, err := operations.CommitBundle(bundleValue)
		if err != nil {
			return err
		}
		assignments := make(map[string][]schemas.InputRef)
		for _, transition := range bundle.Transitions {
			op, err := operations.CommitTransition(transition)
			if err != nil {
				return err
			}
			values, ok := transition.Field("assignments")
			values = values.Unwrap()
			if !ok || values.Kind != strict_types.ValueMap {
				return ErrTerminalMismatch
			}
			for _, entry := range values.Entries {
				ty, ok := unsignedNumber(entry.Key)
				typed := entry.Value.Unwrap()
				if !ok || typed.Inner == nil {
					return ErrTerminalMismatch
				}
				list := typed.Inner.Unwrap()
				if list.Kind != strict_types.ValueList && list.Kind != strict_types.ValueSet {
					return ErrTerminalMismatch
				}
				for i, item := range list.Items {
					if i > math.MaxUint16 {
						return ErrTerminalMismatch
					}
					kind, seal, _, err := operations.AssignmentParts(item)
					if err != nil {
						return err
					}
					encoded, err := terminalSealBytes(kind, seal)
					if err != nil {
						return err
					}
					ref := schemas.InputRef{OperationID: op.OperationID, AssignmentType: ty, Index: uint16(i)}
					key := string(encoded)
					assignments[key] = append(assignments[key], ref)
				}
			}
		}
		if _, duplicate := index[bundle.BundleID]; duplicate {
			return operations.ErrInvalidBundle
		}
		index[bundle.BundleID] = assignments
	}
	for _, terminal := range terminals.Entries {
		raw, ok := terminal.Key.Bytes()
		if !ok || len(raw) != 32 {
			return ErrTerminalMismatch
		}
		var id [32]byte
		copy(id[:], raw)
		assignments, ok := index[id]
		if !ok {
			return ErrTerminalMismatch
		}
		seals := terminal.Value.Unwrap()
		if seals.Kind != strict_types.ValueSet && seals.Kind != strict_types.ValueList {
			return ErrTerminalMismatch
		}
		for _, item := range seals.Items {
			item = item.Unwrap()
			if item.Kind != strict_types.ValueUnion || item.Inner == nil {
				return ErrTerminalMismatch
			}
			encoded, err := terminalSealBytes(item.Name, *item.Inner)
			if err != nil {
				return err
			}
			refs := assignments[string(encoded)]
			if len(refs) == 0 {
				return ErrTerminalMismatch
			}
			for _, ref := range refs {
				if _, spent := consumed[ref]; spent {
					return ErrTerminalMismatch
				}
			}
		}
	}
	return nil
}

func terminalSealHash(kind string, seal strict_types.Value) ([32]byte, error) {
	raw, err := terminalSealBytes(kind, seal)
	if err != nil {
		return [32]byte{}, err
	}
	if raw[0] == 1 {
		var hash [32]byte
		copy(hash[:], raw[1:])
		return hash, nil
	}
	return consensus.TaggedHash(consensus.SecretSealCommitmentTag, raw[1:]), nil
}

// Official rc1 matches BuilderSeal by variant and complete seal value, not by
// its concealed commitment. A revealed assignment needs a revealed terminal.
func terminalSealBytes(kind string, seal strict_types.Value) ([]byte, error) {
	if kind == "concealed" || kind == "confidentialSeal" {
		raw, ok := seal.Bytes()
		if !ok || len(raw) != 32 {
			return nil, ErrTerminalMismatch
		}
		return append([]byte{1}, raw...), nil
	}
	if kind != "revealed" {
		return nil, ErrTerminalMismatch
	}
	// The placeholder is used only to decode a witness-relative seal. Its bytes
	// are not included in the canonical witness-relative disclosure.
	placeholder := [32]byte{1}
	outpoint, blinding, relative, err := assignmentOutpoint(seal, placeholder)
	if err != nil {
		return nil, err
	}
	raw, err := canonicalSealDisclosure(outpoint, blinding, relative)
	if err != nil {
		return nil, err
	}
	return append([]byte{0}, raw...), nil
}
