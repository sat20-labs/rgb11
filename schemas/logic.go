package schemas

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
	"github.com/sat20-labs/rgb11/internal/aluvmexec"
	"github.com/sat20-labs/rgb11/internal/rgbvm"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: af951d80890258cbecaafa15bcd81c7c323fe70d
// Upstream-File: src/validation/logic.rs
// The Go schema layer keeps the strict structure and script checks callable
// from both genesis and transition validation, independently of Bitcoin I/O.

var (
	ErrSchemaConformance = errors.New("RGB11 operation does not conform to schema")
	ErrStateType         = errors.New("RGB11 state fails strict semantic type validation")
	ErrSchemaScript      = errors.New("RGB11 standard schema validation script failed")
)

const (
	globalIssuedSupply  uint64 = 2010
	globalMaxSupply     uint64 = 2011
	globalRejectListURL uint64 = 2012
	ownedAsset          uint64 = 4000
	ownedInflation      uint64 = 4010
)

// GenesisValidation reports the independently checked layers of a genesis.
// It does not make any Bitcoin witness/anchor claim.
type GenesisValidation struct {
	SchemaID         string
	Kind             Kind
	ConformanceValid bool
	StateTypesValid  bool
	ScriptValid      bool
	GlobalStates     int
	Assignments      int
	FungibleAmounts  map[uint64]uint64
}

// ValidateGenesis verifies occurrence constraints, rejects undeclared state,
// decodes metadata/global/structured owned state using the supplied trusted
// TypeSystem, and executes the applicable standard-schema genesis validator.
// Bitcoin seal and witness validation remains a separate mandatory layer.
func ValidateGenesis(schema, typeSystem, genesis strict_types.Value) (GenesisValidation, error) {
	schemaID, err := ID(schema)
	if err != nil {
		return GenesisValidation{}, err
	}
	descriptor, err := ByID(schemaID)
	if err != nil {
		return GenesisValidation{}, err
	}
	report := GenesisValidation{SchemaID: schemaID, Kind: descriptor.Kind, FungibleAmounts: make(map[uint64]uint64)}

	registry, err := strict_types.RC2Registry()
	if err != nil {
		return report, err
	}
	if err := registry.AddTypeSystem("contract", typeSystem); err != nil {
		return report, fmt.Errorf("%w: %v", ErrStateType, err)
	}

	genesisSchema, ok := schema.Field("genesis")
	if !ok {
		return report, fmt.Errorf("%w: genesis schema missing", ErrSchemaConformance)
	}
	if _, err := validateMetadata(registry, schema, genesisSchema, genesis); err != nil {
		return report, err
	}
	decodedGlobals, count, err := validateGlobals(registry, schema, genesisSchema, genesis)
	if err != nil {
		return report, err
	}
	report.GlobalStates = count
	owned, count, err := validateAssignments(registry, schema, genesisSchema, genesis, usesFungibleScript(descriptor.Kind))
	if err != nil {
		return report, err
	}
	report.Assignments = count
	for typeID, state := range owned {
		if state.fungible {
			report.FungibleAmounts[typeID] = state.sum
		}
	}
	report.ConformanceValid = true
	report.StateTypesValid = true

	load := officialScriptLoader(descriptor.Kind)
	if load == nil {
		return report, ErrUnknownSchema
	}
	if _, err := validateOfficialScript(load, schemaID, nil, operationScriptState{globals: decodedGlobals, outputs: owned}); err != nil {
		return report, err
	}
	report.ScriptValid = true
	return report, nil
}

type decodedGlobal struct {
	raw     []byte
	decoded strict_types.Value
}

type decodedOwned struct {
	kind     string
	fungible bool
	count    uint64
	sum      uint64
	amounts  []uint64
	raw      [][]byte
}

