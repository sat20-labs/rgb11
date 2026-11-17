package consignment

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sort"

	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.1
// Upstream-Commit: 55918e00629fe103d0de1e7392bf3a20dec305d8
// Upstream-File: src/persistence/stock.rs
// Translation-Revision: 2

var ErrBuildConsignment = errors.New("unable to build RGB11 transfer consignment")

// BuildTransfer appends a witness bundle to validated contract history and
// selects terminals by seal commitment. Each terminal retains the actual
// revealed or concealed BuilderSeal present in the witness bundle.
func BuildTransfer(base *Container, witnessBundle strict_types.Value, terminalSecrets [][32]byte) (*Container, error) {
	if base == nil || !base.StructuralValid || len(terminalSecrets) > 0xffff {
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
	registry, err := valueRegistry(base.Value)
	if err != nil {
		return nil, err
	}
	bundleID, err := registry.Decode("RGBCommit", "BundleId", bundle.BundleID[:])
	if err != nil {
		return nil, err
	}
	var terminalEntries []strict_types.Entry
	if len(terminalSecrets) > 0 {
		secretBytes, err := selectTerminalSeals(bundle.Transitions, terminalSecrets)
		if err != nil {
			return nil, err
		}
		secretSet, err := registry.Decode("RGBStd", "TerminalSeals", secretBytes)
		if err != nil {
			return nil, err
		}
		terminalEntries = []strict_types.Entry{{Key: bundleID, Value: secretSet}}
	}

	value := base.Value.Clone()
	transfer := fieldPointer(&value, "transfer")
	terminals := fieldPointer(&value, "terminals")
	bundles := fieldPointer(&value, "bundles")
	if transfer == nil || terminals == nil || bundles == nil {
		return nil, ErrBuildConsignment
	}
	*transfer = strict_types.Value{Kind: strict_types.ValueEnum, Name: "true", Text: "true", Tag: 1}
	terminals = unwrapPointer(terminals)
	if terminals.Kind != strict_types.ValueMap {
		return nil, ErrBuildConsignment
	}
	terminals.Entries = terminalEntries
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

// As in the official stock builder, copy only seals actually assigned by the
// selected bundle. This never invents a concealed counterpart for a disclosure.
func selectTerminalSeals(transitions []strict_types.Value, secrets [][32]byte) ([]byte, error) {
	wanted := make(map[[32]byte]bool, len(secrets))
	for _, secret := range secrets {
		if _, duplicate := wanted[secret]; duplicate {
			return nil, ErrBuildConsignment
		}
		wanted[secret] = false
	}
	selected := make(map[string][]byte)
	for _, transition := range transitions {
		assignments, ok := transition.Field("assignments")
		assignments = assignments.Unwrap()
		if !ok || assignments.Kind != strict_types.ValueMap {
			return nil, ErrBuildConsignment
		}
		for _, entry := range assignments.Entries {
			typed := entry.Value.Unwrap()
			if typed.Inner == nil {
				return nil, ErrBuildConsignment
			}
			for _, item := range typed.Inner.Unwrap().Items {
				kind, seal, _, err := operations.AssignmentParts(item)
				if err != nil {
					return nil, err
				}
				secret, err := terminalSealHash(kind, seal)
				if err != nil {
					return nil, err
				}
				if _, requested := wanted[secret]; !requested {
					continue
				}
				raw, err := terminalSealBytes(kind, seal)
				if err != nil {
					return nil, err
				}
				wanted[secret] = true
				selected[string(raw)] = raw
			}
		}
	}
	for _, found := range wanted {
		if !found {
			return nil, ErrBuildConsignment
		}
	}
	if len(selected) == 0 || len(selected) > 0xffff {
		return nil, ErrBuildConsignment
	}
	seals := make([][]byte, 0, len(selected))
	for _, raw := range selected {
		seals = append(seals, raw)
	}
	// TerminalSeals is a list, not an ordered set. Keep deterministic encoding;
	// concealed-only terminals retain their existing secret-byte ordering.
	sort.Slice(seals, func(i, j int) bool { return bytes.Compare(seals[i], seals[j]) < 0 })
	raw := make([]byte, 2)
	binary.LittleEndian.PutUint16(raw, uint16(len(seals)))
	for _, seal := range seals {
		raw = append(raw, seal...)
	}
	return raw, nil
}
