package strict_types

import (
	"embed"
	"encoding/json"
	"io/fs"
	"sync"
)

// The local RC11 registry supplies frozen exports and the BPCore Anchor
// instantiation used by the RGB wire adapter. This is not an upstream TypeLib.
//
//go:embed schema/rc11/*.json
var rc11Libraries embed.FS

var rc11Once sync.Once
var rc11Registry *Registry
var rc11RegistryError error

func RC11Registry() (*Registry, error) {
	rc11Once.Do(func() { rc11Registry, rc11RegistryError = loadRC11Registry() })
	if rc11RegistryError != nil {
		return nil, rc11RegistryError
	}
	// Fixed parsed definitions are immutable; registration maps belong to each
	// caller so AddLibrary/AddTypeSystem cannot affect a different contract.
	registry := NewRegistry()
	for id, lib := range rc11Registry.byID {
		registry.byID[id] = lib
	}
	for name, lib := range rc11Registry.byName {
		registry.byName[name] = lib
	}
	return registry, nil
}

func loadRC11Registry() (*Registry, error) {
	root, err := fs.Sub(rc11Libraries, "schema/rc11")
	if err != nil {
		return nil, err
	}
	registry, err := LoadRegistry(root)
	if err != nil {
		return nil, err
	}
	// EAnchor is a generic Anchor<RGBLogic.DbcProof>. The frozen TypeLibs
	// expose its semantic id as an external BPCore type, while bp_core_stl
	// contains only the two concrete Opret/Tapret anchor instantiations. Keep
	// the exact monomorphized definition required by RGBStd consignments.
	const anchorDbcProof = "833a88f44775fae61efcfc06f6876bad027f86eed05a8ed4e8fb89e067ba2687"
	bpCore, err := registry.library("BPCore")
	if err != nil {
		return nil, err
	}
	anchor, err := parseType(json.RawMessage(`{"Struct":[{"name":"mpcProof","ty":{"extern":{"libId":"b1c6aeb1c15b1eb68477ab69abfaa807098164db6303ee0aaad3459e2431af96","semId":"36a4b4db8009d8790433ae3d1aed61719206e799fdd1abd504867b9d374c076f"}}},{"name":"dbcProof","ty":{"extern":{"libId":"742e975a8ab1582191efc07f3920b778f531ed9e1c6577b845ee7acc9af0683b","semId":"5d81fb469b06c44019333ff09f29b9a3530f8d9aada7ce5265d192193da5c26f"}}}]}`))
	if err != nil {
		return nil, err
	}
	bpCore.bySemID[anchorDbcProof] = anchor
	return registry, nil
}
