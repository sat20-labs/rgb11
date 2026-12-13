package consignment

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 47019e182d2203a9adde37a3632a744de8075d84
// Upstream-File: src/containers/util.rs

// consignmentVer has one current format, as does upstream ConsignmentVer.
// V0 is separately declared with its legacy structures.
type consignmentVer uint8

const consignmentV1 consignmentVer = 1
