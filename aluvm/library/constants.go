package library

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

//! Constants defined for AluVM libraries

// Port of rgb-aluvm 0.11.2-rc.3, src/library/constants.rs.
const (
	CODE_SEGMENT_MAX_LEN = 0xFFFF

	DATA_SEGMENT_MAX_LEN = 0xFFFF

	// / Maximum number of libraries that may be referenced (used by) any other library; i.e. limit for
	// / the number of records inside program segment.
	LIBS_SEGMENT_MAX_COUNT = 0xFF

	// / Maximum total number of libraries which may be used by a single program; i.e. maximal number of
	// / nodes in a library dependency tree.
	LIBS_MAX_TOTAL uint16 = 1024

	ISAE_SEGMENT_MAX_COUNT = 64

	ISA_ID_MIN_LEN = 2

	ISA_ID_MAX_LEN = 8

	ISA_ID_ALU      = "ALU"
	ISA_ID_BPDIGEST = "BPDIGEST"
	ISA_ID_SECP256K = "SECP256K"

	ISA_ID_ALURE = "ALURE"
	ISA_ID_SIMD  = "SIMD"
	ISA_ID_INET2 = "INET4"
	ISA_ID_WEB4  = "WEB4"

	ISA_ID_BITCOIN = "BITCOIN"
	ISA_ID_BP      = "BP"
	ISA_ID_RGB     = "RGB"
	ISA_ID_LNP     = "LNP"

	ISA_ID_REBICA = "REBICA"
)
