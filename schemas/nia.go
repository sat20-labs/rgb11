package schemas

import "sync"

// Upstream-Repository: rgb-protocol/rgb-schemas
// Upstream-Version: 0.11.2-rc.4
// Upstream-Commit: 97b9a3cc3c52a396ed259743cda145f4048acb89
// Upstream-File: src/nia.rs

const (
	niaSchemaID      = "RWhwUfTMpuP2Zfx1~j4nswCANGeJrYOqDcKelaMV4zU#remote-digital-pegasus"
	niaLibID         = "alu:q~CZ0ovt-UN9eBlc-VMn86mz-Kfd3ywu-f7~9jTB-k6A8tiY#japan-nylon-center"
	niaGenesisOffset = 9
)

var niaDescriptor = Descriptor{NIA, "NonInflatableAsset", niaSchemaID, "src/nia.rs", "4b6886a63b948248aa7de7c9f41b3afeb3677f45a8bd2e5ca7d9b89c3dcfc397", true, false, false, "none"}

// scriptForNIA binds the upstream schema's validation sites to its official SD2 export.
// The export supplies the schema, type system and library bytes without duplicating their construction.
var scriptForNIA = sync.OnceValues(func() (officialScript, error) {
	return loadOfficialScript(NIA, scriptSitePin{niaLibID, niaGenesisOffset}, singleTransferPin(niaLibID))
})
