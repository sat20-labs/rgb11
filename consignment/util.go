package consignment

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.4
// Upstream-Commit: 58d4e74fb4383c9f926b0e86796e07dbbee7d5b9
// Upstream-File: src/containers/util.rs

// consignmentVer has one current format, as does upstream ConsignmentVer.
// V0 is separately declared with its legacy structures.
type consignmentVer uint8

const consignmentV1 consignmentVer = 1
