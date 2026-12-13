package operations

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/consensus"
	"github.com/sat20-labs/rgb11/seals"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: af951d80890258cbecaafa15bcd81c7c323fe70d
// Upstream-File: src/operation/commit.rs

var ErrInvalidGenesis = errors.New("invalid decoded RGB11 genesis")

type GenesisCommitment struct {
	IssuerHash      [32]byte
	MetadataHash    [32]byte
	GlobalsRoot     [32]byte
	InputsRoot      [32]byte
	AssignmentsRoot [32]byte
	OperationID     [32]byte
}

func CommitGenesis(value strict_types.Value) (GenesisCommitment, error) {
	op, err := readGenesis(value)
	if err != nil {
		return GenesisCommitment{}, err
	}

	commitment := GenesisCommitment{
		IssuerHash:   consensus.StrictValueHash(op.issuer.Encoded),
		MetadataHash: consensus.StrictValueHash(op.metadata.Encoded),
		InputsRoot:   consensus.MerkleRoot(nil),
	}
	commitment.GlobalsRoot, err = commitGlobals(op.globals)
	if err != nil {
		return GenesisCommitment{}, err
	}
	commitment.AssignmentsRoot, err = commitAssignments(op.assignments)
	if err != nil {
		return GenesisCommitment{}, err
	}

	encoded := make([]byte, 0, 1+8+1+32+8+32+2+32*4)
	encoded = append(encoded, op.ffv.Encoded...)
	var nonce [8]byte
	binary.LittleEndian.PutUint64(nonce[:], ^uint64(0))
	encoded = append(encoded, nonce[:]...)
	encoded = append(encoded, 0) // TypeCommitment::Genesis
	encoded = append(encoded, op.schemaID.Encoded...)
	encoded = append(encoded, op.timestamp.Encoded...)
	encoded = append(encoded, commitment.IssuerHash[:]...)
	encoded = append(encoded, op.chainNet.Encoded...)
	encoded = append(encoded, op.strategy.Encoded...)
	encoded = append(encoded, commitment.MetadataHash[:]...)
	encoded = append(encoded, commitment.GlobalsRoot[:]...)
	encoded = append(encoded, commitment.InputsRoot[:]...)
	encoded = append(encoded, commitment.AssignmentsRoot[:]...)
	commitment.OperationID = consensus.TaggedHash(consensus.OperationCommitmentTag, encoded)
	return commitment, nil
}

func GenesisContractID(value strict_types.Value) (string, error) {
	commitment, err := CommitGenesis(value)
	if err != nil {
		return "", err
	}
	return baid64.Encode32(commitment.OperationID, baid64.RGBContractOptions())
}

func commitGlobals(value strict_types.Value) ([32]byte, error) {
	entries, ok := asMap(value)
	if !ok {
		return [32]byte{}, fmt.Errorf("%w: globals", ErrInvalidGenesis)
	}
	leaves := make([][32]byte, 0)
	for _, entry := range entries {
		states, ok := asList(entry.Value)
		if !ok {
			return [32]byte{}, fmt.Errorf("%w: global state", ErrInvalidGenesis)
		}
		for _, state := range states {
			encoded := append(append([]byte(nil), entry.Key.Encoded...), state.Encoded...)
			leaves = append(leaves, consensus.MerkleLeafHash(encoded))
		}
	}
	return consensus.MerkleRoot(leaves), nil
}

func commitAssignments(value strict_types.Value) ([32]byte, error) {
	entries, ok := asMap(value)
	if !ok {
		return [32]byte{}, fmt.Errorf("%w: assignments", ErrInvalidGenesis)
	}
	leaves := make([][32]byte, 0)
	for _, entry := range entries {
		typed := unwrap(entry.Value)
		if typed.Kind != strict_types.ValueUnion || typed.Inner == nil {
			return [32]byte{}, fmt.Errorf("%w: typed assignments", ErrInvalidGenesis)
		}
		assigns, ok := asList(*typed.Inner)
		if !ok {
			return [32]byte{}, fmt.Errorf("%w: assignment list", ErrInvalidGenesis)
		}
		for _, assignment := range assigns {
			kind, sealValue, state, err := AssignmentParts(assignment)
			if err != nil {
				return [32]byte{}, err
			}
			secret, err := AssignmentSecret(kind, sealValue)
			if err != nil {
				return [32]byte{}, err
			}
			encoded := append(append([]byte(nil), entry.Key.Encoded...), state.Encoded...)
			encoded = append(encoded, secret[:]...)
			leaves = append(leaves, consensus.MerkleLeafHash(encoded))
		}
	}
	return consensus.MerkleRoot(leaves), nil
}

