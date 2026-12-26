package schemas

import "sync"

// Upstream-Repository: rgb-protocol/rgb-schemas
// Upstream-Version: 0.11.2-rc.4
// Upstream-Commit: 97b9a3cc3c52a396ed259743cda145f4048acb89
// Upstream-File: src/pfa.rs

const (
	pfaSchemaID      = "lV2cJYz_xY5Ux3_qsrL71D0p86FUlACX~94n6AEc5TM#camel-magnum-ladder"
	pfaGenesisLibID  = "alu:PhKH0gGv-2qzTq19-qB1FoMX-Ri6tAnB-PEmb7aj-n8gDPqY#hilton-user-credit"
	pfaTransferLibID = "alu:xVZdYngf-pg79DLg-91z~zKl-FuI5dA2-oik7qGw-aYq09MM#numeric-student-gyro"
	pfaIssuerKey     = 3006
)

var pfaDescriptor = Descriptor{PFA, "PermissionedFungibleAsset", pfaSchemaID, "src/pfa.rs", "407002f1fffbcafe409ac90a54281f3c5e07aa45f78a35f05c4d5162b867110e", true, true, true, "permissioned"}

// scriptForPFA binds the upstream schema's validation sites to its official SD2 export.
// The export supplies the schema, type system and library bytes without duplicating their construction.
var scriptForPFA = sync.OnceValues(func() (officialScript, error) {
	return loadOfficialScript(PFA, scriptSitePin{pfaGenesisLibID, 0}, singleTransferPin(pfaTransferLibID))
})
