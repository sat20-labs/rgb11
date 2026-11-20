package consignment

import (
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// AssignmentMatch locates a disclosed assignment. Revealed genesis seals are
// represented as explicit transaction pointers, like transition seals.
type AssignmentMatch struct {
	Reference   schemas.InputRef
	WitnessTxID [32]byte
	Revealed    bool
	Seal        strict_types.Value
}

// AssignmentsTo locates assignments to known secret seals or revealed
// outpoints. Results describe disclosed history, including spent assignments.
func (c *Container) AssignmentsTo(secrets [][32]byte, outpoints []Outpoint) ([]AssignmentMatch, error) {
	if c == nil || !c.StructuralValid {
		return nil, ErrContainerType
	}
	secretSet := make(map[[32]byte]bool, len(secrets))
	for _, secret := range secrets {
		secretSet[secret] = true
	}
	outpointSet := make(map[Outpoint]bool, len(outpoints))
	for _, outpoint := range outpoints {
		outpointSet[outpoint] = true
	}
	var result []AssignmentMatch
	add := func(op strict_types.Value, id, witness [32]byte) error {
		return visitAssignments(op, func(ty uint64, index uint16, kind string, seal strict_types.Value) error {
			secret, err := operations.AssignmentSecret(kind, seal)
			if err != nil {
				return err
			}
			match := secretSet[secret]
			revealed := kind == "revealed"
			if !match && revealed && len(outpointSet) > 0 {
				point, _, _, err := assignmentOutpoint(seal, witness)
				if err != nil {
					return err
				}
				match = outpointSet[point]
			}
			if match {
				if revealed && witness == ([32]byte{}) {
					registry, err := valueRegistry(c.Value)
					if err != nil {
						return err
					}
					// Genesis uses BlindSeal<Txid>; GraphSeal uses TxPtr::Txid.
					encoded := append([]byte{1}, seal.Encoded...)
					seal, err = registry.Decode("BPCore", "BlindSealTxPtr", encoded)
					if err != nil {
						return err
					}
				}
				result = append(result, AssignmentMatch{
					Reference:   schemas.InputRef{OperationID: id, AssignmentType: ty, Index: index},
					WitnessTxID: witness, Revealed: revealed, Seal: seal.Clone(),
				})
			}
			return nil
		})
	}
	genesis, ok := c.Value.Field("genesis")
	if !ok {
		return nil, ErrContainerType
	}
	id, err := operations.CommitGenesis(genesis)
	if err != nil {
		return nil, err
	}
	if err := add(genesis, id.OperationID, [32]byte{}); err != nil {
		return nil, err
	}
	bundles, ok := c.Value.Field("bundles")
	if !ok || bundles.Unwrap().Kind != strict_types.ValueList {
		return nil, ErrContainerType
	}
	for _, witnessBundle := range bundles.Unwrap().Items {
		txValue, txOK := witnessBundle.Unwrap().Field("tx")
		bundleValue, bundleOK := witnessBundle.Unwrap().Field("bundle")
		if !txOK || !bundleOK {
			return nil, operations.ErrInvalidBundle
		}
		tx, err := txFromStrictValue(txValue)
		if err != nil {
			return nil, err
		}
		bundle, err := operations.CommitBundle(bundleValue)
		if err != nil {
			return nil, err
		}
		for _, transition := range bundle.Transitions {
			id, err := operations.CommitTransition(transition)
			if err != nil {
				return nil, err
			}
			if err := add(transition, id.OperationID, [32]byte(tx.TxHash())); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func visitAssignments(op strict_types.Value, visit func(uint64, uint16, string, strict_types.Value) error) error {
	assignments, ok := op.Field("assignments")
	if !ok || assignments.Unwrap().Kind != strict_types.ValueMap {
		return operations.ErrInvalidGenesis
	}
	for _, entry := range assignments.Unwrap().Entries {
		ty, ok := unsignedNumber(entry.Key)
		typed := entry.Value.Unwrap()
		if !ok || typed.Kind != strict_types.ValueUnion || typed.Inner == nil {
			return operations.ErrInvalidGenesis
		}
		list := typed.Inner.Unwrap()
		if list.Kind != strict_types.ValueList {
			return operations.ErrInvalidGenesis
		}
		for index, item := range list.Items {
			kind, seal, _, err := operations.AssignmentParts(item)
			if err != nil {
				return err
			}
			if err := visit(ty, uint16(index), kind, seal); err != nil {
				return err
			}
		}
	}
	return nil
}

// SpentOpouts returns each opout committed as spent in a bundle input map.
// This includes inputs of undisclosed transitions.
func (c *Container) SpentOpouts() (map[schemas.InputRef]struct{}, error) {
	if c == nil || !c.StructuralValid {
		return nil, ErrContainerType
	}
	bundles, ok := c.Value.Field("bundles")
	if !ok || bundles.Unwrap().Kind != strict_types.ValueList {
		return nil, ErrContainerType
	}
	spent := make(map[schemas.InputRef]struct{})
	for _, witness := range bundles.Unwrap().Items {
		bundle, ok := witness.Unwrap().Field("bundle")
		if !ok {
			return nil, operations.ErrInvalidBundle
		}
		inputs, err := bundleInputs(bundle)
		if err != nil {
			return nil, err
		}
		for input := range inputs {
			spent[input] = struct{}{}
		}
	}
	return spent, nil
}

func bundleInputs(bundle strict_types.Value) (map[schemas.InputRef][32]byte, error) {
	value, ok := bundle.Unwrap().Field("inputMap")
	value = value.Unwrap()
	if !ok || value.Kind != strict_types.ValueMap {
		return nil, operations.ErrInvalidBundle
	}
	inputs := make(map[schemas.InputRef][32]byte, len(value.Entries))
	for _, entry := range value.Entries {
		input, err := decodeInputRef(entry.Key)
		if err != nil {
			return nil, err
		}
		consumer, ok := entry.Value.Bytes()
		if !ok || len(consumer) != 32 {
			return nil, operations.ErrInvalidBundle
		}
		inputs[input] = [32]byte(consumer)
	}
	return inputs, nil
}

func terminalOps(graph map[[32]byte]validatedOp, spent map[schemas.InputRef]struct{}) [][32]byte {
	parents := make(map[[32]byte]bool, len(graph))
	for opout := range spent {
		parents[opout.OperationID] = true
	}
	var tips [][32]byte
	for id := range graph {
		if !parents[id] {
			tips = append(tips, id)
		}
	}
	return tips
}