// AssignmentSecret computes the seal commitment from a decoded assignment seal.
func AssignmentSecret(kind string, value strict_types.Value) ([32]byte, error) {
	if kind == "confidentialSeal" {
		raw, ok := asBytes(value)
		if !ok || len(raw) != 32 {
			return [32]byte{}, fmt.Errorf("%w: confidential seal", ErrInvalidGenesis)
		}
		var secret [32]byte
		copy(secret[:], raw)
		return secret, nil
	}
	if kind != "revealed" {
		return [32]byte{}, fmt.Errorf("%w: assignment kind %s", ErrInvalidGenesis, kind)
	}
	value = unwrap(value)
	txidValue, err := requiredField(value, "txid")
	if err != nil {
		return [32]byte{}, err
	}
	voutValue, err := requiredField(value, "vout")
	if err != nil {
		return [32]byte{}, err
	}
	vout, ok := asUint(voutValue)
	if !ok || vout > ^uint64(uint32(0)) {
		return [32]byte{}, fmt.Errorf("%w: seal vout", ErrInvalidGenesis)
	}
	blindingValue, err := requiredField(value, "blinding")
	if err != nil {
		return [32]byte{}, err
	}
	blinding, ok := asUint(blindingValue)
	if !ok {
		return [32]byte{}, fmt.Errorf("%w: seal blinding", ErrInvalidGenesis)
	}
	if txid, ok := asBytes(txidValue); ok {
		if len(txid) != 32 {
			return [32]byte{}, fmt.Errorf("%w: seal txid", ErrInvalidGenesis)
		}
		seal, err := seals.NewBlindSeal(txid, uint32(vout), blinding)
		if err != nil {
			return [32]byte{}, err
		}
		secret, err := seal.Conceal()
		return [32]byte(secret), err
	}
	txPointer := unwrap(txidValue)
	if txPointer.Kind != strict_types.ValueUnion {
		return [32]byte{}, fmt.Errorf("%w: graph seal tx pointer", ErrInvalidGenesis)
	}
	var graph seals.GraphBlindSeal
	switch txPointer.Name {
	case "witnessTx":
		graph = seals.NewWitnessBlindSeal(uint32(vout), blinding)
	case "txid":
		if txPointer.Inner == nil {
			return [32]byte{}, fmt.Errorf("%w: graph seal txid", ErrInvalidGenesis)
		}
		txid, ok := asBytes(*txPointer.Inner)
		if !ok || len(txid) != 32 {
			return [32]byte{}, fmt.Errorf("%w: graph seal txid", ErrInvalidGenesis)
		}
		var err error
		graph, err = seals.NewGraphBlindSeal(txid, uint32(vout), blinding)
		if err != nil {
			return [32]byte{}, err
		}
	default:
		return [32]byte{}, fmt.Errorf("%w: graph seal tx pointer %s", ErrInvalidGenesis, txPointer.Name)
	}
	secret, err := graph.Conceal()
	return [32]byte(secret), err
}

func requiredField(value strict_types.Value, name string) (strict_types.Value, error) {
	value = unwrap(value)
	field, ok := value.Field(name)
	if !ok {
		return strict_types.Value{}, fmt.Errorf("%w: missing %s", ErrInvalidGenesis, name)
	}
	return field, nil
}

func unwrap(value strict_types.Value) strict_types.Value {
	for value.Kind == strict_types.ValueTuple && len(value.Items) == 1 {
		value = value.Items[0]
	}
	return value
}

func asMap(value strict_types.Value) ([]strict_types.Entry, bool) {
	value = unwrap(value)
	return value.Entries, value.Kind == strict_types.ValueMap
}

func asList(value strict_types.Value) ([]strict_types.Value, bool) {
	value = unwrap(value)
	if value.Kind != strict_types.ValueList && value.Kind != strict_types.ValueSet {
		return nil, false
	}
	return value.Items, true
}

