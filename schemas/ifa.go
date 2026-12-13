package schemas

import "sync"

// Upstream-Repository: rgb-protocol/rgb-schemas
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: e51bc3fffae40410e23111ebc129029b76cb5fd3
// Upstream-File: src/ifa.rs

const (
	ifaSchemaID       = "A2n9kPNWtXUqwQJyXfY8yGHKyEPZgvrNYYYPGhXawOk#graph-salute-retro"
	ifaGenesisLibID   = "alu:8ZoK~3mI-2va6GiE-0QWivgD-lYSMUpA-TiLV7Bu-bd5r5c4#profile-satire-address"
	ifaTransferLibID  = "alu:jotmCWgy-_LVBNaf-7EN2ojd-6fBfSsp-LhbsJVG-n~P~isc#kiwi-maze-parade"
	ifaTransferInflID = "alu:Gf9kL7iT-o7kL_hC-ggh9LE2-QLGI1h_-hodd6kp-2AOEEyM#finance-cargo-dilemma"
	ifaInflateLibID   = "alu:8jt~afZ~-w2xzAGe-cerJDDO-giCINh4-UhzjoK4-91qx3Ko#motor-ricardo-chief"
	ifaBurnLibID      = "alu:uNTD5U2U-rbc3n_4-diMk8GP-9iVshKp-S22y3ll-Nhi_1Ik#capitan-option-halt"
)

var ifaDescriptor = Descriptor{IFA, "InflatableFungibleAsset", ifaSchemaID, "src/ifa.rs", "ea66acda5d29077f83a33a808892c81ef2271cfc6794e235cb07108236d511d3", true, true, false, "none"}

// scriptForIFA binds the upstream schema's validation sites to its official SD2 export.
// The export supplies the schema, type system and library bytes without duplicating their construction.
var scriptForIFA = sync.OnceValues(func() (officialScript, error) {
	return loadOfficialScript(IFA, scriptSitePin{ifaGenesisLibID, 0}, map[uint64]scriptSitePin{
		stdTransferType: {ifaTransferLibID, transferOffset},
		8000:            {ifaInflateLibID, 0},
		8010:            {ifaBurnLibID, 0},
		8012:            {}, // link: validator None
		8015:            {ifaTransferInflID, 0},
		8016:            {}, // transferLink: validator None
	})
})
