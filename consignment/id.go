package consignment

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/consensus"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/strict_types"
)

const (
	consignmentCommitmentTag = "urn:lnp-bp:rgb:consignment#2024-03-11"
	typeSystemIDTag          = "urn:ubideco:strict-types:sys:v01"
)

var ErrConsignmentID = errors.New("RGB11 consignment id mismatch")

func ID(value strict_types.Value) ([32]byte, error) {
	container := readConsignment(value)
	version, transfer, genesis := container.version, container.transfer, container.genesis
	if !container.hasVersion || !container.hasTransfer || !container.hasGenesis || !container.hasBundles {
		return [32]byte{}, ErrConsignmentID
	}
	genesisCommitment, err := operations.CommitGenesis(genesis)
	if err != nil {
		return [32]byte{}, err
	}
	genesisDisclosure, err := operations.DiscloseHash(genesis)
	if err != nil {
		return [32]byte{}, err
	}
	bundles, ok := container.witnessBundles()
	if !ok {
		return [32]byte{}, ErrConsignmentID
	}
	bundleDisclosures := make([][32]byte, 0, len(bundles))
	for _, item := range bundles {
		bundleID := consensus.TaggedHash(operations.DiscloseCommitmentTag, item.Encoded)
		bundleDisclosures = append(bundleDisclosures, bundleID)
	}
	v := version.Unwrap()
	if v.Kind != strict_types.ValueEnum || v.Tag > uint8(consignmentV1) {
		return [32]byte{}, ErrContainerVersion
	}
	encoded := append(append([]byte(nil), version.Encoded...), transfer.Encoded...)
	encoded = append(encoded, genesisCommitment.OperationID[:]...)
	encoded = append(encoded, genesisDisclosure[:]...)
	var bundleCount [4]byte
	binary.LittleEndian.PutUint32(bundleCount[:], uint32(len(bundleDisclosures)))
	encoded = append(encoded, bundleCount[:]...)
	for _, id := range bundleDisclosures {
		encoded = append(encoded, id[:]...)
	}
	if v.Tag == containerVerV0 {
		legacy := readConsignmentV0(value, container)
		if !legacy.hasTypes || !legacy.hasScripts || !legacy.hasTerminals {
			return [32]byte{}, ErrConsignmentID
		}
		encoded = append(encoded, legacy.terminals.Encoded...)
		typeID, err := typeSystemID(legacy.types)
		if err != nil {
			return [32]byte{}, err
		}
		scriptIDs, err := aluVMLibraryIDs(legacy.scripts)
		if err != nil {
			return [32]byte{}, err
		}
		encoded = append(encoded, typeID[:]...)
		var scriptCount [2]byte
		binary.LittleEndian.PutUint16(scriptCount[:], uint16(len(scriptIDs)))
		encoded = append(encoded, scriptCount[:]...)
		for _, id := range scriptIDs {
			encoded = append(encoded, id[:]...)
		}
	}
	return consensus.TaggedHash(consignmentCommitmentTag, encoded), nil
}

func typeSystemID(value strict_types.Value) ([32]byte, error) {
	value = value.Unwrap()
	if value.Kind != strict_types.ValueMap || len(value.Entries) > 0xffffff {
		return [32]byte{}, ErrConsignmentID
	}
	encoded := []byte{byte(len(value.Entries)), byte(len(value.Entries) >> 8), byte(len(value.Entries) >> 16)}
	for _, entry := range value.Entries {
		raw, ok := entry.Key.Bytes()
		if !ok || len(raw) != 32 {
			return [32]byte{}, ErrConsignmentID
		}
		encoded = append(encoded, raw...)
	}
	return consensus.TaggedHash(typeSystemIDTag, encoded), nil
}

func aluVMLibraryIDs(value strict_types.Value) ([][32]byte, error) {
	value = value.Unwrap()
	if value.Kind != strict_types.ValueSet || len(value.Items) > 0xffff {
		return nil, ErrConsignmentID
	}
	ids := make([][32]byte, 0, len(value.Items))
	for _, item := range value.Items {
		lib, ok := item.AluVMLib()
		if !ok {
			return nil, ErrConsignmentID
		}
		ids = append(ids, lib.ID())
	}
	return ids, nil
}

func verifyID(header string, value strict_types.Value) error {
	want, err := baid64.Decode32(header, baid64.ConsignmentIDOptions())
	if err != nil {
		return err
	}
	actual, err := ID(value)
	if err != nil {
		return err
	}
	if !bytes.Equal(want[:], actual[:]) {
		return fmt.Errorf("%w: header=%s", ErrConsignmentID, header)
	}
	return nil
}
