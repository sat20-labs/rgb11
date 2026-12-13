package consignment

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 47019e182d2203a9adde37a3632a744de8075d84
// Upstream-File: src/containers/consignment.rs
// Translation-Revision: 2

var (
	ErrContainerType    = errors.New("RGB11 consignment container type mismatch")
	ErrContainerVersion = errors.New("unsupported RGB11 consignment container version")
	ErrContractMismatch = errors.New("RGB11 consignment contract id mismatch")
	ErrSchemaMismatch   = errors.New("RGB11 consignment schema id mismatch")
	ErrGenesisSchema    = errors.New("RGB11 genesis references a different schema")
)

// Container is a strictly decoded RGB11 contract or transfer. DecodeArmor
// validates transport integrity, strict confinement, schema commitment and
// genesis contract commitment. It intentionally does not set ConsensusValid:
// bundle anchors, witness history and schema VM execution are validated by the
// consensus validator built on top of this representation.
type Container struct {
	Definition      *schemas.Definition
	Armor           *Armor
	Value           strict_types.Value
	ContractID      string
	SchemaID        string
	StructuralValid bool
	GenesisValid    bool
	GenesisReport   schemas.GenesisValidation
	ConsensusValid  bool
}

// consignment is the operation-local view of the official Consignment layout.
// Container.Value remains authoritative, including for callers that replace it.
// Presence is kept separately so each consumer preserves its error ordering.
type consignment struct {
	version, transfer, genesis, bundles             strict_types.Value
	hasVersion, hasTransfer, hasGenesis, hasBundles bool
}

func readConsignment(value strict_types.Value) (c consignment) {
	c.version, c.hasVersion = value.Field("version")
	c.transfer, c.hasTransfer = value.Field("transfer")
	c.genesis, c.hasGenesis = value.Field("genesis")
	c.bundles, c.hasBundles = value.Field("bundles")
	return c
}

func (c *consignment) witnessBundles() ([]strict_types.Value, bool) {
	list := c.bundles.Unwrap()
	return list.Items, c.hasBundles && list.Kind == strict_types.ValueList
}

// Decode accepts either the official ASCII armor transport or the canonical
// strict-encoded container bytes written by rgb-lib. Binary inputs are decoded
// first and then passed through the same commitment and schema checks as armor.
func Decode(raw []byte) (*Container, error) { return DecodeWithResolver(raw, nil) }

// DecodeWithResolver upgrades official v0 txid-only witnesses using chain evidence.
func DecodeWithResolver(raw []byte, resolver BitcoinResolver) (*Container, error) {
	payload := raw
	typeNames := []string{"Consignmenttrue", "Consignmentfalse"}
	if len(raw) >= 7 && bytes.Equal(raw[:4], []byte{'R', 'G', 'B', 0}) {
		switch string(raw[4:7]) {
		case "TFR":
			typeNames = []string{"Consignmenttrue"}
		case "CON":
			typeNames = []string{"Consignmentfalse"}
		default:
			return nil, ErrFileMagic
		}
		payload = raw[7:]
	} else if bytes.Contains(raw, []byte(armorBegin)) {
		return decodeArmorWithResolver(string(raw), resolver)
	}
	if len(payload) == 0 || len(payload) > maxArmoredDataSize {
		return nil, ErrArmorTooLarge
	}
	registry, err := wireRegistry(payload)
	if err != nil {
		return nil, err
	}
	var value strict_types.Value
	var decodeErr error
	for _, typeName := range typeNames {
		value, decodeErr = registry.Decode("RGBStd", typeName, payload)
		if decodeErr == nil {
			if err := validateOperationVersions(value); err != nil {
				return nil, err
			}
			armored, err := EncodeArmor(value)
			if err != nil {
				return nil, err
			}
			// This armor was just encoded from the already-checked typed value.
			return decodeArmor(armored, resolver, true)
		}
	}
	return nil, fmt.Errorf("strict decode RGB11 consignment: %w", decodeErr)
}

func DecodeArmor(text string) (*Container, error) {
	return decodeArmorWithResolver(text, nil)
}

func decodeArmorWithResolver(text string, resolver BitcoinResolver) (*Container, error) {
	return decodeArmor(text, resolver, false)
}