func validateMetadata(registry *strict_types.Registry, schema, opSchema, operation strict_types.Value) (map[uint64][]byte, error) {
	allowedValue, ok := opSchema.Field("metadata")
	if !ok {
		return nil, fmt.Errorf("%w: metadata occurrence schema missing", ErrSchemaConformance)
	}
	allowedItems, ok := sequence(allowedValue)
	if !ok {
		return nil, fmt.Errorf("%w: metadata occurrence schema", ErrSchemaConformance)
	}
	typeIDs := make([]uint64, 0, len(allowedItems))
	allowed := make(map[uint64]struct{}, len(allowedItems))
	for _, item := range allowedItems {
		id, ok := number(item)
		if !ok {
			return nil, fmt.Errorf("%w: metadata type", ErrSchemaConformance)
		}
		allowed[id] = struct{}{}
		typeIDs = append(typeIDs, id)
	}
	typeDetails, err := mapByNumberField(schema, "metaTypes")
	if err != nil {
		return nil, err
	}
	actualValue, ok := operation.Field("metadata")
	if !ok {
		return nil, fmt.Errorf("%w: metadata missing", ErrSchemaConformance)
	}
	actual, ok := entries(actualValue)
	if !ok {
		return nil, fmt.Errorf("%w: metadata map", ErrSchemaConformance)
	}
	// Upstream MetaSchema first rejects unknown keys, then visits its
	// required keys in strict order and decodes each value exactly once.
	present := make(map[uint64]strict_types.Value, len(actual))
	for _, entry := range actual {
		id, ok := number(entry.Key)
		if !ok {
			return nil, fmt.Errorf("%w: metadata type", ErrSchemaConformance)
		}
		if _, ok := allowed[id]; !ok {
			return nil, fmt.Errorf("%w: undeclared metadata type %d", ErrSchemaConformance, id)
		}
		present[id] = entry.Value
	}
	rawMetadata := make(map[uint64][]byte, len(typeIDs))
	for _, id := range typeIDs {
		value, ok := present[id]
		if !ok {
			return nil, fmt.Errorf("%w: missing metadata %d", ErrSchemaConformance, id)
		}
		details, ok := typeDetails[id]
		if !ok {
			return nil, fmt.Errorf("%w: metadata type %d absent", ErrSchemaConformance, id)
		}
		semIDValue, ok := details.Field("semId")
		if !ok {
			return nil, fmt.Errorf("%w: metadata semantic id", ErrSchemaConformance)
		}
		semID, ok := semanticID(semIDValue)
		raw, rawOK := value.Bytes()
		if !ok || !rawOK {
			return nil, fmt.Errorf("%w: metadata %d", ErrStateType, id)
		}
		if _, err := registry.DecodeSemantic("contract", semID, raw); err != nil {
			return nil, fmt.Errorf("%w: metadata %d: %v", ErrStateType, id, err)
		}
		rawMetadata[id] = raw
	}
	return rawMetadata, nil
}

func validateGlobals(registry *strict_types.Registry, schema, genesisSchema, genesis strict_types.Value) (map[uint64][]decodedGlobal, int, error) {
	typeDetails, err := mapByNumberField(schema, "globalTypes")
	if err != nil {
		return nil, 0, err
	}
	constraints, err := occurrenceMap(genesisSchema, "globals")
	if err != nil {
		return nil, 0, err
	}
	actualValue, ok := genesis.Field("globals")
	if !ok {
		return nil, 0, fmt.Errorf("%w: globals missing", ErrSchemaConformance)
	}
	actualEntries, ok := entries(actualValue)
	if !ok {
		return nil, 0, fmt.Errorf("%w: globals map", ErrSchemaConformance)
	}
	actualCounts := make(map[uint64]uint64)
	result := make(map[uint64][]decodedGlobal)
	total := 0
	for _, entry := range actualEntries {
		id, ok := number(entry.Key)
		if !ok {
			return nil, 0, fmt.Errorf("%w: global state type", ErrSchemaConformance)
		}
		if _, ok := constraints[id]; !ok {
			return nil, 0, fmt.Errorf("%w: undeclared global state %d", ErrSchemaConformance, id)
		}
		details, ok := typeDetails[id]
		if !ok {
			return nil, 0, fmt.Errorf("%w: global state type %d absent", ErrSchemaConformance, id)
		}
		stateSchema, ok := details.Field("globalStateSchema")
		if !ok {
			return nil, 0, fmt.Errorf("%w: global state schema %d", ErrSchemaConformance, id)
		}
		semValue, ok := stateSchema.Unwrap().Field("semId")
		semID, semOK := semanticID(semValue)
		states, statesOK := sequence(entry.Value)
		if !ok || !semOK || !statesOK {
			return nil, 0, fmt.Errorf("%w: global state %d", ErrSchemaConformance, id)
		}
		for _, state := range states {
			raw, ok := state.Bytes()
			if !ok {
				return nil, 0, fmt.Errorf("%w: global state %d payload", ErrStateType, id)
			}
			decoded, err := registry.DecodeSemantic("contract", semID, raw)
			if err != nil {
				return nil, 0, fmt.Errorf("%w: global state %d: %v", ErrStateType, id, err)
			}
			result[id] = append(result[id], decodedGlobal{raw: raw, decoded: decoded})
			total++
		}
		actualCounts[id] = uint64(len(states))
	}
	if err := enforceOccurrences("global", constraints, actualCounts); err != nil {
		return nil, 0, err
	}
	return result, total, nil
}

