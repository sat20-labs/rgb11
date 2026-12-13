package operations

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/sat20-labs/rgb11/consensus"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.2
// Upstream-Commit: f5a353e84719f0a8c076d0e7a6152222f1feb4e1
// Upstream-File: src/operation/bundle.rs
// Translation-Revision: 2

const BundleCommitmentTag = "urn:lnp-bp:rgb:bundle#2024-02-03"

var (
	ErrInvalidBundle        = errors.New("invalid decoded RGB11 transition bundle")
	ErrTransitionIDMismatch = errors.New("RGB11 known transition id mismatch")
	ErrUnrelatedTransition  = errors.New("RGB11 bundle contains an uncommitted transition")
)

// The wire-facing views match TransitionBundle and KnownTransition.
type transitionBundle struct {
	inputMap, knownTransitions       strict_types.Value
	hasInputMap, hasKnownTransitions bool
}

func readTransitionBundle(value strict_types.Value) (b transitionBundle) {
	b.inputMap, b.hasInputMap = value.Field("inputMap")
	b.knownTransitions, b.hasKnownTransitions = value.Field("knownTransitions")
	return b
}

type knownTransition struct {
	opID, transition       strict_types.Value
	hasOpID, hasTransition bool
}

func readKnownTransition(value strict_types.Value) (t knownTransition) {
	t.opID, t.hasOpID = value.Field("opid")
	t.transition, t.hasTransition = value.Field("transition")
	return t
}

type BundleCommitment struct {
	BundleID        [32]byte
	InputOperations map[[32]byte]struct{}
	Transitions     []strict_types.Value
}

// CommitBundle reproduces TransitionBundle::commit_encode. Only inputMap is
// consensus-committed by the BundleId; knownTransitions are disclosures and
// therefore must independently match their OpId and be a subset of inputMap.
func CommitBundle(value strict_types.Value) (BundleCommitment, error) {
	value = value.Unwrap()
	if value.Kind != strict_types.ValueStruct {
		return BundleCommitment{}, ErrInvalidBundle
	}
	bundle := readTransitionBundle(value)
	inputMap := bundle.inputMap
	if !bundle.hasInputMap || inputMap.Unwrap().Kind != strict_types.ValueMap || len(inputMap.Unwrap().Entries) == 0 {
		return BundleCommitment{}, fmt.Errorf("%w: inputMap", ErrInvalidBundle)
	}
	known := bundle.knownTransitions.Unwrap()
	if !bundle.hasKnownTransitions || known.Kind != strict_types.ValueList || len(known.Items) == 0 {
		return BundleCommitment{}, fmt.Errorf("%w: knownTransitions", ErrInvalidBundle)
	}

	report := BundleCommitment{
		BundleID:        consensus.TaggedHash(BundleCommitmentTag, inputMap.Encoded),
		InputOperations: make(map[[32]byte]struct{}, len(inputMap.Entries)),
		Transitions:     make([]strict_types.Value, 0, len(known.Items)),
	}
	for _, entry := range inputMap.Entries {
		opid, ok := entry.Value.Bytes()
		if !ok || len(opid) != 32 {
			return BundleCommitment{}, fmt.Errorf("%w: inputMap operation id", ErrInvalidBundle)
		}
		var id [32]byte
		copy(id[:], opid)
		report.InputOperations[id] = struct{}{}
	}
	for _, item := range known.Items {
		disclosed := readKnownTransition(item.Unwrap())
		transition := disclosed.transition
		declaredBytes, bytesOK := disclosed.opID.Bytes()
		if !disclosed.hasOpID || !disclosed.hasTransition || !bytesOK || len(declaredBytes) != 32 {
			return BundleCommitment{}, fmt.Errorf("%w: known transition", ErrInvalidBundle)
		}
		commitment, err := CommitTransition(transition)
		if err != nil {
			return BundleCommitment{}, err
		}
		if !bytes.Equal(declaredBytes, commitment.OperationID[:]) {
			return BundleCommitment{}, ErrTransitionIDMismatch
		}
		if _, ok := report.InputOperations[commitment.OperationID]; !ok {
			return BundleCommitment{}, ErrUnrelatedTransition
		}
		report.Transitions = append(report.Transitions, transition)
	}
	return report, nil
}
