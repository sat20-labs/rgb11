package operations

import "github.com/sat20-labs/rgb11/strict_types"

// AssignmentParts reads the official v0 assignment union and v1 assignment
// struct. Both commit to the same concealed seal and revealed state.
func AssignmentParts(v strict_types.Value) (string, strict_types.Value, strict_types.Value, error) {
	v = v.Unwrap()
	var kind string
	var fields strict_types.Value
	switch v.Kind {
	case strict_types.ValueUnion:
		if v.Inner == nil || (v.Name != "revealed" && v.Name != "confidentialSeal") {
			return "", strict_types.Value{}, strict_types.Value{}, ErrInvalidGenesis
		}
		kind, fields = v.Name, v.Inner.Unwrap()
	case strict_types.ValueStruct:
		fields = v
	default:
		return "", strict_types.Value{}, strict_types.Value{}, ErrInvalidGenesis
	}
	seal, ok := fields.Field("seal")
	state, stateOK := fields.Field("state")
	if !ok || !stateOK {
		return "", strict_types.Value{}, strict_types.Value{}, ErrInvalidGenesis
	}
	if v.Kind == strict_types.ValueStruct {
		seal = seal.Unwrap()
		if seal.Kind != strict_types.ValueUnion || seal.Inner == nil {
			return "", strict_types.Value{}, strict_types.Value{}, ErrInvalidGenesis
		}
		switch seal.Name {
		case "revealed":
			kind = "revealed"
		case "concealed":
			kind = "confidentialSeal"
		default:
			return "", strict_types.Value{}, strict_types.Value{}, ErrInvalidGenesis
		}
		seal = *seal.Inner
	}
	return kind, seal, state, nil
}
