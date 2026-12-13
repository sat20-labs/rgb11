package consignment

import (
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/consensus/validation"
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

// PendingValidation owns an offline-validated snapshot. Finalize never trusts
// cached chain facts: it resolves every witness and claim afresh before
// projecting current outputs.
type PendingValidation struct {
	container   *Container
	report      Validation
	tasks       []witnessTask
	states      map[schemas.InputRef]validatedOutput
	historical  map[[32]byte]bool
	genesisID   [32]byte
	genesisOnly bool
	bridge      schemas.BridgeLocation
	bridgeErr   error
}

// witnessTask stores the typed evidence request, not a second copy of the
// bundle. This mirrors the role of upstream validation::WitnessTask.
type witnessTask struct {
	bundleID    [32]byte
	txid        [32]byte
	proof       *validation.SpvProof
	minTime     int64
	transitions int
	claimsEnd   int
}

func (t witnessTask) resolve(chain BitcoinResolver) ([32]byte, WitnessEvidence, *InvalidSpvProof, error) {
	witness := func() (*wire.MsgTx, [32]byte, error) { return nil, t.txid, nil }
	fallback := func() (*wire.MsgTx, [32]byte, WitnessEvidence, error) {
		return resolveWitnessTransaction(nil, t.txid, chain, false)
	}
	_, txid, facts, warning, err := resolveWitnessProof(t.proof, t.minTime, t.bundleID, chain, witness, fallback)
	return txid, facts, warning, err
}

func (p *PendingValidation) Witnesses() [][32]byte {
	if p == nil {
		return nil
	}
	return append([][32]byte(nil), p.report.WitnessTxIDs...)
}
func (p *PendingValidation) Claims() []schemas.LockClaim {
	if p == nil {
		return nil
	}
	return append([]schemas.LockClaim(nil), p.report.Claims...)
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
	pending := &PendingValidation{container: c}
	report, err := c.validateMode(nil, false, false, nil, pending)
	if err != nil {
		return nil, err
	}
	pending.report = report
	if len(report.Claims) != 0 {
		// Pin the already decoded genesis's bridge before any resolver
		// callbacks. Surface lookup errors only at the claim stage.
		pending.bridge, pending.bridgeErr = claimBridgeLocation(c.Value)
	}
	return pending, nil
}

func (p *PendingValidation) Finalize(chain BitcoinResolver, claims ClaimResolver) (Validation, error) {
	if p == nil || p.container == nil {
		return Validation{}, ErrContainerType
	}
	if chain == nil {
		return Validation{}, ErrWitnessUnresolved
	}
	if claims != nil {
		chain = claimChainResolver{chain, claims}
	}
	// checkChainNet copies the chain identifier before calling the resolver.
	if err := checkChainNet(p.container.Value, chain); err != nil {
		return Validation{}, err
	}
	report := Validation{}
	claimsStart := 0
	for _, task := range p.tasks {
		txid, evidence, warning, err := task.resolve(chain)
		if warning != nil {
			report.InvalidSpvProofs = append(report.InvalidSpvProofs, *warning)
		}
		if err != nil {
			return report, err
		}
		// DBC and seal checks in the first phase read only txid-committed
		// fields. No witness data supplied by the resolver replaces them.
		if txid != task.txid {
			return report, ErrWitnessMismatch
		}
		report.WitnessTxIDs = append(report.WitnessTxIDs, txid)
		report.Bundles++
		report.Anchors++
		if evidence.State == WitnessMined {
			report.MinedWitnesses++
		} else {
			report.PendingWitnesses++
		}
		report.Transitions += task.transitions
		report.Claims = append(report.Claims, p.report.Claims[claimsStart:task.claimsEnd]...)
		claimsStart = task.claimsEnd
	}
	if err := confirmClaimsAtBridge(report.Claims, chain, func() (schemas.BridgeLocation, error) {
		return p.bridge, p.bridgeErr
	}); err != nil {
		return report, err
	}
	return projectCurrentStates(report, p.states, p.historical, p.genesisOnly, p.genesisID, nil, chain)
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