func validateAssignments(registry *strict_types.Registry, schema, genesisSchema, genesis strict_types.Value, collectAmounts bool) (map[uint64]decodedOwned, int, error) {
	typeDetails, err := mapByNumberField(schema, "ownedTypes")
	if err != nil {
		return nil, 0, err
	}
	constraints, err := occurrenceMap(genesisSchema, "assignments")
	if err != nil {
		return nil, 0, err
	}
	actualValue, ok := genesis.Field("assignments")
	if !ok {
		return nil, 0, fmt.Errorf("%w: assignments missing", ErrSchemaConformance)
	}
	actualEntries, ok := entries(actualValue)
	if !ok {
		return nil, 0, fmt.Errorf("%w: assignments map", ErrSchemaConformance)
	}
	actualCounts := make(map[uint64]uint64)
	result := make(map[uint64]decodedOwned)
	total := 0
	for _, entry := range actualEntries {
		id, ok := number(entry.Key)
		if !ok {
			return nil, 0, fmt.Errorf("%w: assignment type", ErrSchemaConformance)
		}
		if _, ok := constraints[id]; !ok {
			return nil, 0, fmt.Errorf("%w: undeclared assignment %d", ErrSchemaConformance, id)
		}
		details, ok := typeDetails[id]
		if !ok {
			return nil, 0, fmt.Errorf("%w: assignment type %d absent", ErrSchemaConformance, id)
		}
		ownedSchema, ok := details.Field("ownedStateSchema")
		ownedSchema = ownedSchema.Unwrap()
		typed := entry.Value.Unwrap()
		if !ok || ownedSchema.Kind != strict_types.ValueUnion || typed.Kind != strict_types.ValueUnion ||
			ownedSchema.Name != typed.Name || ownedSchema.Inner == nil || typed.Inner == nil {
			return nil, 0, fmt.Errorf("%w: assignment state class %d", ErrSchemaConformance, id)
		}
		assignments, ok := sequence(*typed.Inner)
		if !ok {
			return nil, 0, fmt.Errorf("%w: assignment list %d", ErrSchemaConformance, id)
		}
		state := decodedOwned{kind: typed.Name, fungible: typed.Name == "fungible", count: uint64(len(assignments))}
		var structuredSemID string
		if typed.Name == "structured" {
			structuredSemID, ok = semanticID(*ownedSchema.Inner)
			if !ok {
				return nil, 0, fmt.Errorf("%w: structured assignment semantic id %d", ErrSchemaConformance, id)
			}
		}
		if typed.Name == "fungible" {
			if collectAmounts {
				state.amounts = make([]uint64, 0, len(assignments))
			}
			fungibleType := ownedSchema.Inner.Unwrap()
			if fungibleType.Kind != strict_types.ValueEnum || fungibleType.Tag != 8 {
				return nil, 0, fmt.Errorf("%w: unsupported fungible state %d", ErrSchemaConformance, id)
			}
		}
		for _, assignment := range assignments {
			assignment = assignment.Unwrap()
			fields := assignment
			if assignment.Kind == strict_types.ValueUnion && assignment.Inner != nil {
				fields = assignment.Inner.Unwrap()
			}
			if fields.Kind != strict_types.ValueStruct {
				return nil, 0, fmt.Errorf("%w: assignment %d", ErrSchemaConformance, id)
			}
			stateValue, ok := fields.Field("state")
			if !ok {
				return nil, 0, fmt.Errorf("%w: assignment state %d", ErrSchemaConformance, id)
			}
			switch typed.Name {
			case "declarative":
				if stateValue.Unwrap().Kind != strict_types.ValueUnit {
					return nil, 0, fmt.Errorf("%w: declarative assignment %d", ErrStateType, id)
				}
			case "fungible":
				amount, ok := fungibleAmount(stateValue)
				if !ok || math.MaxUint64-state.sum < amount {
					return nil, 0, fmt.Errorf("%w: fungible assignment %d", ErrStateType, id)
				}
				state.sum += amount
				if collectAmounts {
					// The state is visible even when the assignment seal is concealed.
					state.amounts = append(state.amounts, amount)
				}
			case "structured":
				raw, ok := stateValue.Bytes()
				if !ok {
					return nil, 0, fmt.Errorf("%w: structured assignment %d", ErrStateType, id)
				}
				if _, err := registry.DecodeSemantic("contract", structuredSemID, raw); err != nil {
					return nil, 0, fmt.Errorf("%w: structured assignment %d: %v", ErrStateType, id, err)
				}
				state.raw = append(state.raw, raw)
			default:
				return nil, 0, fmt.Errorf("%w: unknown assignment class %q", ErrSchemaConformance, typed.Name)
			}
			total++
		}
		actualCounts[id] = uint64(len(assignments))
		result[id] = state
	}
	if err := enforceOccurrences("assignment", constraints, actualCounts); err != nil {
		return nil, 0, err
	}
	return result, total, nil
}

