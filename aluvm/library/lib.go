package library

import (
	"crypto/sha256"
	"encoding/binary"

	"github.com/sat20-labs/rgb11/baid64"
)

// Port of rgb-aluvm 0.11.2-rc.3, src/library/lib.rs.
// SPDX-License-Identifier: Apache-2.0

const LIB_ID_TAG = "urn:ubideco:aluvm:lib:v01#230304"

type LibId [32]byte

type Lib struct {
	Isae IsaSeg
	Code []byte
	Data []byte
	Libs LibSeg
}

type LibSite struct {
	Lib LibId
	Pos uint16
}

func LibSiteWith(pos uint16, lib LibId) LibSite { return LibSite{Lib: lib, Pos: pos} }

// LibIdWith implements LibId::with. ISA names and library dependencies are
// supplied in their segmented wire order. The length casts are upstream's.
func LibIdWith(isae string, code, data []byte, libs LibSeg) LibId {
	tag := sha256.Sum256([]byte(LIB_ID_TAG))
	hasher := sha256.New()
	hasher.Write(tag[:])
	hasher.Write(tag[:])
	hasher.Write([]byte{byte(len(isae))})
	hasher.Write([]byte(isae))
	var lenBytes [2]byte
	binary.LittleEndian.PutUint16(lenBytes[:], uint16(len(code)))
	hasher.Write(lenBytes[:])
	hasher.Write(code)
	binary.LittleEndian.PutUint16(lenBytes[:], uint16(len(data)))
	hasher.Write(lenBytes[:])
	hasher.Write(data)
	hasher.Write([]byte{libs.Count()})
	for _, lib := range libs {
		hasher.Write(lib[:])
	}
	var id LibId
	copy(id[:], hasher.Sum(nil))
	return id
}

func (l Lib) ID() LibId { return LibIdWith(l.Isae.String(), l.Code, l.Data, l.Libs) }

var libIdBaid64 = baid64.Options{
	HRI: "alu", Prefix: true, Chunking: true, ChunkFirst: 8, ChunkLength: 7, Mnemonic: true,
}

func (id LibId) String() string {
	s, _ := baid64.Encode32(id, libIdBaid64)
	return s
}

func ParseLibId(s string) (LibId, error) {
	id, err := baid64.Decode32(s, libIdBaid64)
	return LibId(id), err
}
