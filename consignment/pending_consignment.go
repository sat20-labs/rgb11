package consignment

import (
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/wire"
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

// PendingValidation is the existing SAT20 handle for an offline-validated
// snapshot. Finalize resolves current chain evidence again on every call.
type PendingValidation struct {
	consignment pendingConsignment
}

// pendingConsignment corresponds to rgb-ops::PendingConsignment. It binds the
// checked container to the pending consensus result. Wallet projection stays
// a separate adapter, not a field of the consensus result.
type pendingConsignment struct {
	container  *Container
	pending    pendingValidation
	projection currentStateProjection
}

func (p *PendingValidation) Witnesses() [][32]byte {
	if p == nil {
		return nil
	}
	return append([][32]byte(nil), p.consignment.pending.witnesses...)
}
func (p *PendingValidation) Claims() []schemas.LockClaim {
	if p == nil {
		return nil
	}
	return append([]schemas.LockClaim(nil), p.consignment.pending.claims...)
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
	return snapshot.buildPendingValidation()
}

// buildPendingValidation borrows c. Ordinary Validate finalizes it in the
// same call; ValidateDeterministic calls it on an owned snapshot.
func (c *Container) buildPendingValidation() (*PendingValidation, error) {
	pending := &PendingValidation{consignment: pendingConsignment{container: c}}
	report, err := c.validateMode(nil, false, false, nil, pending)
	if err != nil {
		return nil, err
	}
	pending.consignment.pending.witnesses = report.WitnessTxIDs
	pending.consignment.pending.claims = report.Claims
	if len(report.Claims) != 0 {
		// Pin the already decoded genesis's bridge before any resolver
		// callbacks. Surface lookup errors only at the claim stage.
		pending.consignment.pending.bridge, pending.consignment.pending.bridgeErr = claimBridgeLocation(c.Value)
	}
	return pending, nil
}

func (p *PendingValidation) Finalize(chain BitcoinResolver, claims ClaimResolver) (Validation, error) {
	if p == nil || p.consignment.container == nil {
		return Validation{}, ErrContainerType
	}
	if chain == nil {
		return Validation{}, ErrWitnessUnresolved
	}
	if claims != nil {
		chain = claimChainResolver{chain, claims}
	}
	// checkChainNet copies the chain identifier before calling the resolver.
	if err := checkChainNet(p.consignment.container.Value, chain); err != nil {
		return Validation{}, err
	}
	report, err := p.consignment.pending.resolveAll(chain)
	if err != nil {
		return report, err
	}
	return p.consignment.projection.project(report, chain)
}

type claimChainResolver struct {
	BitcoinResolver
	ClaimResolver
}

func (r claimChainResolver) GetBlockHeader(height uint32) (*wire.BlockHeader, error) {
	return getBlockHeader(r.BitcoinResolver, height)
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

func claimBridgeLocation(value strict_types.Value) (schemas.BridgeLocation, error) {
	genesis, ok := value.Field("genesis")
	if !ok {
		return schemas.BridgeLocation{}, ErrContainerType
	}
	return schemas.BfaBridgeLocation(genesis)
}

func confirmClaims(value strict_types.Value, claims []schemas.LockClaim, resolver BitcoinResolver) error {
	return confirmClaimsAtBridge(claims, resolver, func() (schemas.BridgeLocation, error) {
		return claimBridgeLocation(value)
	})
}

func confirmClaimsAtBridge(claims []schemas.LockClaim, resolver BitcoinResolver, bridge func() (schemas.BridgeLocation, error)) error {
	if len(claims) == 0 {
		return nil
	}
	r, ok := resolver.(ClaimResolver)
	if !ok || r == nil {
		return ErrClaimsPending
	}
	location, err := bridge()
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