func asBytes(value strict_types.Value) ([]byte, bool) {
	value = unwrap(value)
	return value.Raw, value.Kind == strict_types.ValueBytes
}

func asUint(value strict_types.Value) (uint64, bool) {
	value = unwrap(value)
	if value.Kind == strict_types.ValueUnion && value.Inner != nil {
		return asUint(*value.Inner)
	}
	if value.Kind == strict_types.ValueTuple && len(value.Items) == 1 {
		return asUint(value.Items[0])
	}
	return value.Uint64()
}

var ErrInvalidTransition = errors.New("invalid decoded RGB11 transition")

type TransitionCommitment struct {
	MetadataHash    [32]byte
	GlobalsRoot     [32]byte
	InputsRoot      [32]byte
	AssignmentsRoot [32]byte
	OperationID     [32]byte
}

func CommitTransition(value strict_types.Value) (TransitionCommitment, error) {
	op, err := readTransition(value)
	if err != nil {
		return TransitionCommitment{}, err
	}

	commitment := TransitionCommitment{MetadataHash: consensus.StrictValueHash(op.metadata.Encoded)}
	commitment.GlobalsRoot, err = commitGlobals(op.globals)
	if err != nil {
		return TransitionCommitment{}, fmt.Errorf("%w: globals: %v", ErrInvalidTransition, err)
	}
	commitment.InputsRoot, err = commitInputs(op.inputs)
	if err != nil {
		return TransitionCommitment{}, err
	}
	commitment.AssignmentsRoot, err = commitAssignments(op.assignments)
	if err != nil {
		return TransitionCommitment{}, fmt.Errorf("%w: assignments: %v", ErrInvalidTransition, err)
	}

	encoded := make([]byte, 0, len(op.ffv.Encoded)+len(op.nonce.Encoded)+1+len(op.contractID.Encoded)+len(op.transitionType.Encoded)+32*4)
	encoded = append(encoded, op.ffv.Encoded...)
	encoded = append(encoded, op.nonce.Encoded...)
	encoded = append(encoded, 1) // TypeCommitment::Transition
	encoded = append(encoded, op.contractID.Encoded...)
	encoded = append(encoded, op.transitionType.Encoded...)
	encoded = append(encoded, commitment.MetadataHash[:]...)
	encoded = append(encoded, commitment.GlobalsRoot[:]...)
	encoded = append(encoded, commitment.InputsRoot[:]...)
	encoded = append(encoded, commitment.AssignmentsRoot[:]...)
	commitment.OperationID = consensus.TaggedHash(consensus.OperationCommitmentTag, encoded)
	return commitment, nil
}

func commitInputs(value strict_types.Value) ([32]byte, error) {
	inputs, ok := asList(value)
	if !ok || len(inputs) == 0 {
		return [32]byte{}, fmt.Errorf("%w: inputs", ErrInvalidTransition)
	}
	leaves := make([][32]byte, 0, len(inputs))
	for _, input := range inputs {
		if len(input.Encoded) == 0 {
			return [32]byte{}, fmt.Errorf("%w: input encoding", ErrInvalidTransition)
		}
		leaves = append(leaves, consensus.MerkleLeafHash(input.Encoded))
	}
	return consensus.MerkleRoot(leaves), nil
}

const DiscloseCommitmentTag = "urn:lnp-bp:rgb:disclose#2024-02-16"

var ErrInvalidDisclosure = errors.New("invalid RGB11 operation disclosure")

type discloseEntry struct {
	assignmentType uint16
	index          uint16
	value          []byte
}

// DiscloseHash commits to exactly the operation details revealed in a
// consignment. It is distinct from the operation id, which commits to the
// concealed state graph.
func DiscloseHash(operation strict_types.Value) ([32]byte, error) {
	encoded, err := EncodeDisclose(operation)
	if err != nil {
		return [32]byte{}, err
	}
	return consensus.TaggedHash(DiscloseCommitmentTag, encoded), nil
}

