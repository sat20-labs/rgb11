package consignment

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.2
// Upstream-Commit: a15396db9dee9ed097b770c0b42a2450cbe578c0
// Upstream-File: src/containers/consignment.rs
// Translation-Revision: 2

var (
	ErrContainerType    = errors.New("RGB11 consignment container type mismatch")
	ErrContainerVersion = errors.New("unsupported RGB11 consignment container version")
	ErrContractMismatch = errors.New("RGB11 consignment contract id mismatch")
	ErrSchemaMismatch   = errors.New("RGB11 consignment schema id mismatch")
	ErrGenesisSchema    = errors.New("RGB11 genesis references a different schema")
	ErrFileMagic        = errors.New("invalid RGB11 container file magic")
)

var (
	contractFileMagic = []byte{'R', 'G', 'B', 0, 'C', 'O', 'N'}
	transferFileMagic = []byte{'R', 'G', 'B', 0, 'T', 'F', 'R'}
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

// EncodeFile serializes a decoded consignment using the standard RGB contract
// or transfer file envelope.
func EncodeFile(container *Container) ([]byte, error) {
	if container == nil || container.Armor == nil || len(container.Armor.Data) == 0 {
		return nil, ErrContainerType
	}
	var magic []byte
	switch container.Armor.Type {
	case "contract":
		magic = contractFileMagic
	case "transfer":
		magic = transferFileMagic
	default:
		return nil, ErrContainerType
	}
	file := make([]byte, 0, len(magic)+len(container.Armor.Data))
	file = append(file, magic...)
	file = append(file, container.Armor.Data...)
	return file, nil
}

// DecodeFile accepts only the standard RGB binary file envelope.
func DecodeFile(raw []byte) (*Container, error) {
	if len(raw) < len(contractFileMagic) {
		return nil, ErrFileMagic
	}
	var wantType string
	switch {
	case bytes.Equal(raw[:len(contractFileMagic)], contractFileMagic):
		wantType = "contract"
	case bytes.Equal(raw[:len(transferFileMagic)], transferFileMagic):
		wantType = "transfer"
	default:
		return nil, ErrFileMagic
	}
	container, err := Decode(raw)
	if err != nil {
		return nil, err
	}
	if container.Armor == nil || container.Armor.Type != wantType {
		return nil, ErrContainerType
	}
	return container, nil
}

// Decode accepts either the official ASCII armor transport or the canonical
// strict-encoded container bytes written by rgb-lib. Binary inputs are decoded
// first and then passed through the same commitment and schema checks as armor.
func Decode(raw []byte) (*Container, error) { return DecodeWithResolver(raw, nil) }

// DecodeWithResolver upgrades official v0 txid-only witnesses using chain evidence.
func DecodeWithResolver(raw []byte, resolver BitcoinResolver) (*Container, error) {
	if bytes.Contains(raw, []byte(armorBegin)) {
		return decodeArmorWithResolver(string(raw), resolver)
	}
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
			armored, err := EncodeArmor(value)
			if err != nil {
				return nil, err
			}
			return decodeArmorWithResolver(armored, resolver)
		}
	}
	return nil, fmt.Errorf("strict decode RGB11 consignment: %w", decodeErr)
}

func DecodeArmor(text string) (*Container, error) {
	return decodeArmorWithResolver(text, nil)
}

func decodeArmorWithResolver(text string, resolver BitcoinResolver) (*Container, error) {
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
	if err := verifyID(armor.ID, value); err != nil {
		return nil, err
	}
	version, ok := value.Field("version")
	if !ok || version.Unwrap().Kind != strict_types.ValueEnum || version.Unwrap().Tag > 1 {
		return nil, ErrContainerVersion
	}
	if armor.Version != uint32(version.Unwrap().Tag) {
		return nil, ErrContainerVersion
	}
	transfer, ok := value.Field("transfer")
	isTransfer, valid := transfer.Bool()
	if !ok || !valid || isTransfer != wantTransfer {
		return nil, ErrContainerType
	}
	genesis, ok := value.Field("genesis")
	if !ok {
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
	if version.Unwrap().Tag == 0 {
		upgraded, err := UpgradeV0(value, resolver)
		if err != nil {
			return nil, err
		}
		text, err := EncodeArmor(upgraded)
		if err != nil {
			return nil, err
		}
		return decodeArmorWithResolver(text, resolver)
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

func wireRegistry(raw []byte) (*strict_types.Registry, error) {
	if len(raw) == 0 {
		return nil, ErrContainerVersion
	}
	switch raw[0] {
	case 0:
		return strict_types.RC11Registry()
	case 1:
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
	schema, _ := c.Value.Field("schema")
	types, _ := c.Value.Field("types")
	return schema, types
}