func oneGlobalAmount(globals map[uint64][]decodedGlobal, typeID uint64) (uint64, error) {
	values := globals[typeID]
	if len(values) != 1 {
		return 0, fmt.Errorf("%w: global amount %d cardinality", ErrSchemaScript, typeID)
	}
	amount, ok := scalarUint(values[0].decoded)
	if !ok {
		return 0, fmt.Errorf("%w: global amount %d", ErrSchemaScript, typeID)
	}
	return amount, nil
}

func scalarUint(value strict_types.Value) (uint64, bool) {
	value = value.Unwrap()
	if amount, ok := value.Uint64(); ok {
		return amount, true
	}
	if value.Kind == strict_types.ValueUnion && value.Inner != nil {
		return scalarUint(*value.Inner)
	}
	return 0, false
}

func fungibleAmount(value strict_types.Value) (uint64, bool) {
	value = value.Unwrap()
	if value.Kind != strict_types.ValueUnion || value.Tag != 8 || value.Inner == nil {
		return 0, false
	}
	return scalarUint(*value.Inner)
}

type occurrence struct{ min, max uint64 }

func occurrenceMap(schema strict_types.Value, field string) (map[uint64]occurrence, error) {
	value, ok := schema.Field(field)
	if !ok {
		return nil, fmt.Errorf("%w: %s constraints missing", ErrSchemaConformance, field)
	}
	items, ok := entries(value)
	if !ok {
		return nil, fmt.Errorf("%w: %s constraints", ErrSchemaConformance, field)
	}
	result := make(map[uint64]occurrence, len(items))
	for _, entry := range items {
		id, idOK := number(entry.Key)
		bounds := entry.Value.Unwrap()
		minValue, minOK := bounds.Field("min")
		maxValue, maxOK := bounds.Field("max")
		min, minUint := number(minValue)
		max, maxUint := number(maxValue)
		if !idOK || !minOK || !maxOK || !minUint || !maxUint || min > max {
			return nil, fmt.Errorf("%w: %s occurrence", ErrSchemaConformance, field)
		}
		result[id] = occurrence{min: min, max: max}
	}
	return result, nil
}

func enforceOccurrences(label string, constraints map[uint64]occurrence, actual map[uint64]uint64) error {
	for id, bound := range constraints {
		count := actual[id]
		if count < bound.min || count > bound.max {
			return fmt.Errorf("%w: %s %d count %d outside %d..%d", ErrSchemaConformance, label, id, count, bound.min, bound.max)
		}
	}
	return nil
}

func mapByNumberField(value strict_types.Value, field string) (map[uint64]strict_types.Value, error) {
	mapValue, ok := value.Field(field)
	if !ok {
		return nil, fmt.Errorf("%w: %s missing", ErrSchemaConformance, field)
	}
	items, ok := entries(mapValue)
	if !ok {
		return nil, fmt.Errorf("%w: %s map", ErrSchemaConformance, field)
	}
	result := make(map[uint64]strict_types.Value, len(items))
	for _, entry := range items {
		id, ok := number(entry.Key)
		if !ok {
			return nil, fmt.Errorf("%w: %s key", ErrSchemaConformance, field)
		}
		result[id] = entry.Value.Unwrap()
	}
	return result, nil
}

func semanticID(value strict_types.Value) (string, bool) {
	raw, ok := value.Bytes()
	if !ok || len(raw) != 32 {
		return "", false
	}
	return hex.EncodeToString(raw), true
}

