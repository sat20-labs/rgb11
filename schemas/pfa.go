package schemas

import "sync"

// Upstream-Repository: rgb-protocol/rgb-schemas
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: e51bc3fffae40410e23111ebc129029b76cb5fd3
// Upstream-File: src/pfa.rs

const (
	pfaSchemaID      = "7eAd3G1EB7_TTvofBstReSW3csCs8RA4utQNGdjn8lU#segment-before-pony"
	pfaGenesisLibID  = "alu:PhKH0gGv-2qzTq19-qB1FoMX-Ri6tAnB-PEmb7aj-n8gDPqY#hilton-user-credit"
	pfaTransferLibID = "alu:xVZdYngf-pg79DLg-91z~zKl-FuI5dA2-oik7qGw-aYq09MM#numeric-student-gyro"
	pfaIssuerKey     = 3006
)

var pfaDescriptor = Descriptor{PFA, "PermissionedFungibleAsset", pfaSchemaID, "src/pfa.rs", "c2a518c78b28b2123a48c9be0d760814d2e2b25891b3af00868890a1290b2f0d", true, true, true, "permissioned"}

// scriptForPFA binds the upstream schema's validation sites to its official SD2 export.
// The export supplies the schema, type system and library bytes without duplicating their construction.
var scriptForPFA = sync.OnceValues(func() (officialScript, error) {
	return loadOfficialScript(PFA, scriptSitePin{pfaGenesisLibID, 0}, singleTransferPin(pfaTransferLibID))
})
