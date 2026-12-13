package schemas

import "sync"

// Upstream-Repository: rgb-protocol/rgb-schemas
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: e51bc3fffae40410e23111ebc129029b76cb5fd3
// Upstream-File: src/uda.rs

const (
	udaSchemaID      = "~6rjymf3GTE840lb5JoXm2aFwE8eWCk3mCjOf_mUztE#spider-montana-fantasy"
	udaLibID         = "alu:NhZxdclE-0421s28-MHR~kz~-SadRGjv-iUElfKp-6DiE1KU#metal-coral-charter"
	udaGenesisOffset = 11
)

var udaDescriptor = Descriptor{UDA, "UniqueDigitalAsset", udaSchemaID, "src/uda.rs", "4fc806c4d2d360b7fba830cb6ebaaf8837629d5695d33fc3d552d8021f28538c", false, false, false, "none"}

// scriptForUDA binds the upstream schema's validation sites to its official SD2 export.
// The export supplies the schema, type system and library bytes without duplicating their construction.
var scriptForUDA = sync.OnceValues(func() (officialScript, error) {
	return loadOfficialScript(UDA, scriptSitePin{udaLibID, udaGenesisOffset}, singleTransferPin(udaLibID))
})
