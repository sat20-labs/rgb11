package schemas

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Definition holds the frozen official schema rules outside a v1 consignment.
// SchemaID must match both Schema's commitment and the contract genesis.
// These values alone do not establish validity of an imported consignment.
type Definition struct {
	Schema   strict_types.Value
	Types    strict_types.Value
	Scripts  strict_types.Value
	SchemaID string
}

// Only these frozen oracle exports are trusted. This is deliberately not a
// general-purpose loader for third-party TypeLibs or executable schema rules.
//
//go:embed data/rc4/*.json
var definitionData embed.FS

type definitionExport struct {
	SchemaID      string `json:"schemaId"`
	SchemaHex     string `json:"schemaHex"`
	TypeSystemHex string `json:"typeSystemHex"`
	ScriptsHex    string `json:"scriptsHex"`
	SD2Hex        string `json:"sd2Hex"`
	SD2SHA256     string `json:"sd2Sha256"`
	Scripts       []struct {
		ID        string `json:"id"`
		StrictHex string `json:"strictHex"`
	} `json:"scripts"`
}

func readDefinition(kind Kind) (definitionExport, error) {
	var data definitionExport
	raw, err := definitionData.ReadFile("data/rc4/" + strings.ToLower(string(kind)) + ".json")
	if err != nil {
		return data, err
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		return data, err
	}
	payload, err := hex.DecodeString(data.SD2Hex)
	if err != nil {
		return data, err
	}
	sum := sha256.Sum256(append([]byte("RGB\x00SD2"), payload...))
	if hex.EncodeToString(sum[:]) != data.SD2SHA256 {
		return data, fmt.Errorf("%w: pinned SD2 hash", ErrSchemaConformance)
	}
	return data, nil
}

// StandardDefinition returns independent decoded values for one frozen rc.4
// standard schema. The caller must still bind it to the genesis schema ID.
func StandardDefinition(schemaID string) (*Definition, error) {
	descriptor, err := ByID(schemaID)
	if err != nil {
		return nil, err
	}
	data, err := readDefinition(descriptor.Kind)
	if err != nil {
		return nil, err
	}
	registry, err := strict_types.RC2Registry()
	if err != nil {
		return nil, err
	}
	decode := func(lib, name, text string) (strict_types.Value, error) {
		raw, err := hex.DecodeString(text)
		if err != nil {
			return strict_types.Value{}, err
		}
		return registry.Decode(lib, name, raw)
	}
	schema, err := decode("RGBCommit", "Schema", data.SchemaHex)
	if err != nil {
		return nil, err
	}
	id, err := ID(schema)
	if err != nil {
		return nil, err
	}
	actual, err := ByID(id)
	if err != nil || actual.Kind != descriptor.Kind || id != data.SchemaID {
		return nil, fmt.Errorf("%w: pinned schema identity", ErrSchemaConformance)
	}
	types, err := decode("StrictTypes", "TypeSystem", data.TypeSystemHex)
	if err != nil {
		return nil, err
	}
	scripts := strict_types.Value{Kind: strict_types.ValueMap}
	encoded := make([]byte, 2)
	if len(data.Scripts) > 65535 {
		return nil, ErrSchemaConformance
	}
	binary.LittleEndian.PutUint16(encoded, uint16(len(data.Scripts)))
	var last []byte
	for _, script := range data.Scripts {
		id, err := baid64.Decode32(script.ID, baid64.Options{HRI: "alu"})
		if err != nil {
			return nil, err
		}
		if last != nil && bytes.Compare(last, id[:]) >= 0 {
			return nil, fmt.Errorf("%w: script ordering", ErrSchemaConformance)
		}
		lib, err := decode("AluVM", "Lib", script.StrictHex)
		if err != nil {
			return nil, err
		}
		key := strict_types.Value{Kind: strict_types.ValueBytes, Raw: append([]byte(nil), id[:]...), Encoded: append([]byte(nil), id[:]...)}
		scripts.Entries = append(scripts.Entries, strict_types.Entry{Key: key, Value: lib})
		encoded = append(encoded, id[:]...)
		encoded = append(encoded, lib.Encoded...)
		last = append(last[:0], id[:]...)
	}
	expected, err := hex.DecodeString(data.ScriptsHex)
	if err != nil || !bytes.Equal(encoded, expected) {
		return nil, fmt.Errorf("%w: pinned scripts encoding", ErrSchemaConformance)
	}
	scripts.Encoded = encoded
	return &Definition{Schema: schema, Types: types, Scripts: scripts, SchemaID: id}, nil
}

// DecodeDefinitionFile recognizes only exact frozen official SD2 files. A
// structurally valid but unknown definition is not automatically trusted.
func DecodeDefinitionFile(raw []byte) (*Definition, error) {
	if len(raw) < 7 || len(raw) > 1<<20 || !bytes.Equal(raw[:7], []byte("RGB\x00SD2")) {
		return nil, ErrUnknownSchema
	}
	sum := sha256.Sum256(raw)
	for _, descriptor := range Standard {
		data, err := readDefinition(descriptor.Kind)
		if err != nil {
			return nil, err
		}
		if data.SD2SHA256 == hex.EncodeToString(sum[:]) {
			return StandardDefinition(descriptor.SchemaID)
		}
	}
	return nil, ErrUnknownSchema
}
