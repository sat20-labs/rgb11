// Package operations defines RGB11 operation pointers and state transition
// inputs. Full Genesis/Transition validation remains in the consensus
// validator; these types preserve official wire and text representations.
package operations

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/sat20-labs/rgb11/consensus"
	strict "github.com/sat20-labs/rgb11/strict_encoding"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: af951d80890258cbecaafa15bcd81c7c323fe70d
// Upstream-File: src/operation/operations.rs
// Translation-Revision: 2

var (
	ErrInvalidOpout = errors.New("invalid RGB11 operation output")
	ErrInputBounds  = errors.New("RGB11 operation inputs exceed confinement")
)

type AssignmentType uint16

const AssetAssignment AssignmentType = 4000

type Opout struct {
	Operation consensus.OperationID
	Type      AssignmentType
	Number    uint16
}

func ParseOpout(value string) (Opout, error) {
	parts := strings.Split(value, "/")
	if len(parts) != 3 {
		return Opout{}, ErrInvalidOpout
	}
	operationBytes, err := hex.DecodeString(parts[0])
	if err != nil || len(operationBytes) != 32 {
		return Opout{}, ErrInvalidOpout
	}
	id, _ := consensus.IDFromBytes(operationBytes)
	typeID, err := strconv.ParseUint(parts[1], 10, 16)
	if err != nil {
		return Opout{}, ErrInvalidOpout
	}
	number, err := strconv.ParseUint(parts[2], 10, 16)
	if err != nil {
		return Opout{}, ErrInvalidOpout
	}
	return Opout{Operation: consensus.OperationID(id), Type: AssignmentType(typeID), Number: uint16(number)}, nil
}

func (o Opout) String() string {
	return o.Operation.Hex() + "/" + strconv.FormatUint(uint64(o.Type), 10) + "/" + strconv.FormatUint(uint64(o.Number), 10)
}

func (o Opout) StrictEncode(w io.Writer) error {
	e := strict.NewEncoder(w)
	operation := consensus.ID(o.Operation).Bytes()
	if err := e.Raw(operation[:]); err != nil {
		return err
	}
	if err := e.U16(uint16(o.Type)); err != nil {
		return err
	}
	return e.U16(o.Number)
}

func (o Opout) StrictBytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := o.StrictEncode(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type Inputs []Opout

func NewInputs(values ...Opout) (Inputs, error) {
	if len(values) == 0 || len(values) > 0xFFFF {
		return nil, ErrInputBounds
	}
	copyValues := append([]Opout(nil), values...)
	sort.Slice(copyValues, func(i, j int) bool { return copyValues[i].String() < copyValues[j].String() })
	for index := 1; index < len(copyValues); index++ {
		if copyValues[index] == copyValues[index-1] {
			return nil, fmt.Errorf("%w: duplicate %s", ErrInvalidOpout, copyValues[index])
		}
	}
	return Inputs(copyValues), nil
}

// These views hold the committed operation fields; optional signatures are
// read separately by script validation and do not enter the operation id.
type genesis struct {
	ffv, schemaID, timestamp, issuer, chainNet, strategy, metadata, globals, assignments strict_types.Value
}

func readGenesis(value strict_types.Value) (genesis, error) {
	if value.Kind != strict_types.ValueStruct {
		return genesis{}, ErrInvalidGenesis
	}
	ffv, err := requiredField(value, "ffv")
	if err != nil {
		return genesis{}, err
	}
	schemaID, err := requiredField(value, "schemaId")
	if err != nil {
		return genesis{}, err
	}
	timestamp, err := requiredField(value, "timestamp")
	if err != nil {
		return genesis{}, err
	}
	issuer, err := requiredField(value, "issuer")
	if err != nil {
		return genesis{}, err
	}
	chainNet, err := requiredField(value, "chainNet")
	if err != nil {
		return genesis{}, err
	}
	strategy, err := requiredField(value, "sealClosingStrategy")
	if err != nil {
		return genesis{}, err
	}
	metadata, err := requiredField(value, "metadata")
	if err != nil {
		return genesis{}, err
	}
	globals, err := requiredField(value, "globals")
	if err != nil {
		return genesis{}, err
	}
	assignments, err := requiredField(value, "assignments")
	if err != nil {
		return genesis{}, err
	}
	return genesis{ffv: ffv, schemaID: schemaID, timestamp: timestamp, issuer: issuer, chainNet: chainNet, strategy: strategy, metadata: metadata, globals: globals, assignments: assignments}, nil
}

type transition struct {
	ffv, contractID, nonce, transitionType, metadata, globals, inputs, assignments strict_types.Value
}

func readTransition(value strict_types.Value) (transition, error) {
	if value.Kind != strict_types.ValueStruct {
		return transition{}, ErrInvalidTransition
	}
	ffv, err := transitionField(value, "ffv")
	if err != nil {
		return transition{}, err
	}
	contractID, err := transitionField(value, "contractId")
	if err != nil {
		return transition{}, err
	}
	nonce, err := transitionField(value, "nonce")
	if err != nil {
		return transition{}, err
	}
	transitionType, err := transitionField(value, "transitionType")
	if err != nil {
		return transition{}, err
	}
	metadata, err := transitionField(value, "metadata")
	if err != nil {
		return transition{}, err
	}
	globals, err := transitionField(value, "globals")
	if err != nil {
		return transition{}, err
	}
	inputs, err := transitionField(value, "inputs")
	if err != nil {
		return transition{}, err
	}
	assignments, err := transitionField(value, "assignments")
	if err != nil {
		return transition{}, err
	}
	return transition{ffv: ffv, contractID: contractID, nonce: nonce, transitionType: transitionType, metadata: metadata, globals: globals, inputs: inputs, assignments: assignments}, nil
}

func transitionField(value strict_types.Value, name string) (strict_types.Value, error) {
	field, ok := value.Field(name)
	if !ok {
		return strict_types.Value{}, fmt.Errorf("%w: missing %s", ErrInvalidTransition, name)
	}
	return field, nil
}
