package consignment

import (
	"errors"
	"fmt"

	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

var ErrExternalAnchorsPending = errors.New("RGB11 external anchors pending")
var ErrAnchorChain = errors.New("RGB11 external anchor chain mismatch")
var ErrAnchorUnconfirmed = errors.New("RGB11 external anchor is unconfirmed")

// AnchorResolver supplies external facts, never an RGB balance. Implementations
// must check the event's bridge address, operation, amount and after-block bound.
type AnchorResolver interface {
	RGB11EVMChainID() (uint64, error)
	ConfirmRGB11Anchor(schemas.BridgeLocation, schemas.ExternalAnchor) (bool, error)
}

// PendingValidation owns a snapshot. No caller-supplied boolean can discharge
// its obligations. Finalize freshly verifies the snapshot against chain facts.
type PendingValidation struct {
	container *Container
	witnesses [][32]byte
	anchors   []schemas.ExternalAnchor
}

func (p *PendingValidation) Witnesses() [][32]byte {
	if p == nil {
		return nil
	}
	return append([][32]byte(nil), p.witnesses...)
}
func (p *PendingValidation) ExternalAnchors() []schemas.ExternalAnchor {
	if p == nil {
		return nil
	}
	return append([]schemas.ExternalAnchor(nil), p.anchors...)
}
func (c *Container) ValidateDeterministic() (*PendingValidation, error) {
	if c == nil {
		return nil, ErrContainerType
	}
	c.ConsensusValid = false
	snapshot := *c
	snapshot.Value = c.Value.Clone()
	if c.Definition != nil {
		d := *c.Definition
		d.Schema, d.Types, d.Scripts = d.Schema.Clone(), d.Types.Clone(), d.Scripts.Clone()
		snapshot.Definition = &d
	}
	report, err := snapshot.validateMode(nil, false, false, nil, true)
	if err != nil {
		return nil, err
	}
	return &PendingValidation{container: &snapshot, witnesses: report.WitnessTxIDs, anchors: report.ExternalAnchors}, nil
}
func (p *PendingValidation) Finalize(chain BitcoinResolver, anchors AnchorResolver) (Validation, error) {
	if p == nil || p.container == nil {
		return Validation{}, ErrContainerType
	}
	return p.container.ValidateWithAnchors(chain, anchors)
}

type anchorChainResolver struct {
	BitcoinResolver
	AnchorResolver
}

func (r anchorChainResolver) CheckRGB11ChainNet(value strict_types.Value) error {
	checker, ok := r.BitcoinResolver.(ChainNetResolver)
	if !ok {
		return ErrChainNetUnverified
	}
	return checker.CheckRGB11ChainNet(value)
}
func (c *Container) ValidateWithAnchors(chain BitcoinResolver, anchors AnchorResolver) (Validation, error) {
	if chain == nil {
		if c != nil {
			c.ConsensusValid = false
		}
		return Validation{}, ErrWitnessUnresolved
	}
	if anchors == nil {
		return c.Validate(chain)
	}
	return c.Validate(anchorChainResolver{chain, anchors})
}

func confirmAnchors(value strict_types.Value, anchors []schemas.ExternalAnchor, resolver BitcoinResolver) error {
	if len(anchors) == 0 {
		return nil
	}
	r, ok := resolver.(AnchorResolver)
	if !ok || r == nil {
		return ErrExternalAnchorsPending
	}
	genesis, ok := value.Field("genesis")
	if !ok {
		return ErrContainerType
	}
	location, err := schemas.BfaBridgeLocation(genesis)
	if err != nil {
		return err
	}
	chainID, err := r.RGB11EVMChainID()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrExternalAnchorsPending, err)
	}
	if chainID != location.ChainID {
		return ErrAnchorChain
	}
	seen := make(map[schemas.ExternalAnchor]bool)
	for _, anchor := range anchors {
		if seen[anchor] {
			continue
		}
		confirmed, err := r.ConfirmRGB11Anchor(location, anchor)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrExternalAnchorsPending, err)
		}
		if !confirmed {
			return ErrAnchorUnconfirmed
		}
		seen[anchor] = true
	}
	return nil
}
