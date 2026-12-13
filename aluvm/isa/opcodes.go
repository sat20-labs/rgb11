package isa

// Reference rust implementation of AluVM (arithmetic logic unit virtual machine).
// To find more on AluVM please check <https://aluvm.org>
//
// SPDX-License-Identifier: Apache-2.0
//
// Written in 2021-2024 by
//     Dr Maxim Orlovsky <orlovsky@ubideco.org>
//
// Copyright (C) 2021-2022 LNP/BP Standards Association. All rights reserved.
// Copyright (C) 2023-2024 UBIDECO Labs,
//     Institute for Distributed and Cognitive Computing, Switzerland.
//     All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Port of rgb-aluvm 0.11.2-rc.3, src/isa/opcodes.rs.
const (
	INSTR_FAIL    uint8 = 0b00_000_000
	INSTR_TEST    uint8 = 0b00_000_001
	INSTR_JMP     uint8 = 0b00_000_010
	INSTR_JIF     uint8 = 0b00_000_011
	INSTR_ROUTINE uint8 = 0b00_000_100
	INSTR_CALL    uint8 = 0b00_000_101
	INSTR_EXEC    uint8 = 0b00_000_110
	INSTR_RET     uint8 = 0b00_000_111

	// Instructions setting register values
	INSTR_CLRA   uint8 = 0b00_001_000
	INSTR_CLRF   uint8 = 0b00_001_001
	INSTR_CLRR   uint8 = 0b00_001_010
	INSTR_PUTA   uint8 = 0b00_001_011
	INSTR_PUTF   uint8 = 0b00_001_100
	INSTR_PUTR   uint8 = 0b00_001_101
	INSTR_PUTIFA uint8 = 0b00_001_110
	INSTR_PUTIFR uint8 = 0b00_001_111

	// Instructions moving and swapping register values
	INSTR_MOV uint8 = 0b00_010_000
	INSTR_CPA uint8 = 0b00_010_001
	INSTR_CNA uint8 = 0b00_010_010
	INSTR_CNF uint8 = 0b00_010_011
	INSTR_CPR uint8 = 0b00_010_100
	INSTR_SPY uint8 = 0b00_010_101
	INSTR_CAF uint8 = 0b00_010_110
	INSTR_CFA uint8 = 0b00_010_111

	// Instructions comparing register values
	INSTR_LGT   uint8 = 0b00_011_000
	INSTR_CMP   uint8 = 0b00_011_001
	INSTR_IFZA  uint8 = 0b00_011_010
	INSTR_IFZR  uint8 = 0b00_011_011
	INSTR_IFNA  uint8 = 0b00_011_100
	INSTR_IFNR  uint8 = 0b00_011_101
	INSTR_ST    uint8 = 0b00_011_110
	INSTR_STINV uint8 = 0b00_011_111

	// Arithmetic instructions
	INSTR_ADD uint8 = 0b00_100_000
	INSTR_SUB uint8 = 0b00_100_001
	INSTR_MUL uint8 = 0b00_100_010
	INSTR_DIV uint8 = 0b00_100_011
	INSTR_STP uint8 = 0b00_100_100
	INSTR_NEG uint8 = 0b00_100_101
	INSTR_ABS uint8 = 0b00_100_110
	INSTR_REM uint8 = 0b00_100_111

	// Bit operations & boolean algebra instructions
	INSTR_AND  uint8 = 0b00_101_000
	INSTR_OR   uint8 = 0b00_101_001
	INSTR_XOR  uint8 = 0b00_101_010
	INSTR_NOT  uint8 = 0b00_101_011
	INSTR_SHF  uint8 = 0b00_101_100
	INSTR_SHC  uint8 = 0b00_101_101
	INSTR_REVA uint8 = 0b00_101_110
	INSTR_REVR uint8 = 0b00_101_111

	// Operations on byte strings
	INSTR_PUT  uint8 = 0b00_110_000
	INSTR_MVS  uint8 = 0b00_110_001
	INSTR_SWP  uint8 = 0b00_110_010
	INSTR_FILL uint8 = 0b00_110_011
	INSTR_LEN  uint8 = 0b00_110_100
	INSTR_CNT  uint8 = 0b00_110_101
	INSTR_EQ   uint8 = 0b00_110_110
	INSTR_CON  uint8 = 0b00_110_111

	INSTR_FIND uint8 = 0b00_111_000
	INSTR_EXTR uint8 = 0b00_111_001
	INSTR_INJ  uint8 = 0b00_111_010
	INSTR_JOIN uint8 = 0b00_111_011
	INSTR_SPLT uint8 = 0b00_111_100
	INSTR_INS  uint8 = 0b00_111_101
	INSTR_DEL  uint8 = 0b00_111_110
	INSTR_REV  uint8 = 0b00_111_111

	// No-operation instruction
	INSTR_NOP uint8 = 0b11_111_111

	// Reserved operations which can be used by future AluVM versions
	INSTR_RESV_FROM uint8 = 0b01_000_000
	INSTR_RESV_TO   uint8 = 0b01_111_111

	// ## ISA extensions:

	// ### Hashing (BPDIGEST)

	INSTR_RIPEMD uint8 = 0b10_000_000
	INSTR_SHA256 uint8 = 0b10_000_001
	INSTR_SHA512 uint8 = 0b10_000_010
	INSTR_BLAKE3 uint8 = 0b10_000_100

	// ### Secp256k1 operations (SECP256K1)

	INSTR_SECP_GEN uint8 = 0b10_001_000
	INSTR_SECP_MUL uint8 = 0b10_001_001
	INSTR_SECP_ADD uint8 = 0b10_001_010
	INSTR_SECP_NEG uint8 = 0b10_001_011

	// Opcodes with may be used by ISA extensions
	INSTR_ISAE_FROM uint8 = 0b10_000_000
	INSTR_ISAE_TO   uint8 = 0b11_111_110
)
