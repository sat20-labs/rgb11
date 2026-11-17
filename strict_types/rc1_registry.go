package strict_types

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"sync"
)

// These libraries are exported by the pinned 0.11.2-rc.1 Rust oracle.
//
//go:embed schema/rc1/*.json schema/rc1_extra/*.json
var rc1Libraries embed.FS
var rc1Once sync.Once
var rc1Registry *Registry
var rc1Error error

func RC1Registry() (*Registry, error) {
	rc1Once.Do(func() {
		root, err := fs.Sub(rc1Libraries, "schema/rc1")
		if err != nil {
			rc1Error = err
			return
		}
		rc1Registry, rc1Error = LoadRegistry(root)
		if rc1Error == nil {
			rc1Error = rc1Supplements(rc1Registry)
		}
	})
	if rc1Error != nil {
		return nil, rc1Error
	}
	r := NewRegistry()
	for id, lib := range rc1Registry.byID {
		r.byID[id] = lib
	}
	for name, lib := range rc1Registry.byName {
		r.byName[name] = lib
	}
	return r, nil
}

// The upstream monomorphized references are not emitted by bp_core_stl.
// Complete only the exact fixed definitions referenced by RGBStd, not arbitrary
// sender-provided types. The wire forms are checked against the Rust oracle.
func rc1Supplements(r *Registry) error {
	bp, err := r.library("BPCore")
	if err != nil {
		return err
	}
	cv, err := r.library("CommitVerify")
	if err != nil {
		return err
	}
	logic, err := r.library("RGBLogic")
	if err != nil {
		return err
	}
	raw := fmt.Sprintf(`{"Struct":[{"name":"mpcProof","ty":{"extern":{"libId":"%s","semId":"%s"}}},{"name":"dbcProof","ty":{"extern":{"libId":"%s","semId":"%s"}}}]}`, cv.ID, cv.semIDByName["MerkleProof"], logic.ID, logic.semIDByName["DbcProof"])
	anchor, err := parseType(json.RawMessage(raw))
	if err != nil {
		return err
	}
	bp.bySemID["833a88f44775fae61efcfc06f6876bad027f86eed05a8ed4e8fb89e067ba2687"] = anchor
	bp.byName["AnchorDbcProof"] = anchor
	// Supplement exported native types missing from the published libraries.
	// Do not install the supplemental Anchor: upstream recursive transpilation
	// changes its dependency SemId; native byte vectors cover our fixed alias.
	for _, spec := range []struct {
		library string
		names   []string
	}{
		{"Bitcoin", []string{"TxMerkleNode", "BlockHash"}},
		{"BPCore", []string{"SpvProof"}},
	} {
		raw, err := rc1Libraries.ReadFile("schema/rc1_extra/" + spec.library + ".json")
		if err != nil {
			return err
		}
		var envelope libraryEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		lib, err := r.library(spec.library)
		if err != nil {
			return err
		}
		for _, name := range spec.names {
			definition, ok := envelope.Library.Types[name]
			if !ok {
				return ErrTypeAbsent
			}
			id := envelope.NamedSemIDs[name]
			if len(id) != 64 {
				return ErrMalformedType
			}
			typeDef, err := parseType(definition)
			if err != nil {
				return err
			}
			lib.bySemID[id], lib.byName[name] = typeDef, typeDef
		}
	}
	return nil
}
