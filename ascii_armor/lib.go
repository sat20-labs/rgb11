// Package ascii_armor contains the shared RGB ASCII armor format limits.
package ascii_armor

// Upstream: rgb-protocol/rgb-ascii-armor 1.0.7 (cd88c9a828e4a7d828fdd8245d07af554b2cd79a).
// src/lib.rs SHA256: 96817f48468ad37b5774d0723702d3c6a1f2296df9f67ebf9f53fdf919080dca.

// ASCIIArmorMaxLen is the maximum serialized container size.
const ASCIIArmorMaxLen = 64 * 1024 * 1024
