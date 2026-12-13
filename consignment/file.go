package consignment

import (
	"bytes"
	"errors"
)

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 47019e182d2203a9adde37a3632a744de8075d84
// Upstream-File: src/containers/file.rs

var ErrFileMagic = errors.New("invalid RGB11 container file magic")

var (
	contractFileMagic = []byte{'R', 'G', 'B', 0, 'C', 'O', 'N'}
	transferFileMagic = []byte{'R', 'G', 'B', 0, 'T', 'F', 'R'}
)

// EncodeFile serializes a decoded consignment using the standard RGB contract
// or transfer file envelope.
func EncodeFile(container *Container) ([]byte, error) { return save(container) }

// save is the byte-slice counterpart to FileContent::save.
func save(container *Container) ([]byte, error) {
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
func DecodeFile(raw []byte) (*Container, error) { return load(raw) }

// load is the byte-slice counterpart to FileContent::load.
func load(raw []byte) (*Container, error) {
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