func decodeArmor(text string, resolver BitcoinResolver, operationVersionsChecked bool) (*Container, error) {
	armor, err := ParseArmor(text)
	if err != nil {
		return nil, err
	}
	registry, err := wireRegistry(armor.Data)
	if err != nil {
		return nil, err
	}
	typeName := "Consignmentfalse"
	wantTransfer := armor.Type == "transfer"
	if wantTransfer {
		typeName = "Consignmenttrue"
	}
	value, err := registry.Decode("RGBStd", typeName, armor.Data)
	if err != nil {
		return nil, fmt.Errorf("strict decode RGB11 consignment: %w", err)
	}
	if !operationVersionsChecked {
		if err := validateOperationVersions(value); err != nil {
			return nil, err
		}
	}
	if err := verifyID(armor.ID, value); err != nil {
		return nil, err
	}
	container := readConsignment(value)
	version := container.version
	if !container.hasVersion || version.Unwrap().Kind != strict_types.ValueEnum || version.Unwrap().Tag > uint8(consignmentV1) {
		return nil, ErrContainerVersion
	}
	if armor.Version != uint32(version.Unwrap().Tag) {
		return nil, ErrContainerVersion
	}
	isTransfer, valid := container.transfer.Bool()
	if !container.hasTransfer || !valid || isTransfer != wantTransfer {
		return nil, ErrContainerType
	}
	genesis := container.genesis
	if !container.hasGenesis {
		return nil, ErrContractMismatch
	}
	schemaRef, ok := genesis.Field("schemaId")
	schemaBytes, valid := schemaRef.Bytes()
	if !ok || !valid || len(schemaBytes) != 32 {
		return nil, ErrGenesisSchema
	}
	var schemaHash [32]byte
	copy(schemaHash[:], schemaBytes)
	schemaID, err := baid64.Encode32(schemaHash, baid64.SchemaIDOptions())
	if err != nil {
		return nil, err
	}
	if armor.Schema != schemaID {
		return nil, ErrSchemaMismatch
	}
	contractID, err := operations.GenesisContractID(genesis)
	if err != nil {
		return nil, err
	}
	if armor.Contract != contractID {
		return nil, ErrContractMismatch
	}
	if version.Unwrap().Tag == containerVerV0 {
		upgraded, err := upgradeV0(value, resolver, true)
		if err != nil {
			return nil, err
		}
		text, err := EncodeArmor(upgraded)
		if err != nil {
			return nil, err
		}
		// V0 conversion preserves these already-checked operation versions.
		return decodeArmor(text, resolver, true)
	}
	definition, err := schemas.StandardDefinition(schemaID)
	if err != nil {
		return nil, err
	}
	report, err := schemas.ValidateGenesis(definition.Schema, definition.Types, genesis)
	if err != nil {
		return nil, err
	}
	return &Container{Armor: armor, Value: value, ContractID: contractID, SchemaID: schemaID,
		Definition: definition, StructuralValid: true, GenesisValid: true, GenesisReport: report}, nil
}

