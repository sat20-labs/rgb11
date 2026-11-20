package consignment

import (
	"errors"
	"fmt"

	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

var ErrClaimsPending = errors.New("RGB11 bridge claims pending")
var ErrClaimChain = errors.New("RGB11 bridge claim chain mismatch")
var ErrClaimUnconfirmed = errors.New("RGB11 bridge claim is unconfirmed")

// ClaimResolver supplies external facts, never an RGB balance. Implementations
// must check the bridge address, LockID, exact amount and exclusive before-block bound.
type ClaimResolver interface {
	RGB11EVMChainID() (uint64, error)
	ConfirmRGB11Claim(schemas.BridgeLocation, schemas.LockClaim) (bool, error)
}

// PendingValidation owns a snapshot. No caller-supplied boolean can discharge
// its obligations. Finalize freshly verifies the snapshot against chain facts.
type PendingValidation struct {
	container *Container
	witnesses [][32]byte
	claims    []schemas.LockClaim
}

func (p *PendingValidation) Witnesses() [][32]byte {
	if p == nil {
		return nil
	}
	return append([][32]byte(nil), p.witnesses...)
}
func (p *PendingValidation) Claims() []schemas.LockClaim {
	if p == nil {
		return nil
	}
	return append([]schemas.LockClaim(nil), p.claims...)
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
	return &PendingValidation{container: &snapshot, witnesses: report.WitnessTxIDs, claims: report.Claims}, nil
}
func (p *PendingValidation) Finalize(chain BitcoinResolver, claims ClaimResolver) (Validation, error) {
	if p == nil || p.container == nil {
		return Validation{}, ErrContainerType
	}
	return p.container.ValidateWithClaims(chain, claims)
}

type claimChainResolver struct {
	BitcoinResolver
	ClaimResolver
}

func (r claimChainResolver) CheckRGB11ChainNet(value strict_types.Value) error {
	checker, ok := r.BitcoinResolver.(ChainNetResolver)
	if !ok {
		return ErrChainNetUnverified
	}
	return checker.CheckRGB11ChainNet(value)
}
func (c *Container) ValidateWithClaims(chain BitcoinResolver, claims ClaimResolver) (Validation, error) {
	if chain == nil {
		if c != nil {
			c.ConsensusValid = false
		}
		return Validation{}, ErrWitnessUnresolved
	}
	if claims == nil {
		return c.Validate(chain)
	}
	return c.Validate(claimChainResolver{chain, claims})
}

func confirmClaims(value strict_types.Value, claims []schemas.LockClaim, resolver BitcoinResolver) error {
	if len(claims) == 0 {
		return nil
	}
	r, ok := resolver.(ClaimResolver)
	if !ok || r == nil {
		return ErrClaimsPending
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
		return fmt.Errorf("%w: %v", ErrClaimsPending, err)
	}
	if chainID != location.ChainID {
		return ErrClaimChain
	}
	seen := make(map[schemas.LockClaim]bool)
	for _, claim := range claims {
		if seen[claim] {
			continue
		}
		confirmed, err := r.ConfirmRGB11Claim(location, claim)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrClaimsPending, err)
		}
		if !confirmed {
			return ErrClaimUnconfirmed
		}
		seen[claim] = true
	}
	return nil
}
