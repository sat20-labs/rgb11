package schemas

import (
	"bytes"
	"errors"
	"fmt"
	"math"

	"github.com/sat20-labs/rgb11/consensus"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

var (
	ErrInputUnresolved       = errors.New("RGB11 transition input state is unresolved")
	ErrUnsupportedTransition = errors.New("RGB11 standard transition rule is not implemented")
)

type InputRef struct {
	OperationID    [32]byte
	AssignmentType uint64
	Index          uint16
}

type ResolvedInput struct {
	Class  string
	Amount uint64
	Data   []byte
}

type InputResolver interface {
	ResolveRGB11Input(InputRef) (ResolvedInput, error)
}

type InputResolverFunc func(InputRef) (ResolvedInput, error)

func (f InputResolverFunc) ResolveRGB11Input(ref InputRef) (ResolvedInput, error) { return f(ref) }

type TransitionContext struct {
	ContractID      [32]byte
	WitnessTxID     [32]byte
	ContractGlobals map[uint64][][]byte
}

// LockClaim is the BFA mint obligation to verify against the genesis bridge.
// WitnessTxID uses the internal byte order used by Bitcoin strict encoding.
type LockClaim struct {
	OperationID [32]byte
	WitnessTxID [32]byte
	Amount      uint64
	BeforeBlock uint64
}

// LockID is the identifier the bridge must record under the claim.
func (c LockClaim) LockID() [32]byte {
	var raw [64]byte
	copy(raw[:32], c.OperationID[:])
	copy(raw[32:], c.WitnessTxID[:])
	return consensus.TaggedHash("urn:lnp-bp:rgb:lock#2026-11-04", raw[:])
}

type TransitionValidation struct {
	Claims           []LockClaim
	OperationID      [32]byte
	TransitionType   uint64
	ConformanceValid bool
	StateTypesValid  bool
	InputsResolved   bool
	ScriptValid      bool
	Inputs           int
	Assignments      int
	InputAmounts     map[uint64]uint64
	OutputAmounts    map[uint64]uint64
}

// ValidateTransition validates one transition against the schema and resolved
// prior client-side state. A caller must resolve every Opout from already
// validated history; chain UTXO lookup alone is not sufficient.
func ValidateTransition(
	schema, typeSystem, transition strict_types.Value,
	context TransitionContext,
	resolver InputResolver,
) (TransitionValidation, error) {
	report := TransitionValidation{InputAmounts: make(map[uint64]uint64), OutputAmounts: make(map[uint64]uint64)}
	if resolver == nil {
		return report, ErrInputUnresolved
	}
	schemaID, err := ID(schema)
	if err != nil {
		return report, err
	}
	descriptor, err := ByID(schemaID)
	if err != nil {
		return report, err
	}
	commitment, err := operations.CommitTransition(transition)
	if err != nil {
		return report, err
	}
	report.OperationID = commitment.OperationID

	contractValue, ok := transition.Field("contractId")
	contractID, contractOK := contractValue.Bytes()
	if !ok || !contractOK || len(contractID) != 32 || !bytes.Equal(contractID, context.ContractID[:]) {
		return report, fmt.Errorf("%w: transition contract id", ErrSchemaConformance)
	}
	typeValue, ok := transition.Field("transitionType")
	typeID, typeOK := number(typeValue)
	if !ok || !typeOK {
		return report, fmt.Errorf("%w: transition type", ErrSchemaConformance)
	}
	report.TransitionType = typeID
	transitionDetails, err := mapByNumberField(schema, "transitions")
	if err != nil {
		return report, err
	}
	details, ok := transitionDetails[typeID]
	if !ok {
		return report, fmt.Errorf("%w: undeclared transition %d", ErrSchemaConformance, typeID)
	}
	transitionSchema, ok := details.Field("transitionSchema")
	if !ok {
		return report, fmt.Errorf("%w: transition schema %d", ErrSchemaConformance, typeID)
	}

	registry, err := strict_types.RC2Registry()
	if err != nil {
		return report, err
	}
	if err := registry.AddTypeSystem("contract", typeSystem); err != nil {
		return report, fmt.Errorf("%w: %v", ErrStateType, err)
	}
	rawMetadata, err := validateMetadata(registry, schema, transitionSchema, transition)
	if err != nil {
		return report, err
	}
	transitionGlobals, _, err := validateGlobals(registry, schema, transitionSchema, transition)
	if err != nil {
		return report, err
	}
	collectAmounts := usesFungibleScript(descriptor.Kind)
	outputs, count, err := validateAssignments(registry, schema, transitionSchema, transition, collectAmounts)
	if err != nil {
		return report, err
	}
	report.Assignments = count
	for id, state := range outputs {
		if state.fungible {
			report.OutputAmounts[id] = state.sum
		}
	}

	inputConstraints, err := occurrenceMap(transitionSchema, "inputs")
	if err != nil {
		return report, err
	}
	ownedDetails, err := mapByNumberField(schema, "ownedTypes")
	if err != nil {
		return report, err
	}
	inputsValue, ok := transition.Field("inputs")
	inputs, inputsOK := sequence(inputsValue)
	if !ok || !inputsOK {
		return report, fmt.Errorf("%w: transition inputs", ErrSchemaConformance)
	}
	inputCounts := make(map[uint64]uint64)
	inputData := make(map[uint64][][]byte)
	var inputValues map[uint64][]uint64
	if collectAmounts {
		inputValues = make(map[uint64][]uint64)
	}
	for _, input := range inputs {
		input = input.Unwrap()
		opValue, opOK := input.Field("op")
		typeValue, typeOK := input.Field("ty")
		indexValue, indexOK := input.Field("no")
		op, bytesOK := opValue.Bytes()
		assignmentType, numberOK := number(typeValue)
		index, indexNumberOK := number(indexValue)
		if !opOK || !typeOK || !indexOK || !bytesOK || len(op) != 32 || !numberOK || !indexNumberOK || index > math.MaxUint16 {
			return report, fmt.Errorf("%w: input opout", ErrSchemaConformance)
		}
		if _, ok := inputConstraints[assignmentType]; !ok {
			return report, fmt.Errorf("%w: undeclared input assignment %d", ErrSchemaConformance, assignmentType)
		}
		details, ok := ownedDetails[assignmentType]
		if !ok {
			return report, fmt.Errorf("%w: input assignment type %d absent", ErrSchemaConformance, assignmentType)
		}
		stateSchema, ok := details.Field("ownedStateSchema")
		stateSchema = stateSchema.Unwrap()
		if !ok || stateSchema.Kind != strict_types.ValueUnion {
			return report, fmt.Errorf("%w: input state schema %d", ErrSchemaConformance, assignmentType)
		}
		var operationID [32]byte
		copy(operationID[:], op)
		state, err := resolver.ResolveRGB11Input(InputRef{OperationID: operationID, AssignmentType: assignmentType, Index: uint16(index)})
		if err != nil {
			return report, fmt.Errorf("%w: %x/%d/%d: %v", ErrInputUnresolved, operationID, assignmentType, index, err)
		}
		if state.Class != stateSchema.Name {
			return report, fmt.Errorf("%w: input state class %d", ErrStateType, assignmentType)
		}
		if state.Class == "fungible" {
			if math.MaxUint64-report.InputAmounts[assignmentType] < state.Amount {
				return report, fmt.Errorf("%w: input amount overflow %d", ErrStateType, assignmentType)
			}
			report.InputAmounts[assignmentType] += state.Amount
			if collectAmounts {
				inputValues[assignmentType] = append(inputValues[assignmentType], state.Amount)
			}
		} else if state.Class == "structured" {
			inputData[assignmentType] = append(inputData[assignmentType], append([]byte(nil), state.Data...))
		}
		inputCounts[assignmentType]++
		report.Inputs++
	}
	if err := enforceOccurrences("input", inputConstraints, inputCounts); err != nil {
		return report, err
	}
	report.ConformanceValid = true
	report.StateTypesValid = true
	report.InputsResolved = true

	load := officialScriptLoader(descriptor.Kind)
	if load == nil {
		return report, ErrUnknownSchema
	}
	// Preserve the token-index shape expected by the direct UDA resolver.
	// Consignment history already supplies a decoded structured allocation.
	if prev := inputData[ownedAsset]; descriptor.Kind == UDA && len(prev) > 0 && len(prev[0]) < 4 {
		return report, fmt.Errorf("%w: unique asset transfer", ErrSchemaScript)
	}
	state := operationScriptState{
		globals: transitionGlobals, inputAmounts: inputValues, inputData: inputData, outputs: outputs, metadata: rawMetadata,
		opID: commitment.OperationID, witnessTxID: context.WitnessTxID,
	}
	if descriptor.Kind == PFA {
		state.issuerKeys = context.ContractGlobals[pfaIssuerKey]
		state.signature = transitionSignature(transition)
	}
	report.Claims, err = validateOfficialScript(load, schemaID, &typeID, state)
	if err != nil {
		return report, err
	}
	report.ScriptValid = true
	return report, nil
}

func transitionSignature(transition strict_types.Value) []byte {
	signature, ok := transition.Field("signature")
	signature = signature.Unwrap()
	if !ok || signature.Kind != strict_types.ValueUnion || signature.Name != "some" || signature.Inner == nil {
		return nil
	}
	raw, _ := signature.Inner.Bytes()
	return raw
}
