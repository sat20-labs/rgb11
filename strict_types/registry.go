package strict_types

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// Registry loads the locally pinned TypeLib exports and matches by library name or id.

var (
	ErrLibraryAbsent = errors.New("strict type library is absent")
	ErrTypeAbsent    = errors.New("strict type is absent")
)

type Registry struct {
	byID   map[string]*typeLibrary
	byName map[string]*typeLibrary
}

type libraryEnvelope struct {
	ID          string            `json:"id"`
	NamedSemIDs map[string]string `json:"namedSemIds"`
	Library     struct {
		Name  string                     `json:"name"`
		Types map[string]json.RawMessage `json:"types"`
	} `json:"library"`
}

func NewRegistry() *Registry {
	return &Registry{byID: make(map[string]*typeLibrary), byName: make(map[string]*typeLibrary)}
}

func (r *Registry) AddLibrary(data []byte) error {
	if r == nil {
		return ErrLibraryAbsent
	}
	var envelope libraryEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("decode strict type library: %w", err)
	}
	if len(envelope.ID) != 64 || envelope.Library.Name == "" || len(envelope.Library.Types) == 0 {
		return errors.New("invalid strict type library envelope")
	}
	lib := &typeLibrary{
		ID: envelope.ID, Name: envelope.Library.Name,
		bySemID: make(map[string]*parsedType), byName: make(map[string]*parsedType, len(envelope.Library.Types)),
		semIDByName: envelope.NamedSemIDs,
	}
	for name, raw := range envelope.Library.Types {
		parsed, err := parseType(raw)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", lib.Name, name, err)
		}
		lib.byName[name] = parsed
	}
	for name, semID := range envelope.NamedSemIDs {
		typeDef, ok := lib.byName[name]
		if !ok || len(semID) != 64 {
			return fmt.Errorf("invalid named strict type %s.%s", envelope.Library.Name, name)
		}
		lib.bySemID[semID] = typeDef
	}
	if _, duplicate := r.byID[lib.ID]; duplicate {
		return fmt.Errorf("duplicate strict type library id %s", lib.ID)
	}
	if _, duplicate := r.byName[lib.Name]; duplicate {
		return fmt.Errorf("duplicate strict type library name %s", lib.Name)
	}
	r.byID[lib.ID] = lib
	r.byName[lib.Name] = lib
	return nil
}

func LoadRegistry(source fs.FS) (*Registry, error) {
	registry := NewRegistry()
	entries, err := fs.Glob(source, "*.json")
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, ErrLibraryAbsent
	}
	for _, path := range entries {
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return nil, err
		}
		if err := registry.AddLibrary(data); err != nil {
			return nil, fmt.Errorf("load %s: %w", filepath.Base(path), err)
		}
	}
	return registry, nil
}

func (r *Registry) library(nameOrID string) (*typeLibrary, error) {
	if lib := r.byName[nameOrID]; lib != nil {
		return lib, nil
	}
	if lib := r.byID[strings.ToLower(nameOrID)]; lib != nil {
		return lib, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrLibraryAbsent, nameOrID)
}
