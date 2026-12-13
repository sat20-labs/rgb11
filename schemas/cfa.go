package schemas

import "sync"

// Upstream-Repository: rgb-protocol/rgb-schemas
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: e51bc3fffae40410e23111ebc129029b76cb5fd3
// Upstream-File: src/cfa.rs

const (
	cfaSchemaID = "JgqK5hJX9YBT4osCV7VcW_iLTcA5csUCnLzvaKTTrNY#mars-house-friend"
)

var cfaDescriptor = Descriptor{CFA, "CollectibleFungibleAsset", cfaSchemaID, "src/cfa.rs", "c7f91ed1193571a2ae0ed23ebb646af7d8a142aaadd44ca4c1268f5825605b2f", true, false, false, "none"}

// scriptForCFA binds the upstream schema's validation sites to its official SD2 export.
// The export supplies the schema, type system and library bytes without duplicating their construction.
var scriptForCFA = sync.OnceValues(func() (officialScript, error) {
	return loadOfficialScript(CFA, scriptSitePin{niaLibID, niaGenesisOffset}, singleTransferPin(niaLibID))
})
