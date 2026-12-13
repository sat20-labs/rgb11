package isa

// Port of the bytecode flag representations in rgb-aluvm 0.11.2-rc.3,
// src/isa/flags.rs. Text parsing and arithmetic execution are separate.
// SPDX-License-Identifier: Apache-2.0
type SignFlag uint8

const (
	SignFlagUnsigned SignFlag = 0
	SignFlagSigned   SignFlag = 1
)

type NoneEqFlag uint8

const (
	NoneEqFlagEqual    NoneEqFlag = 1
	NoneEqFlagNonEqual NoneEqFlag = 0
)

type FloatEqFlag uint8

const (
	FloatEqFlagExact    FloatEqFlag = 0
	FloatEqFlagRounding FloatEqFlag = 1
)

type RoundingFlag uint8

const (
	RoundingFlagTowardsZero    RoundingFlag = 0
	RoundingFlagTowardsNearest RoundingFlag = 1
	RoundingFlagFloor          RoundingFlag = 2
	RoundingFlagCeil           RoundingFlag = 3
)

type MergeFlag uint8

const (
	MergeFlagSet MergeFlag = 0
	MergeFlagAdd MergeFlag = 1
	MergeFlagAnd MergeFlag = 2
	MergeFlagOr  MergeFlag = 3
)

type ExtendFlag uint8

const (
	ExtendFlagExtend ExtendFlag = 0
	ExtendFlagFail   ExtendFlag = 1
)

type SplitFlag uint8

const (
	SplitFlagNoneNone        SplitFlag = 0
	SplitFlagNoneNoneOnEmpty SplitFlag = 1
	SplitFlagNoneZeroOnEmpty SplitFlag = 2
	SplitFlagZeroZeroOnEmpty SplitFlag = 3
	SplitFlagCutNone         SplitFlag = 4
	SplitFlagCutZero         SplitFlag = 5
	SplitFlagZeroNone        SplitFlag = 6
	SplitFlagZeroZero        SplitFlag = 7
)

type InsertFlag uint8

const (
	InsertFlagFailOnLen       InsertFlag = 0
	InsertFlagFailOnOffset    InsertFlag = 1
	InsertFlagFailOnOffsetLen InsertFlag = 2
	InsertFlagExtend          InsertFlag = 3
	InsertFlagAppend          InsertFlag = 4
	InsertFlagExtendCut       InsertFlag = 5
	InsertFlagCut             InsertFlag = 6
	InsertFlagShorten         InsertFlag = 7
)

type DeleteFlag uint8

const (
	DeleteFlagNone   DeleteFlag = 0
	DeleteFlagZero   DeleteFlag = 1
	DeleteFlagCut    DeleteFlag = 2
	DeleteFlagExtend DeleteFlag = 3
)

type IntFlags struct {
	Signed bool
	Wrap   bool
}

// IntFlagsFromU2 mirrors the rc.3 decoder's 0x02 >> 1 mask. Both flags
// read bit zero, although AsU2 writes Wrap into bit one.
func IntFlagsFromU2(bits uint8) IntFlags {
	return IntFlags{Signed: bits&1 != 0, Wrap: bits&(0x02>>1) == 1}
}

func (f IntFlags) AsU2() uint8 {
	var bits uint8
	if f.Signed {
		bits |= 1
	}
	if f.Wrap {
		bits |= 2
	}
	return bits
}