// EncodeDisclose returns the canonical strict encoding committed by
// DiscloseHash. It is exposed for cross-implementation differential tests.
func EncodeDisclose(operation strict_types.Value) ([]byte, error) {
	var operationID [32]byte
	_, isGenesis := operation.Field("schemaId")
	if isGenesis {
		commitment, err := CommitGenesis(operation)
		if err != nil {
			return nil, err
		}
		operationID = commitment.OperationID
	} else {
		commitment, err := CommitTransition(operation)
		if err != nil {
			return nil, err
		}
		operationID = commitment.OperationID
	}
	assignments, ok := operation.Field("assignments")
	assignments = assignments.Unwrap()
	if !ok || assignments.Kind != strict_types.ValueMap {
		return nil, ErrInvalidDisclosure
	}
	var seals, fungible, data []discloseEntry
	for _, typedEntry := range assignments.Entries {
		typeNumber, ok := typedEntry.Key.Unwrap().Uint64()
		typed := typedEntry.Value.Unwrap()
		if !ok || typeNumber > 0xffff || typed.Kind != strict_types.ValueUnion || typed.Inner == nil {
			return nil, ErrInvalidDisclosure
		}
		items := typed.Inner.Unwrap()
		if items.Kind != strict_types.ValueList || len(items.Items) > 0xffff {
			return nil, ErrInvalidDisclosure
		}
		for index, assignment := range items.Items {
			kind, seal, state, err := AssignmentParts(assignment)
			if err != nil {
				return nil, ErrInvalidDisclosure
			}
			entry := discloseEntry{assignmentType: uint16(typeNumber), index: uint16(index), value: append([]byte(nil), state.Encoded...)}
			if kind == "revealed" {
				secret, err := disclosureSecret(seal, isGenesis)
				if err != nil {
					return nil, err
				}
				seals = append(seals, discloseEntry{assignmentType: entry.assignmentType, index: entry.index, value: secret[:]})
			}
			switch typed.Name {
			case "declarative":
			case "fungible":
				fungible = append(fungible, entry)
			case "structured":
				data = append(data, entry)
			default:
				return nil, fmt.Errorf("%w: class %s", ErrInvalidDisclosure, typed.Name)
			}
		}
	}
	encoded := append([]byte(nil), operationID[:]...)
	encoded = appendDisclosureMap(encoded, seals)
	encoded = appendDisclosureMap(encoded, fungible)
	encoded = appendDisclosureMap(encoded, data)
	return encoded, nil
}

// Operation::disclose in the frozen Rust consensus code first normalizes
// genesis SingleBlindSeal<Txid> values into graph ChainBlindSeal<TxPtr>
// values. Consequently, revealed genesis seals commit to the TxPtr::Txid tag
// in disclosures even though the genesis operation id commits to the original
// untagged Txid seal.
func disclosureSecret(value strict_types.Value, isGenesis bool) ([32]byte, error) {
	if !isGenesis {
		return AssignmentSecret("revealed", value)
	}
	value = unwrap(value)
	txidValue, err := requiredField(value, "txid")
	if err != nil {
		return [32]byte{}, err
	}
	txid, ok := asBytes(txidValue)
	if !ok || len(txid) != 32 {
		return [32]byte{}, ErrInvalidDisclosure
	}
	voutValue, err := requiredField(value, "vout")
	if err != nil {
		return [32]byte{}, err
	}
	vout, ok := asUint(voutValue)
	if !ok || vout > uint64(^uint32(0)) {
		return [32]byte{}, ErrInvalidDisclosure
	}
	blindingValue, err := requiredField(value, "blinding")
	if err != nil {
		return [32]byte{}, err
	}
	blinding, ok := asUint(blindingValue)
	if !ok {
		return [32]byte{}, ErrInvalidDisclosure
	}
	graph, err := seals.NewGraphBlindSeal(txid, uint32(vout), blinding)
	if err != nil {
		return [32]byte{}, err
	}
	secret, err := graph.Conceal()
	return [32]byte(secret), err
}

func appendDisclosureMap(encoded []byte, entries []discloseEntry) []byte {
	length := len(entries)
	encoded = append(encoded, byte(length), byte(length>>8), byte(length>>16))
	for _, entry := range entries {
		var key [4]byte
		binary.LittleEndian.PutUint16(key[:2], entry.assignmentType)
		binary.LittleEndian.PutUint16(key[2:], entry.index)
		encoded = append(encoded, key[:]...)
		encoded = append(encoded, entry.value...)
	}
	return encoded
}
