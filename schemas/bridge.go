package schemas

import (
	"fmt"

	"github.com/sat20-labs/rgb11/strict_types"
)

// BridgeLocation is the rc2 BFA genesis commitment to an EVM contract.
// An external-anchor resolver must check the chain ID reported by the node,
// not merely its own configured network, before resolving obligations.
type BridgeLocation struct {
	ChainID uint64
	Address [20]byte
}

// BfaBridgeLocation extracts the bridge from a schema-validated BFA genesis.
// It does not itself validate the genesis or prove an external bridge event.
func BfaBridgeLocation(genesis strict_types.Value) (BridgeLocation, error) {
	var location BridgeLocation
	globals, err := mapByNumberField(genesis, "globals")
	if err != nil {
		return location, err
	}
	values, ok := sequence(globals[3008])
	if !ok || len(values) != 1 {
		return location, fmt.Errorf("%w: BFA bridge cardinality", ErrStateType)
	}
	raw, ok := values[0].Bytes()
	if !ok {
		return location, fmt.Errorf("%w: BFA bridge bytes", ErrStateType)
	}
	registry, err := strict_types.RC2Registry()
	if err != nil {
		return location, err
	}
	value, err := registry.Decode("RGBBridge", "BridgeLocation", raw)
	if err != nil {
		return location, fmt.Errorf("%w: BFA bridge: %v", ErrStateType, err)
	}
	value = value.Unwrap()
	if value.Kind != strict_types.ValueUnion || value.Name != "evm" || value.Tag != 0 || value.Inner == nil {
		return location, fmt.Errorf("%w: BFA bridge variant", ErrStateType)
	}
	return decodeEvmLocation(*value.Inner)
}

func decodeEvmLocation(value strict_types.Value) (BridgeLocation, error) {
	var location BridgeLocation
	chain, chainOK := value.Unwrap().Field("chainId")
	address, addressOK := value.Unwrap().Field("address")
	chainID, numberOK := scalarUint(chain)
	bytes, bytesOK := address.Bytes()
	if !chainOK || !addressOK || !numberOK || !bytesOK || len(bytes) != 20 {
		return location, fmt.Errorf("%w: BFA EVM contract", ErrStateType)
	}
	location.ChainID = chainID
	copy(location.Address[:], bytes)
	return location, nil
}

// RejectListLocation preserves both rc2 location variants. Consumers must not
// treat an EVM location as an absent list merely because URL is empty.
type RejectListLocation struct {
	URL string
	EVM *BridgeLocation
}

// BfaRejectList only decodes the genesis policy location. It does not fetch a
// list or decide whether any operation is rejected by that policy.
func BfaRejectList(genesis strict_types.Value) (*RejectListLocation, error) {
	globals, err := mapByNumberField(genesis, "globals")
	if err != nil {
		return nil, err
	}
	field, exists := globals[3010]
	if !exists {
		return nil, nil
	}
	values, ok := sequence(field)
	if !ok || len(values) != 1 {
		return nil, fmt.Errorf("%w: BFA reject list cardinality", ErrStateType)
	}
	raw, ok := values[0].Bytes()
	if !ok {
		return nil, ErrStateType
	}
	registry, err := strict_types.RC2Registry()
	if err != nil {
		return nil, err
	}
	value, err := registry.Decode("RGBBridge", "RejectListLocation", raw)
	if err != nil {
		return nil, fmt.Errorf("%w: BFA reject list: %v", ErrStateType, err)
	}
	value = value.Unwrap()
	if value.Kind != strict_types.ValueUnion || value.Inner == nil {
		return nil, ErrStateType
	}
	switch value.Name {
	case "url":
		url, ok := value.Inner.TextValue()
		if !ok || value.Tag != 0 {
			return nil, ErrStateType
		}
		return &RejectListLocation{URL: url}, nil
	case "evm":
		if value.Tag != 1 {
			return nil, ErrStateType
		}
		evm, err := decodeEvmLocation(*value.Inner)
		if err != nil {
			return nil, err
		}
		return &RejectListLocation{EVM: &evm}, nil
	default:
		return nil, ErrStateType
	}
}
