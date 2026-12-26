package strict_types

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"sync"
)

// These libraries are exported by the pinned 0.11.2-rc.4 Rust oracle.
//
//go:embed schema/rc4/*.json schema/rc2_extra/*.json
var rc2Libraries embed.FS
var rc2Once sync.Once
var rc2Registry *Registry
var rc2Error error

// RC2Registry loads only the current release. The name is part of the public Go API.
func RC2Registry() (*Registry, error) {
	rc2Once.Do(func() {
		root, err := fs.Sub(rc2Libraries, "schema/rc4")
		if err != nil {
			rc2Error = err
			return
		}
		rc2Registry, rc2Error = LoadRegistry(root)
		if rc2Error == nil {
			rc2Error = rc2Supplements(rc2Registry)
		}
	})
	if rc2Error != nil {
		return nil, rc2Error
	}
	r := NewRegistry()
	for id, lib := range rc2Registry.byID {
		r.byID[id] = lib
	}
	for name, lib := range rc2Registry.byName {
		r.byName[name] = lib
	}
	return r, nil
}

// The upstream monomorphized references are not emitted by bp_core_stl.
// Complete only the exact fixed definitions referenced by RGBStd, not arbitrary
// sender-provided types. The wire forms are checked against the Rust oracle.
func rc2Supplements(r *Registry) error {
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
		raw, err := rc2Libraries.ReadFile("schema/rc2_extra/" + spec.library + ".json")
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
