package library

import (
	"bytes"
	"errors"
	"slices"
	"strings"
)

// Port of rgb-aluvm 0.11.2-rc.3, src/library/segs.rs.
// SPDX-License-Identifier: Apache-2.0

type IsaName string
type IsaSeg []IsaName
type LibSeg []LibId

var (
	ErrIsaName     = errors.New("invalid ISA extension name")
	ErrSegmentSize = errors.New("AluVM segment length out of bounds")
)

func ParseIsaName(s string) (IsaName, error) {
	if len(s) < ISA_ID_MIN_LEN || len(s) > ISA_ID_MAX_LEN {
		return "", ErrIsaName
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'A' || c > 'Z') && (i == 0 || c < '0' || c > '9') {
			return "", ErrIsaName
		}
	}
	return IsaName(s), nil
}

func ParseIsaSeg(s string) (IsaSeg, error) {
	var seg IsaSeg
	for _, part := range strings.Split(s, " ") {
		name, err := ParseIsaName(part)
		if err != nil {
			return nil, err
		}
		seg = append(seg, name)
	}
	return IsaSegTryFromIter(seg)
}

func IsaSegTryFromIter(names []IsaName) (IsaSeg, error) {
	seg := slices.Clone(names)
	slices.Sort(seg)
	seg = slices.Compact(seg)
	if len(seg) > ISAE_SEGMENT_MAX_COUNT {
		return nil, ErrSegmentSize
	}
	return seg, nil
}

func (s IsaSeg) Count() uint8 { return uint8(len(s)) }

func (s IsaSeg) At(i uint8) (IsaName, bool) {
	if int(i) >= len(s) {
		return "", false
	}
	return s[i], true
}

func (s IsaSeg) String() string {
	names := make([]string, 0, len(s))
	for _, name := range s {
		names = append(names, string(name))
	}
	return strings.Join(names, " ")
}

func LibSegTryFromIter(libs []LibId) (LibSeg, error) {
	seg := slices.Clone(libs)
	slices.SortFunc(seg, func(a, b LibId) int { return bytes.Compare(a[:], b[:]) })
	seg = slices.Compact(seg)
	if len(seg) > LIBS_SEGMENT_MAX_COUNT {
		return nil, ErrSegmentSize
	}
	return seg, nil
}

func (s LibSeg) Count() uint8 { return uint8(len(s)) }

func (s LibSeg) At(i uint8) (LibId, bool) {
	if int(i) >= len(s) {
		return LibId{}, false
	}
	return s[i], true
}

func (s LibSeg) Index(lib LibId) (uint8, bool) {
	i := slices.Index(s, lib)
	if i == -1 {
		return 0, false
	}
	return uint8(i), true
}
