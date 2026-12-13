package schemas

import "sync"

// Upstream-Repository: rgb-protocol/rgb-schemas
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: e51bc3fffae40410e23111ebc129029b76cb5fd3
// Upstream-File: src/bfa.rs

const (
	bfaSchemaID      = "3I0xZVEQnQxYVk7vDnh5uNtQyUfsmThw6dX9n_Gvb5o#mama-swing-album"
	bfaTransferLibID = "alu:Q6d_Yx4G-KcYDHUi-cva6326-u~Y190j-tKbdtW9-Cz5I6S4#easy-square-open"
	bfaMintLibID     = "alu:J7VIDol0-~Ajyj93-H_GVx5y-RGUYpuS-hd1K4G8-wBg~usQ#solar-soviet-exodus"
	bfaBurnLibID     = "alu:W9Hi9zhA-gUjLYzF-NhR4Yfj-tNdewvr-ID9ub3O-L22NOiM#torso-friend-morgan"
)

var bfaDescriptor = Descriptor{BFA, "BridgedFungibleAsset", bfaSchemaID, "src/bfa.rs", "3c9e30d32b82a3f73d53877e1b106528ae1c0718041020934a89ccfe551841da", true, true, false, "mint-right"}

// scriptForBFA binds the upstream schema's validation sites to its official SD2 export.
// The export supplies the schema, type system and library bytes without duplicating their construction.
var scriptForBFA = sync.OnceValues(func() (officialScript, error) {
	return loadOfficialScript(BFA, scriptSitePin{}, map[uint64]scriptSitePin{
		stdTransferType: {bfaTransferLibID, transferOffset},
		8010:            {bfaBurnLibID, 0},
		8012:            {}, // link: validator None
		8013:            {bfaMintLibID, 0},
		8014:            {}, // propagate: validator None
		8016:            {}, // transferLink: validator None
	})
})