func entries(value strict_types.Value) ([]strict_types.Entry, bool) {
	value = value.Unwrap()
	return value.Entries, value.Kind == strict_types.ValueMap
}

func sequence(value strict_types.Value) ([]strict_types.Value, bool) {
	value = value.Unwrap()
	if value.Kind != strict_types.ValueList && value.Kind != strict_types.ValueSet {
		return nil, false
	}
	return value.Items, true
}

func number(value strict_types.Value) (uint64, bool) {
	value = value.Unwrap()
	if value.Kind == strict_types.ValueUnion && value.Inner != nil {
		return number(*value.Inner)
	}
	return value.Uint64()
}

type operationScriptState struct {
	globals      map[uint64][]decodedGlobal
	inputAmounts map[uint64][]uint64
	inputData    map[uint64][][]byte
	outputs      map[uint64]decodedOwned
	metadata     map[uint64][]byte
	issuerKeys   [][]byte
	opID         [32]byte
	witnessTxID  [32]byte
	signature    []byte
}

func validateOfficialScript(load func() (officialScript, error), schemaID string, transitionType *uint64, state operationScriptState) ([]LockClaim, error) {
	script, err := load()
	if err != nil {
		return nil, fmt.Errorf("%w: pinned official script: %v", ErrSchemaScript, err)
	}
	if script.schemaID != schemaID {
		return nil, fmt.Errorf("%w: pinned official script schema identity mismatch", ErrSchemaScript)
	}
	site := script.genesis
	if transitionType != nil {
		var ok bool
		site, ok = script.transitions[*transitionType]
		if !ok {
			return nil, fmt.Errorf("%w: official script transition %d", ErrSchemaScript, *transitionType)
		}
	}
	if !site.present {
		return nil, nil // canonical validator None; structural checks already passed
	}
	regs, claims := execOfficialScript(script, site.LibSite, transitionType, state)
	if !regs.St0 {
		if errno := regs.GetN(reg.RegAFRA, uint8(reg.A8), 0); len(errno) == 1 {
			return nil, fmt.Errorf("%w: AluVM validator (errno %d)", ErrSchemaScript, errno[0])
		}
		return nil, fmt.Errorf("%w: AluVM validator", ErrSchemaScript)
	}
	return claims, nil
}

func execOfficialScript(script officialScript, entry library.LibSite, transitionType *uint64, state operationScriptState) (*reg.CoreRegs, []LockClaim) {
	var claims []LockClaim
	regs := reg.NewCoreRegs()
	if transitionType != nil {
		var raw [2]byte
		binary.LittleEndian.PutUint16(raw[:], uint16(*transitionType))
		regs.SetN(reg.RegAFRA, uint8(reg.A16), 0, raw[:])
	}
	ctx := rgbvm.OpContext{
		Global: func(ty uint16, index uint8) ([]byte, bool) {
			values := state.globals[uint64(ty)]
			if int(index) >= len(values) {
				return nil, false
			}
			return values[index].raw, true
		},
		GlobalCount: func(ty uint16) int { return len(state.globals[uint64(ty)]) },
		Metadata: func(ty uint16) ([]byte, bool) {
			value, ok := state.metadata[uint64(ty)]
			return value, ok
		},
		PrevState:       func(ty uint16) []uint64 { return state.inputAmounts[uint64(ty)] },
		OwnedState:      func(ty uint16) []uint64 { return state.outputs[uint64(ty)].amounts },
		PrevStructured:  func(ty uint16) [][]byte { return state.inputData[uint64(ty)] },
		OwnedStructured: func(ty uint16) [][]byte { return state.outputs[uint64(ty)].raw },
		ContractGlobal: func(ty uint16, depth uint32) ([]byte, bool) {
			// PFA permits one immutable issuer key in its genesis. Keep
			// rejecting missing/ambiguous state from direct Go callers.
			if ty != pfaIssuerKey || depth != 0 || len(state.issuerKeys) != 1 {
				return nil, false
			}
			return state.issuerKeys[0], true
		},
		IsTransition: transitionType != nil,
		OperationID:  state.opID,
		WitnessTxID:  state.witnessTxID,
		Signature:    state.signature,
		PushLockClaim: func(claim rgbvm.LockClaim) {
			claims = append(claims, LockClaim(claim))
		},
	}
	if !aluvmexec.Exec(regs, entry, func(id library.LibId) *library.Lib { return script.libs[id] }, ctx.Step) {
		return regs, nil
	}
	return regs, claims
}