// validateOperationVersions implements the custom Ffv strict decoder in
// rgb-consensus/src/lib.rs. The generic TypeLib exposes only its u16 tuple;
// this check belongs to the RGB typed reader, not the shared registry.
func validateOperationVersions(value strict_types.Value) error {
	container := readConsignment(value)
	if !container.hasGenesis {
		return ErrContainerType
	}
	if err := checkOperationVersion(container.genesis, "genesis"); err != nil {
		return err
	}
	bundles, ok := container.witnessBundles()
	if !ok {
		return ErrContainerType
	}
	for _, witness := range bundles {
		bundle, ok := witness.Unwrap().Field("bundle")
		if !ok {
			return ErrContainerType
		}
		known, ok := bundle.Unwrap().Field("knownTransitions")
		known = known.Unwrap()
		if !ok || known.Kind != strict_types.ValueList {
			return ErrContainerType
		}
		for _, item := range known.Items {
			transition, ok := item.Unwrap().Field("transition")
			if !ok {
				return ErrContainerType
			}
			if err := checkOperationVersion(transition, "transition"); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkOperationVersion(value strict_types.Value, kind string) error {
	field, ok := value.Unwrap().Field("ffv")
	ffv, isNumber := field.Unwrap().Uint64()
	if !ok || !isNumber {
		return fmt.Errorf("%w: invalid %s fast-forward version", ErrContainerVersion, kind)
	}
	if ffv != 0 {
		return fmt.Errorf("%w: %s fast-forward version %d", ErrContainerVersion, kind, ffv)
	}
	return nil
}

func wireRegistry(raw []byte) (*strict_types.Registry, error) {
	if len(raw) == 0 {
		return nil, ErrContainerVersion
	}
	switch raw[0] {
	case containerVerV0:
		return strict_types.RC11Registry()
	case uint8(consignmentV1):
		return strict_types.RC2Registry()
	default:
		return nil, ErrContainerVersion
	}
}

func valueRegistry(v strict_types.Value) (*strict_types.Registry, error) {
	version, ok := v.Field("version")
	if !ok || version.Unwrap().Kind != strict_types.ValueEnum {
		return nil, ErrContainerVersion
	}
	return wireRegistry([]byte{version.Unwrap().Tag})
}

// SchemaValues returns the verified out-of-band rules for a v1 container.
// Embedded values are retained only while decoding the official v0 format.
func (c *Container) SchemaValues() (strict_types.Value, strict_types.Value) {
	if c == nil {
		return strict_types.Value{}, strict_types.Value{}
	}
	if c.Definition != nil {
		return c.Definition.Schema, c.Definition.Types
	}
	legacy := readConsignmentV0(c.Value, consignment{})
	return legacy.schema, legacy.types
}

// Validate performs the fail-closed client-side validation required before a
// contract or transfer may affect wallet projection. The resolver supplies
// only Bitcoin facts; all RGB state is derived and checked locally before
// resolving the witness tasks of a V1 consignment.
func (c *Container) Validate(resolver BitcoinResolver) (Validation, error) {
	if c == nil {
		return Validation{}, ErrContainerType
	}
	version := readConsignment(c.Value).version
	if version.Unwrap().Tag != uint8(consignmentV1) {
		return c.validate(resolver, false, false)
	}
	pending, err := c.buildPendingValidation()
	if err != nil {
		// No witness or projection has been validated against the chain.
		return Validation{}, err
	}
	if resolver == nil {
		// Ordinary Validate historically reports the absent chain-net
		// capability, unlike Finalize and ValidateWithClaims.
		return Validation{}, ErrChainNetUnverified
	}
	report, err := pending.Finalize(resolver, nil)
	if report.ConsensusValid {
		c.ConsensusValid = true
	}
	return report, err
}

// ValidateHistory checks operations, their ancestor graph, seal closures and
// freshly resolved Bitcoin witnesses, as in official RGB 0.11.2-rc.2. This method produces no spendable projection
// and does not mark the container ConsensusValid for wallet import.
func (c *Container) ValidateHistory(resolver BitcoinResolver) error {
	_, err := c.validate(resolver, false, true)
	return err
}

// ValidatePrepared validates a transfer before its embedded Bitcoin witness
// transaction is broadcast. It never accepts a txid-only witness and still
// requires all consumed RGB state outpoints to exist and remain unspent.
func (c *Container) ValidatePrepared(resolver BitcoinResolver) (Validation, error) {
	return c.validate(resolver, true, false)
}

func (c *Container) validate(resolver BitcoinResolver, allowPrepared, historyOnly bool) (Validation, error) {
	return c.validateWithHistoryReport(resolver, allowPrepared, historyOnly, nil)
}

func (c *Container) validateWithHistoryReport(resolver BitcoinResolver, allowPrepared, historyOnly bool,
	collector *historyReportCollector) (Validation, error) {
	return c.validateMode(resolver, allowPrepared, historyOnly, collector, nil)
}

func (c *Container) validateMode(resolver BitcoinResolver, allowPrepared, historyOnly bool, collector *historyReportCollector, pending *PendingValidation) (Validation, error) {
	report := Validation{}
	deterministic := pending != nil
	if c != nil {
		c.ConsensusValid = false
	}
	if c == nil || !c.StructuralValid || !c.GenesisValid {
		return report, ErrContainerType
	}
	container := readConsignment(c.Value)
	genesis := container.genesis
	chainNet, _ := genesis.Field("chainNet")
	if !deterministic {
		if err := checkChainNet(c.Value, resolver); err != nil {
			return report, err
		}
	}
	schema, typeSystem := c.SchemaValues()
	genesisCommitment, err := operations.CommitGenesis(genesis)
	if err != nil {
		return report, err
	}
	states := make(map[schemas.InputRef]validatedOutput)
	if err := registerOutputs(states, genesisCommitment.OperationID, genesis, [32]byte{}, CarrierBinding{}); err != nil {
		return report, err
	}
	globals, err := contractGlobals(genesis)
	if err != nil {
		return report, err
	}
	context := schemas.TransitionContext{ContractID: genesisCommitment.OperationID, ContractGlobals: globals}
	consumed := make(map[schemas.InputRef]struct{})
	preparedWitnesses := make(map[[32]byte]*wire.MsgTx)
	graph := map[[32]byte]validatedOp{genesisCommitment.OperationID: {}}
	bundleOps := make(map[[32]byte][][32]byte)
	completeGraph := true
	spent := make(map[schemas.InputRef]struct{})

	current := readConsignment(c.Value)
	bundles, ok := current.witnessBundles()
	if !ok {
		return report, operations.ErrInvalidBundle
	}
	var obligations *pendingValidation
	if pending != nil {
		obligations = &pending.consignment.pending
	}
	v := validator{
		contractID: &c.ContractID, resolver: resolver, allowPrepared: allowPrepared, historyOnly: historyOnly, collector: collector, pending: obligations,
		chainNet: chainNet, schema: schema, typeSystem: typeSystem,
		genesisID: genesisCommitment.OperationID,
		report:    report, states: states, context: context, consumed: consumed, preparedWitnesses: preparedWitnesses,
		graph: graph, bundleOps: bundleOps, completeGraph: completeGraph, spent: spent,
	}
	for _, witnessBundle := range bundles {
		if err := v.nextBundle(witnessBundle); err != nil {
			return v.report, err
		}
	}
	if err := v.finish(c.Value); err != nil {
		return v.report, err
	}
	return c.finishProjection(&v, pending, len(bundles))
}
