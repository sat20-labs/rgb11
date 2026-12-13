package rgbvm

// Upstream-Repository: rgb-protocol/rgb-consensus
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: af951d80890258cbecaafa15bcd81c7c323fe70d
// Upstream-File: src/vm/opcodes.rs

// Only the instructions used by the currently enabled official scripts are enabled here.
const (
	instrCNG = 0xc2
	instrLDP = 0xc4
	instrLDS = 0xc5
	instrLDG = 0xc8
	instrLDC = 0xc9
	instrLDM = 0xca
	instrSVS = 0xd0
	instrSAS = 0xd1
	instrSPS = 0xd2
	instrVTS = 0xd3
	instrPLC = 0xd4
)
