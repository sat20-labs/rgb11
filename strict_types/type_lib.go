package strict_types

import (
	"fmt"
	"strings"
)

// Upstream-Repository: rgb-protocol/rgb-strict-types
// Upstream-Version: 1.0.6
// Upstream-Commit: 7ad2a6c3a453920af2c1283864c3159f657c4588
// Upstream-File: src/typelib/type_lib.rs
// Translation-Revision: 2

type typeLibrary struct {
	ID          string
	Name        string
	bySemID     map[string]*parsedType
	byName      map[string]*parsedType
	semIDByName map[string]string
}

func (lib *typeLibrary) named(name string) (*parsedType, error) {
	if typeDef, ok := lib.byName[name]; ok {
		return typeDef, nil
	}
	return nil, fmt.Errorf("%w: %s.%s", ErrTypeAbsent, lib.Name, name)
}

func (lib *typeLibrary) semantic(semID string) (*parsedType, error) {
	if typeDef, ok := lib.bySemID[strings.ToLower(semID)]; ok {
		return typeDef, nil
	}
	return nil, fmt.Errorf("%w: %s:%s", ErrTypeAbsent, lib.Name, semID)
}
