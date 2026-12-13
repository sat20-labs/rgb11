use aluvm::data::{ByteStr, FloatLayout, MaybeNumber, Number};
use aluvm::isa::{
    ArithmeticOp, BytesOp, CmpOp, ControlFlowOp, DeleteFlag, FloatEqFlag, InsertFlag, Instr, MoveOp, PutOp,
    RoundingFlag, Secp256k1Op, SplitFlag,
};
use aluvm::library::{Lib, LibSite};
use aluvm::reg::{Reg16, Reg32, Reg8, RegA, RegA2, RegAF, RegBlockAR, RegF, RegR};
use aluvm::Vm;
use serde_json::json;

fn byte_cases() -> Vec<(&'static str, Vec<Instr>)> {
    fn string(idx: u8, value: &[u8]) -> Instr {
        Instr::Bytes(BytesOp::Put(idx.into(), Box::new(ByteStr::with(value)), false))
    }
    fn a16(idx: Reg32, value: u16) -> Instr {
        Instr::Put(PutOp::PutA(RegA::A16, idx, MaybeNumber::from(value).into()))
    }
    fn con(a: &[u8], b: &[u8], n: u16) -> Vec<Instr> {
        vec![
            string(0, a),
            string(1, b),
            a16(Reg32::Reg0, n),
            a16(Reg32::Reg1, u16::MAX),
            a16(Reg32::Reg2, u16::MAX),
            Instr::Bytes(BytesOp::Con(0u8.into(), 1u8.into(), Reg32::Reg0, Reg32::Reg1, Reg32::Reg2)),
        ]
    }
    use Reg16::{Reg0 as Short0, Reg1 as Short1, Reg2 as Short2};
    use Reg32::{Reg0, Reg2};
    vec![
        ("bytes-con-first", con(b"apple_banana_kiwi", b"apple@banana@kiwi", 0)),
        ("bytes-con-middle", con(b"apple_banana_kiwi", b"apple@banana@kiwi", 1)),
        ("bytes-con-last", con(b"apple_banana_kiwi", b"apple@banana@kiwi", 2)),
        ("bytes-con-not-found", con(b"apple_banana_kiwi", b"apple@banana@kiwi", 3)),
        ("bytes-con-consumed-boundary", con(b"abXZe", b"axYYe", 1)),
        ("bytes-con-no-overlap", con(b"aaa", b"bbbb", 0)),
        ("bytes-extr-a16", vec![
            string(0, b"abcd"),
            a16(Reg0, 1),
            Instr::Bytes(BytesOp::Extr(0u8.into(), RegA::A16.into(), Short2, Short0)),
        ]),
        ("bytes-extr-partial-r160", vec![
            string(0, b"abc"),
            a16(Reg0, 1),
            Instr::Bytes(BytesOp::Extr(0u8.into(), RegR::R160.into(), Short1, Short0)),
        ]),
        ("bytes-extr-outside-clears", vec![
            string(0, b"abc"),
            a16(Reg0, 3),
            a16(Reg2, 99),
            Instr::Bytes(BytesOp::Extr(0u8.into(), RegA::A16.into(), Short2, Short0)),
        ]),
        ("bytes-inj-no-offset-clears", vec![
            string(0, b"abc"),
            a16(Reg2, 255),
            Instr::Bytes(BytesOp::Inj(0u8.into(), RegA::A16.into(), Short2, Short0)),
        ]),
        ("bytes-join-empty-rhs", vec![
            string(0, b"abc"),
            string(1, b""),
            Instr::Bytes(BytesOp::Join(0u8.into(), 1u8.into(), 1u8.into())),
        ]),
        ("bytes-join-unset-clears", vec![
            string(0, b"abc"),
            string(1, b"kept"),
            Instr::Bytes(BytesOp::Join(0u8.into(), 2u8.into(), 0u8.into())),
        ]),
        ("bytes-split-clears", vec![
            string(0, b"abc"),
            string(1, b"xyz"),
            Instr::Bytes(BytesOp::Splt(SplitFlag::ZeroZero, Reg0, 0u8.into(), 0u8.into(), 1u8.into())),
        ]),
        ("bytes-insert-clears", vec![
            string(0, b"abc"),
            string(1, b"xyz"),
            Instr::Bytes(BytesOp::Ins(InsertFlag::Append, Reg0, 0u8.into(), 1u8.into())),
        ]),
        ("bytes-delete-clears-and-continues", vec![
            string(0, b"abc"),
            string(1, b"xyz"),
            Instr::Bytes(BytesOp::Del(DeleteFlag::Zero, RegA2::A8, Reg0, RegA2::A16, Reg2, true, false, 0u8.into(), 1u8.into())),
            Instr::Cmp(CmpOp::StInv),
        ]),
    ]
}

fn secp256k1_cases() -> Vec<(&'static str, Vec<Instr>)> {
    use Reg32::{Reg0, Reg1, Reg2, Reg13, Reg14, Reg31};
    use Reg8::{Reg1 as Short1, Reg2 as Short2, Reg7 as Short7};
    let to_scalar = |value: u16| {
        let mut bytes = [0u8; 32];
        bytes[..2].copy_from_slice(&value.to_le_bytes());
        MaybeNumber::from(Number::from_slice(bytes))
    };
    let put_r = |idx: Reg32, value: u16| {
        Instr::Put(PutOp::PutR(RegR::R256, idx, to_scalar(value).into()))
    };
    let group_order = [
        0x41, 0x41, 0x36, 0xd0, 0x8c, 0x5e, 0xd2, 0xbf, 0x3b, 0xa0, 0x48, 0xaf, 0xe6,
        0xdc, 0xae, 0xba, 0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
        0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
    ];
    let mut below_order = group_order;
    below_order[0] -= 1;
    let mut above_order = group_order;
    above_order[0] += 1;
    let put_scalar = |idx: Reg32, bytes: [u8; 32]| {
        let value = MaybeNumber::from(Number::from_slice(bytes));
        Instr::Put(PutOp::PutR(RegR::R256, idx, value.into()))
    };
    let put_invalid_point = |idx: Reg32| {
        let value = MaybeNumber::from(Number::from_slice([0u8; 64]));
        Instr::Put(PutOp::PutR(RegR::R512, idx, value.into()))
    };
    let gen = |src, dst| Instr::Secp256k1(Secp256k1Op::Gen(src, dst));
    let mul = |block, scal, src, dst| Instr::Secp256k1(Secp256k1Op::Mul(block, scal, src, dst));
    let add = |src, dst| Instr::Secp256k1(Secp256k1Op::Add(src, dst));
    let neg = |src, dst| Instr::Secp256k1(Secp256k1Op::Neg(src, dst));

    vec![
        ("secp-gen-little-endian", vec![put_r(Reg31, 0x0102), gen(Reg31, Short7)]),
        ("secp-gen-zero-clears", vec![
            put_r(Reg0, 1), gen(Reg0, Short1), put_r(Reg0, 0), gen(Reg0, Short1),
        ]),
        ("secp-gen-order-clears", vec![
            put_r(Reg0, 1), gen(Reg0, Short1), put_scalar(Reg0, group_order), gen(Reg0, Short1),
        ]),
        ("secp-gen-order-plus-one-clears", vec![
            put_r(Reg0, 1), gen(Reg0, Short1), put_scalar(Reg0, above_order), gen(Reg0, Short1),
        ]),
        ("secp-gen-order-minus-one", vec![put_scalar(Reg1, below_order), gen(Reg1, Short1)]),
        ("secp-mul-r256", vec![
            put_r(Reg0, 2), gen(Reg0, Short1), put_r(Reg14, 3),
            mul(RegBlockAR::R, Reg14, Reg1, Reg31),
        ]),
        ("secp-mul-a256", vec![
            put_r(Reg0, 2), gen(Reg0, Short1),
            Instr::Put(PutOp::PutA(RegA::A256, Reg13, to_scalar(3).into())),
            mul(RegBlockAR::A, Reg13, Reg1, Reg2),
        ]),
        ("secp-mul-zero-clears", vec![
            put_r(Reg0, 2), gen(Reg0, Short1), put_r(Reg14, 0),
            mul(RegBlockAR::R, Reg14, Reg1, Reg1),
        ]),
        ("secp-mul-invalid-point-clears", vec![
            put_r(Reg0, 2), gen(Reg0, Short1), put_invalid_point(Reg2),
            mul(RegBlockAR::R, Reg0, Reg2, Reg1),
        ]),
        ("secp-mul-overflow-clears", vec![
            put_r(Reg0, 2), gen(Reg0, Short1), put_scalar(Reg14, above_order),
            mul(RegBlockAR::R, Reg14, Reg1, Reg1),
        ]),
        ("secp-add-in-place", vec![
            put_r(Reg0, 5), gen(Reg0, Short1), put_r(Reg0, 7), gen(Reg0, Short2),
            add(Reg1, Short2),
        ]),
        ("secp-add-infinity-clears", vec![
            put_r(Reg0, 1), gen(Reg0, Short1), neg(Reg1, Short2), add(Reg1, Short2),
        ]),
        ("secp-neg-in-place", vec![put_r(Reg0, 1), gen(Reg0, Short1), neg(Reg1, Short1)]),
        ("secp-neg-invalid-point-clears", vec![
            put_r(Reg0, 1), gen(Reg0, Short1), put_invalid_point(Reg2), neg(Reg2, Short1),
        ]),
        ("secp-gen-preserves-failed-status", vec![
            put_r(Reg0, 1), Instr::Cmp(CmpOp::StInv), gen(Reg0, Short1),
        ]),
        ("secp-mul-missing-scalar-clears", vec![
            put_r(Reg0, 1), gen(Reg0, Short1), mul(RegBlockAR::R, Reg14, Reg1, Reg1),
        ]),
    ]
}

fn seeded_float_cases() -> Vec<serde_json::Value> {
    // Seed the official F registers directly to isolate arithmetic from
    // materializing its operands. Separate cases cover real PutF/ClrF.
    type Spec = (&'static str, u8, Option<u64>, Option<u64>);
    let f32: &[Spec] = &[
        ("add-tie-even", b'+', Some(0x3f800000), Some(0x33800000)),
        ("add-tie-odd", b'+', Some(0x3f800001), Some(0x33800000)),
        ("add-tie-negative", b'+', Some(0xbf800000), Some(0xb3800000)),
        ("sub-nonzero", b'-', Some(0x3f800000), Some(0x40b00000)),
        ("sub-negative-zero", b'-', Some(0x80000000), Some(0)),
        ("mul-positive-overflow", b'*', Some(0x7f7fffff), Some(0x40000000)),
        ("mul-negative-overflow", b'*', Some(0xff7fffff), Some(0x40000000)),
        ("mul-exact-subnormal", b'*', Some(0x00800000), Some(0x3f000000)),
        ("mul-inexact-subnormal", b'*', Some(1), Some(0x3f000000)),
        ("mul-round-to-min-normal", b'*', Some(0x00800000), Some(0x3f7fffff)),
        ("div-inexact", b'/', Some(0x3f800000), Some(0x41200000)),
        ("div-by-zero", b'/', Some(0x3f800000), Some(0)),
        ("div-negative-by-inf", b'/', Some(0xbf800000), Some(0x7f800000)),
        ("add-opposing-inf", b'+', Some(0x7f800000), Some(0xff800000)),
        ("add-nan", b'+', Some(0x7fc00000), Some(0x3f800000)),
        ("add-missing", b'+', None, Some(0x3f800000)),
    ];
    let f64: &[Spec] = &[
        ("add-tie-even", b'+', Some(0x3ff0000000000000), Some(0x3ca0000000000000)),
        ("add-tie-odd", b'+', Some(0x3ff0000000000001), Some(0x3ca0000000000000)),
        ("add-tie-negative", b'+', Some(0xbff0000000000000), Some(0xbca0000000000000)),
        ("sub-tie", b'-', Some(0x3ff0000000000000), Some(0xbca0000000000000)),
        ("sub-to-zero", b'-', Some(0x3ff0000000000000), Some(0x3ff0000000000000)),
        ("mul-positive-overflow", b'*', Some(0x7fefffffffffffff), Some(0x4000000000000000)),
        ("mul-negative-overflow", b'*', Some(0xffefffffffffffff), Some(0x4000000000000000)),
        ("mul-exact-subnormal", b'*', Some(0x0010000000000000), Some(0x3fe0000000000000)),
        ("mul-inexact-subnormal", b'*', Some(1), Some(0x3fe0000000000000)),
        ("mul-round-to-min-normal", b'*', Some(0x0010000000000000), Some(0x3fefffffffffffff)),
        ("div-inexact", b'/', Some(0x3ff0000000000000), Some(0xc024000000000000)),
        ("div-inf-by-zero", b'/', Some(0xfff0000000000000), Some(0)),
        ("div-inf-by-inf", b'/', Some(0xfff0000000000000), Some(0x7ff0000000000000)),
        ("mul-inf-by-zero", b'*', Some(0x7ff0000000000000), Some(0)),
        ("div-inexact-subnormal", b'/', Some(0x0010000000000000), Some(0x4008000000000000)),
        ("div-zero-by-zero", b'/', Some(0), Some(0x8000000000000000)),
    ];
    let modes = [
        ("zero", RoundingFlag::TowardsZero),
        ("nearest", RoundingFlag::TowardsNearest),
        ("floor", RoundingFlag::Floor),
        ("ceil", RoundingFlag::Ceil),
    ];
    let mut result = Vec::new();
    for (width, fam, fam_code, specs) in [
        ("f32", RegF::F32, 2, f32),
        ("f64", RegF::F64, 3, f64),
    ] {
        for &(name, op, left, right) in specs {
            for &(mode, flags) in &modes {
                let (src, dst) = (Reg32::Reg1, Reg32::Reg2);
                let instruction = match op {
                    b'+' => ArithmeticOp::AddF(flags, fam, src, dst),
                    b'-' => ArithmeticOp::SubF(flags, fam, src, dst),
                    b'*' => ArithmeticOp::MulF(flags, fam, src, dst),
                    b'/' => ArithmeticOp::DivF(flags, fam, src, dst),
                    _ => unreachable!(),
                };
                let seq: [Instr; 2] = [
                    Instr::Arithmetic(instruction),
                    Instr::ControlFlow(ControlFlowOp::Ret),
                ];
                let lib = Lib::assemble(&seq).unwrap();
                let id = lib.id();
                let mut vm: Vm = Vm::new();
                let mut inputs = Vec::new();
                for (idx, reg, bits) in [(1, src, left), (2, dst, right)] {
                    if let Some(bits) = bits {
                        let bytes = if fam == RegF::F32 {
                            (bits as u32).to_le_bytes().to_vec()
                        } else {
                            bits.to_le_bytes().to_vec()
                        };
                        vm.registers.set_n(fam, reg, Number::from_slice(&bytes));
                        inputs.push(json!({"kind": fam_code, "index": idx, "value": bytes}));
                    }
                }
                let ok = vm.exec(LibSite::with(0, id), |want| (want == id).then_some(&lib), &());
                let out = |kind, reg| {
                    (*vm.registers.get_n(kind, reg)).as_ref().map(|n| n.as_ref().to_vec())
                };
                let code: &[u8] = lib.code.as_ref();
                let data: &[u8] = lib.data.as_ref();
                result.push(json!({
                    "name": format!("{width}-{name}-{mode}"),
                    "isa": lib.isae.to_string(), "code": code, "data": data, "ok": ok,
                    "float_inputs": inputs,
                    "f32_1": out(RegF::F32, src), "f32_2": out(RegF::F32, dst),
                    "f64_1": out(RegF::F64, src), "f64_2": out(RegF::F64, dst),
                }));
            }
        }
    }
    result
}

fn float_put(kind: RegF, dst: Reg32, bits: u64) -> Instr {
    let (bytes, layout) = match kind {
        RegF::F32 => ((bits as u32).to_le_bytes().to_vec(), FloatLayout::IeeeSingle),
        RegF::F64 => (bits.to_le_bytes().to_vec(), FloatLayout::IeeeDouble),
        _ => unreachable!(),
    };
    let val = MaybeNumber::from(Number::with(bytes, layout).unwrap());
    Instr::Put(PutOp::PutF(kind, dst, val.into()))
}

fn float_bytecode_cases() -> Vec<serde_json::Value> {
    use Reg32::{Reg1, Reg2};
    use RegF::{F32, F64};
    use RoundingFlag::TowardsNearest as Nearest;
    let put = float_put;
    let clear = |kind, dst| Instr::Put(PutOp::ClrF(kind, dst));
    let status_invert = || Instr::Cmp(CmpOp::StInv);
    let cases: Vec<(&str, Vec<Instr>, bool)> = vec![
        ("f32-bytecode-put-add", vec![
            put(F32, Reg1, 0x3fa00000),
            put(F32, Reg2, 0x40200000),
            Instr::Arithmetic(ArithmeticOp::AddF(Nearest, F32, Reg1, Reg2)),
        ], false),
        ("f64-bytecode-put-div", vec![
            put(F64, Reg1, 0x3ff0000000000000),
            put(F64, Reg2, 0x4024000000000000),
            Instr::Arithmetic(ArithmeticOp::DivF(Nearest, F64, Reg1, Reg2)),
        ], false),
        ("f32-bytecode-clear-unset", vec![clear(F32, Reg1)], false),
        ("f64-bytecode-clear-existing", vec![
            put(F64, Reg1, 0x4008000000000000), clear(F64, Reg1),
        ], false),
        ("f64-bytecode-clear-then-mul", vec![
            put(F64, Reg1, 0x3ff0000000000000),
            put(F64, Reg2, 0x4008000000000000),
            clear(F64, Reg1),
            Instr::Arithmetic(ArithmeticOp::MulF(Nearest, F64, Reg1, Reg2)),
        ], false),
        ("f32-bytecode-put-quiet-nan", vec![put(F32, Reg1, 0x7fc00000)], false),
        ("f64-bytecode-put-signaling-nan", vec![put(F64, Reg1, 0x7ff0000000000001)], false),
        ("f64-bytecode-put-nan-overwrite", vec![
            put(F64, Reg1, 0x4008000000000000), put(F64, Reg1, 0x7ff8000000000000),
        ], false),
        ("f32-bytecode-put-negative-zero", vec![put(F32, Reg1, 0x80000000)], false),
        ("f64-bytecode-put-negative-zero", vec![put(F64, Reg1, 0x8000000000000000)], false),
        ("f32-bytecode-put-short-clears", vec![
            put(F32, Reg1, 0x3f123456), put(F32, Reg1, 0x404321ab),
        ], true),
        ("f64-bytecode-put-short-clears", vec![
            put(F64, Reg1, 0x3ffedcba98765432), put(F64, Reg1, 0x40012345678abcde),
        ], true),
        ("f32-bytecode-put-preserves-failed-status", vec![
            status_invert(), put(F32, Reg1, 0x3f800000),
        ], false),
        ("f64-bytecode-clear-preserves-failed-status", vec![
            put(F64, Reg1, 0x4008000000000000), status_invert(), clear(F64, Reg1),
        ], false),
    ];
    cases.into_iter().map(|(name, program, short)| report_float_program(name, program, short)).collect()
}

fn report_float_program(name: &str, mut instrs: Vec<Instr>, short: bool) -> serde_json::Value {
    use Reg32::{Reg1, Reg2};
    use RegF::{F32, F64};
    instrs.push(Instr::ControlFlow(ControlFlowOp::Ret));
    let mut lib = Lib::assemble(&instrs).unwrap();
    if short {
        // Cut only the latter immediate; its code and offset still come
        // from the official assembler.
        let data: &[u8] = lib.data.as_ref();
        let code: &[u8] = lib.code.as_ref();
        lib = Lib::with(&lib.isae.to_string(), code.to_vec(), data[..data.len()-1].to_vec(), lib.libs).unwrap();
    }
    let id = lib.id();
    let mut vm: Vm = Vm::new();
    let ok = vm.exec(LibSite::with(0, id), |want| (want == id).then_some(&lib), &());
    let out = |kind, reg| {
        (*vm.registers.get_n(kind, reg)).as_ref().map(|n| n.as_ref().to_vec())
    };
    let code: &[u8] = lib.code.as_ref();
    let data: &[u8] = lib.data.as_ref();
    json!({
        "name": name, "isa": lib.isae.to_string(), "code": code, "data": data, "ok": ok,
        "f32_1": out(F32, Reg1), "f32_2": out(F32, Reg2),
        "f64_1": out(F64, Reg1), "f64_2": out(F64, Reg2),
    })
}

fn compare_move_sign_cases() -> Vec<serde_json::Value> {
    use FloatEqFlag::{Exact, Rounding};
    use Reg32::{Reg1, Reg2};
    let mut result = Vec::new();
    for (width, fam, one, half, sign, inf, nan) in [
        ("f32", RegF::F32, 0x3f800000, 0x3f000000, 0x80000000, 0x7f800000, 0x7fc00000),
        ("f64", RegF::F64, 0x3ff0000000000000, 0x3fe0000000000000, 0x8000000000000000, 0x7ff0000000000000, 0x7ff8000000000000),
    ] {
        let gt = |flag| Instr::Cmp(CmpOp::GtF(flag, fam, Reg1, Reg2));
        let lt = |flag| Instr::Cmp(CmpOp::LtF(flag, fam, Reg1, Reg2));
        let eq = |flag| Instr::Cmp(CmpOp::EqF(flag, fam, Reg1, Reg2));
        let mov = |src, dst| Instr::Move(MoveOp::MovF(fam, src, dst));
        let dup = |src, dst| Instr::Move(MoveOp::DupF(fam, src, dst));
        let swp = |src, dst| Instr::Move(MoveOp::SwpF(fam, src, dst));
        let neg = || Instr::Arithmetic(ArithmeticOp::Neg(RegAF::F(fam), Reg16::Reg1));
        let abs = || Instr::Arithmetic(ArithmeticOp::Abs(RegAF::F(fam), Reg16::Reg1));
        let cases: Vec<(&str, Option<u64>, Option<u64>, Instr, bool)> = vec![
            ("eq-exact-adjacent", Some(one), Some(one + 1), eq(Exact), false),
            ("eq-rounded-adjacent", Some(one), Some(one + 1), eq(Rounding), false),
            ("eq-rounded-same", Some(one + 1), Some(one + 1), eq(Rounding), true),
            ("eq-signed-zero", Some(sign), Some(0), eq(Exact), true),
            ("eq-nan", Some(nan), Some(nan), eq(Exact), false),
            ("eq-rounded-unset", None, Some(one), eq(Rounding), false),
            ("gt-exact-negative", Some(sign | one), Some(one), gt(Exact), false),
            ("gt-rounded-negative", Some(sign | one), Some(one), gt(Rounding), true),
            ("lt-exact-exponent-boundary", Some(half), Some(one), lt(Exact), true),
            ("lt-rounded-exponent-boundary", Some(half), Some(one), lt(Rounding), false),
            ("gt-exact-infinity", Some(inf), Some(inf - 1), gt(Exact), false),
            ("lt-exact-negative-subnormal", Some(sign | 1), Some(sign), lt(Exact), false),
            ("mov-preserves-failed-status", Some(sign | one), Some(one), mov(Reg1, Reg2), true),
            ("mov-self-clears", Some(one), None, mov(Reg1, Reg1), false),
            ("dup-copies", Some(half), Some(one), dup(Reg1, Reg2), false),
            ("dup-unset-clears", None, Some(one), dup(Reg1, Reg2), false),
            ("swp-values", Some(half), Some(sign | one), swp(Reg1, Reg2), false),
            ("swp-unset", None, Some(one), swp(Reg1, Reg2), false),
            ("neg-positive", Some(one), None, neg(), true),
            ("neg-negative-infinity", Some(sign | inf), None, neg(), false),
            ("neg-zero", Some(sign), None, neg(), false),
            ("neg-unset", None, None, neg(), false),
            ("abs-negative-subnormal", Some(sign | 1), None, abs(), true),
            ("abs-positive-infinity", Some(inf), None, abs(), false),
            ("abs-nan", Some(nan), None, abs(), false),
        ];
        for (name, a, b, instr, previous_failure) in cases {
            let mut program = Vec::new();
            for (dst, init) in [(Reg1, a), (Reg2, b)] {
                if let Some(init) = init {
                    program.push(float_put(fam, dst, init));
                }
            }
            if previous_failure {
                program.push(Instr::Cmp(CmpOp::StInv));
            }
            program.push(instr);
            result.push(report_float_program(&format!("{width}-{name}"), program, false));
        }
    }
    result
}

fn float_convert_cases() -> Vec<serde_json::Value> {
    use Reg32::{Reg1, Reg2};
    use RegF::{F32, F64};
    type Case = (&'static str, RegF, RegF, Option<u64>);
    let cases: &[Case] = &[
        ("cnf-widen-one-tenth", F32, F64, Some(0x3dcccccd)),
        ("cnf-widen-decimal-half-up", F32, F64, Some(0x39000000)),
        ("cnf-widen-negative-decimal-half-up", F32, F64, Some(0xb9000000)),
        ("cnf-widen-exact-one", F32, F64, Some(0x3f800000)),
        ("cnf-widen-smallest-subnormal", F32, F64, Some(1)),
        ("cnf-widen-negative-subnormal", F32, F64, Some(0x80000001)),
        ("cnf-widen-smallest-normal", F32, F64, Some(0x00800000)),
        ("cnf-widen-max-finite", F32, F64, Some(0x7f7fffff)),
        ("cnf-widen-negative-zero", F32, F64, Some(0x80000000)),
        ("cnf-widen-qnan-clears", F32, F64, Some(0x7fc00000)),
        ("cnf-widen-unset-clears", F32, F64, None),
        ("cnf-narrow-single-midpoint", F64, F32, Some(0x3ff0000010000000)),
        ("cnf-narrow-below-midpoint", F64, F32, Some(0x3ff000000fffffff)),
        ("cnf-narrow-above-midpoint", F64, F32, Some(0x3ff0000010000001)),
        ("cnf-narrow-second-midpoint", F64, F32, Some(0x3ff0000030000000)),
        ("cnf-narrow-negative-midpoint", F64, F32, Some(0xbff0000010000000)),
        ("cnf-narrow-min-subnormal-midpoint", F64, F32, Some(0x3690000000000000)),
        ("cnf-narrow-min-subnormal", F64, F32, Some(0x36a0000000000000)),
        ("cnf-narrow-min-normal", F64, F32, Some(0x3810000000000000)),
        ("cnf-narrow-underflow", F64, F32, Some(0x0010000000000000)),
        ("cnf-narrow-overflows-to-inf", F64, F32, Some(0x7fefffffffffffff)),
        ("cnf-narrow-overflows-to-negative-inf", F64, F32, Some(0xffefffffffffffff)),
        ("cnf-narrow-negative-zero", F64, F32, Some(0x8000000000000000)),
        ("cnf-narrow-snan-clears", F64, F32, Some(0x7ff0000000000001)),
        ("cnf-same-width-single", F32, F32, Some(0x3f800001)),
        ("cnf-same-width-inf", F32, F32, Some(0x7f800000)),
        ("cnf-same-width-negative-inf", F64, F64, Some(0xfff0000000000000)),
        ("cnf-same-width-unset-clears", F64, F64, None),
    ];
    let mut result = Vec::new();
    for &(name, src, dst, raw) in cases {
        let mut program = Vec::new();
        if let Some(raw) = raw {
            program.push(float_put(src, Reg1, raw));
        }
        let sentinel = if dst == F32 { 0x3f000000 } else { 0x3fe0000000000000 };
        program.push(float_put(dst, Reg2, sentinel));
        if raw.is_none() || src == dst || name.contains("nan") {
            // These paths set st0=true even if it was previously false.
            program.push(Instr::Cmp(CmpOp::StInv));
        }
        program.push(Instr::Move(MoveOp::CnvF(src, Reg1, dst, Reg2)));
        result.push(report_float_program(name, program, false));
    }
    result.push(report_float_program("cnf-continues-to-add", vec![
        float_put(F32, Reg1, 0x3dcccccd),
        Instr::Move(MoveOp::CnvF(F32, Reg1, F64, Reg2)),
        float_put(F64, Reg1, 0x3ff0000000000000),
        Instr::Arithmetic(ArithmeticOp::AddF(RoundingFlag::TowardsNearest, F64, Reg1, Reg2)),
    ], false));
    result
}

fn float_to_int_cases() -> Vec<serde_json::Value> {
    use Reg32::{Reg1, Reg2};
    use RegA::{A8, A16, A32, A64};
    use RegF::{F32, F64};
    let cases = [
        ("cfa-f32-a8-exact-outside-target", F32, A8, Some(256.0f32.to_bits() as u64), false),
        ("cfa-f32-a8-negative-outside-target", F32, A8, Some((-129.0f32).to_bits() as u64), false),
        ("cfa-f32-a8-fraction", F32, A8, Some(3.75f32.to_bits() as u64), false),
        ("cfa-f32-a8-negative-fraction", F32, A8, Some((-1.875f32).to_bits() as u64), false),
        ("cfa-f32-a16-exact", F32, A16, Some(300.0f32.to_bits() as u64), true),
        ("cfa-f32-a16-negative-exact", F32, A16, Some((-300.0f32).to_bits() as u64), false),
        ("cfa-f32-a32-fraction", F32, A32, Some(65536.5f32.to_bits() as u64), false),
        ("cfa-f32-a32-exact-outside-target", F32, A32, Some(4294967296.0f32.to_bits() as u64), false),
        ("cfa-f32-a64-exact", F32, A64, Some(4294967296.0f32.to_bits() as u64), true),
        ("cfa-f32-a64-max-finite", F32, A64, Some(0x7f7fffff), false),
        ("cfa-f32-a64-negative-smallest-subnormal", F32, A64, Some(0x80000001), false),
        ("cfa-f32-a8-qnan-clears", F32, A8, Some(0x7fc00000), true),
        ("cfa-f32-a16-negative-zero", F32, A16, Some(0x80000000), true),
        ("cfa-f32-a32-infinity", F32, A32, Some(0x7f800000), false),
        ("cfa-f32-a64-negative-infinity", F32, A64, Some(0xff800000), false),
        ("cfa-f64-a8-exact", F64, A8, Some(255.0f64.to_bits()), false),
        ("cfa-f64-a8-negative-exact", F64, A8, Some((-129.0f64).to_bits()), true),
        ("cfa-f64-a8-unset-clears", F64, A8, None, true),
        ("cfa-f64-a16-exact-outside-target", F64, A16, Some(65537.0f64.to_bits()), false),
        ("cfa-f64-a16-negative-half", F64, A16, Some((-0.5f64).to_bits()), false),
        ("cfa-f64-a32-snan-clears", F64, A32, Some(0x7ff0000000000001), true),
        ("cfa-f64-a32-negative-fraction", F64, A32, Some((-65536.5f64).to_bits()), false),
        ("cfa-f64-a64-exact-over-signed64", F64, A64, Some(0x43e0000000000000), false),
        ("cfa-f64-a64-exact-over-unsigned64", F64, A64, Some(0x43f0000000000000), true),
        ("cfa-f64-a64-last-finite-before-i256-max", F64, A64, Some(0x4fdfffffffffffff), false),
        ("cfa-f64-a64-positive-i256-overflow", F64, A64, Some(0x4fe0000000000000), false),
        ("cfa-f64-a64-exact-i256-min", F64, A64, Some(0xcfe0000000000000), false),
        ("cfa-f64-a64-negative-i256-overflow", F64, A64, Some(0xcfe0000000000001), false),
        ("cfa-f64-a64-positive-inf", F64, A64, Some(0x7ff0000000000000), false),
        ("cfa-f64-a64-negative-inf", F64, A64, Some(0xfff0000000000000), false),
        ("cfa-f64-a64-max-finite", F64, A64, Some(0x7fefffffffffffff), false),
        ("cfa-f64-a64-smallest-subnormal", F64, A64, Some(1), false),
        ("cfa-f64-a64-negative-zero", F64, A64, Some(0x8000000000000000), true),
        ("cfa-f64-a64-continues-after-inexact", F64, A64, Some(0.25f64.to_bits()), false),
    ];
    cases.into_iter().map(|(name, src, dst, raw, invert_before)| {
        let sentinel = match dst {
            A8 => MaybeNumber::from(42u8),
            A16 => MaybeNumber::from(42u16),
            A32 => MaybeNumber::from(42u32),
            A64 => MaybeNumber::from(42u64),
            _ => unreachable!(),
        };
        let mut program = vec![Instr::Put(PutOp::PutA(dst, Reg2, sentinel.into()))];
        if let Some(raw) = raw {
            program.push(float_put(src, Reg1, raw));
        }
        if invert_before {
            program.push(Instr::Cmp(CmpOp::StInv));
        }
        program.push(Instr::Move(MoveOp::CnvFA(src, Reg1, dst, Reg2)));
        if name == "cfa-f64-a64-continues-after-inexact" {
            program.push(Instr::Cmp(CmpOp::StInv));
        }
        // Capture both source F and overwritten destination A from this run.
        program.push(Instr::ControlFlow(ControlFlowOp::Ret));
        let lib = Lib::assemble(&program).unwrap();
        let id = lib.id();
        let mut vm: Vm = Vm::new();
        let ok = vm.exec(LibSite::with(0, id), |want| (want == id).then_some(&lib), &());
        let code: &[u8] = lib.code.as_ref();
        let data: &[u8] = lib.data.as_ref();
        let out = |kind| (*vm.registers.get_n(kind, Reg1)).as_ref().map(|n| n.as_ref().to_vec());
        let out_a = |kind| (*vm.registers.get_n(kind, Reg2)).as_ref().map(|n| n.as_ref().to_vec());
        json!({
            "name": name, "isa": lib.isae.to_string(), "code": code, "data": data, "ok": ok,
            "f32_1": out(F32), "f64_1": out(F64),
            "a8_2": vm.registers.a8(Reg2), "a16_2": vm.registers.a16(Reg2),
            "a32_2": out_a(A32), "a64_2": out_a(A64),
        })
    }).collect()
}

fn main() {
    // Translations of original vm.rs routine cases, plus ordinary instruction
    // sequences on fixed numeric register values.
    let cases: &[(&str, &[u8], &[u8])] = &[
        ("routine-fail", &[4, 4, 0, 0, 7], &[]),
        ("routine-ret", &[4, 4, 0, 7, 7], &[]),
        ("routine-eof-return", &[4, 4, 0, 7, 1], &[]),
        ("put-move-narrow", &[11, 9, 0, 0, 16, 8, 34, 17, 17, 24, 7], &[0x34, 0x12]),
        ("put-signed-comparison", &[11, 8, 0, 0, 11, 16, 1, 0, 24, 13, 2, 7], &[0xff, 1]),
        ("put-unsigned-comparison", &[11, 8, 0, 0, 11, 16, 1, 0, 24, 9, 2, 7], &[0xff, 1]),
        ("unsigned-add-checked-overflow", &[11, 8, 0, 0, 11, 16, 1, 0, 32, 8, 2, 7], &[255, 1]),
        ("unsigned-add-wrap", &[11, 8, 0, 0, 11, 16, 1, 0, 32, 12, 2, 7], &[255, 1]),
        ("unsigned-sub-wrap-underflow", &[11, 8, 0, 0, 11, 16, 1, 0, 33, 12, 2, 7], &[1, 2]),
        ("unsigned-mul-wrap", &[11, 8, 0, 0, 11, 16, 1, 0, 34, 12, 2, 7], &[128, 3]),
        ("unsigned-div", &[11, 8, 0, 0, 11, 16, 1, 0, 35, 8, 2, 7], &[255, 2]),
        ("unsigned-div-zero", &[11, 8, 0, 0, 11, 16, 1, 0, 35, 8, 2, 7], &[255, 0]),
        ("signed-add-negative", &[11, 8, 0, 0, 11, 16, 1, 0, 32, 10, 2, 7], &[255, 2]),
        ("signed-add-wrap", &[11, 8, 0, 0, 11, 16, 1, 0, 32, 10, 2, 7], &[127, 1]),
        ("signed-sub-negative", &[11, 8, 0, 0, 11, 16, 1, 0, 33, 10, 2, 7], &[1, 2]),
        ("signed-mul-negative", &[11, 8, 0, 0, 11, 16, 1, 0, 34, 10, 2, 7], &[253, 2]),
        ("signed-div-euclidean", &[11, 8, 0, 0, 11, 16, 1, 0, 35, 10, 2, 7], &[249, 2]),
        ("signed-div-register-overflow", &[11, 8, 0, 0, 11, 16, 1, 0, 35, 10, 2, 7], &[128, 255]),
        ("step-up", &[11, 24, 0, 0, 36, 24, 2, 7], &[10]),
        ("step-down", &[11, 24, 0, 0, 36, 24, 254, 7], &[10]),
        ("step-overflow", &[11, 24, 0, 0, 36, 24, 1, 7], &[255]),
        ("step-underflow", &[11, 24, 0, 0, 36, 24, 255, 7], &[0]),
        ("neg-unsigned", &[11, 24, 0, 0, 37, 48, 7], &[10]),
        ("abs-unsigned", &[11, 24, 0, 0, 38, 48, 7], &[255]),
        ("abs-unset", &[38, 48, 7], &[]),
        ("rem-unsigned", &[11, 8, 0, 0, 11, 16, 1, 0, 39, 8, 16, 7], &[10, 3]),
        ("rem-zero", &[11, 8, 0, 0, 11, 16, 1, 0, 39, 8, 16, 7], &[10, 0]),
        ("rem-negative-conversion", &[11, 8, 0, 0, 11, 16, 1, 0, 39, 8, 16, 7], &[248, 3]),
        ("rem-mixed-width", &[11, 8, 0, 0, 11, 17, 1, 0, 39, 8, 17, 7], &[25, 4, 0]),
        ("bitwise-and", &[11, 8, 0, 0, 11, 16, 1, 0, 40, 16, 50, 7], &[0xf3, 0x5a]),
        ("bitwise-or", &[11, 8, 0, 0, 11, 16, 1, 0, 41, 16, 50, 7], &[0xf3, 0x5a]),
        ("bitwise-xor", &[11, 8, 0, 0, 11, 16, 1, 0, 42, 16, 50, 7], &[0xf3, 0x5a]),
        ("bitwise-not", &[11, 24, 0, 0, 43, 48, 7], &[0x0f]),
        ("bitwise-reverse-a8", &[11, 24, 0, 0, 46, 24, 7], &[192]),
        ("bitwise-missing-clears", &[11, 8, 0, 0, 11, 24, 1, 0, 40, 16, 50, 7], &[0xf3, 0x5a]),
        ("shift-left", &[11, 8, 0, 0, 11, 24, 1, 0, 44, 4, 24, 7], &[2, 6]),
        ("shift-right-unsigned", &[11, 8, 0, 0, 11, 24, 1, 0, 44, 5, 24, 7], &[2, 0x83]),
        ("shift-right-signed", &[11, 8, 0, 0, 11, 24, 1, 0, 44, 69, 24, 7], &[2, 0x83]),
        ("rotate-left", &[11, 8, 0, 0, 11, 24, 1, 0, 45, 4, 24, 7], &[2, 0x81]),
        ("rotate-right", &[11, 8, 0, 0, 11, 24, 1, 0, 45, 5, 24, 7], &[2, 0x81]),
        ("rotate-right-width", &[11, 8, 0, 0, 11, 24, 1, 0, 45, 5, 24, 7], &[8, 0x81]),
        ("bytes-put-and-len", &[48, 0, 0, 0, 3, 0, 52, 0, 24, 7], b"aba"),
        ("bytes-empty-is-not-absent", &[48, 0, 0, 0, 0, 0, 52, 0, 24, 7], b""),
        ("bytes-short-read-retains-value", &[48, 0, 0, 0, 3, 0, 52, 0, 24, 7], b"a"),
        ("bytes-count", &[11, 8, 0, 0, 48, 0, 0, 0, 3, 0, 53, 0, 33, 7], b"aba"),
        ("bytes-find-overlapping", &[48, 0, 0, 0, 3, 0, 48, 1, 0, 0, 2, 0, 56, 16, 7], b"aaa"),
        ("bytes-move-then-len", &[48, 0, 0, 0, 3, 0, 49, 16, 52, 1, 24, 7], b"aba"),
        ("bytes-eq-two-unset", &[31, 54, 16, 7], b""),
        ("bytes-reverse", &[48, 0, 0, 0, 3, 0, 63, 16, 7], b"abc"),
        ("bytes-swap", &[48, 0, 0, 0, 2, 0, 48, 1, 2, 0, 1, 0, 50, 16, 7], b"abc"),
        ("bytes-fill-extends", &[11, 9, 0, 0, 11, 17, 2, 0, 11, 24, 4, 0, 51, 0, 65, 12, 7], &[1, 0, 3, 0, 0x79]),
        ("digest-ripemd", &[48, 0, 0, 0, 3, 0, 128, 16, 7], b"abc"),
        ("digest-sha256", &[48, 0, 0, 0, 3, 0, 129, 16, 7], b"abc"),
        ("digest-sha512", &[48, 0, 0, 0, 3, 0, 130, 16, 7], b"abc"),
        ("digest-empty-value", &[48, 0, 0, 0, 0, 0, 129, 16, 7], b""),
        ("digest-unset-value", &[129, 16, 7], b""),
        ("digest-blake3-not-dispatched", &[48, 0, 0, 0, 3, 0, 132, 16, 7], b"abc"),
    ];
    let mut result: Vec<_> = cases
        .iter()
        .map(|(name, code, data)| (*name, Lib::with("ALU", code.to_vec(), data.to_vec(), Default::default()).unwrap()))
        .chain(byte_cases().into_iter().chain(secp256k1_cases()).map(|(name, code)| {
            let mut code = code;
            code.push(Instr::ControlFlow(ControlFlowOp::Ret));
            (name, Lib::assemble(&code).unwrap())
        }))
        .map(|(name, lib)| {
            let id = lib.id();
            let mut vm: Vm = Vm::new();
            let ok = vm.exec(LibSite::with(0, id), |want| (want == id).then_some(&lib), &());
            let code: &[u8] = lib.code.as_ref();
            let data: &[u8] = lib.data.as_ref();
            json!({
                "name": name, "code": code, "data": data, "isa": lib.isae.to_string(),
                "ok": ok, "a8_2": vm.registers.a8(Reg32::Reg2), "a8_3": vm.registers.a8(Reg32::Reg3),
                "a16_2": vm.registers.a16(Reg32::Reg2), "a16_0": vm.registers.a16(Reg32::Reg0),
                "a16_1": vm.registers.a16(Reg32::Reg1),
                "s0": vm.registers.s16(0u8).map(|s| s.to_vec()),
                "s1": vm.registers.s16(1u8).map(|s| s.to_vec()),
                "r160_1": (*vm.registers.get_n(RegR::R160, Reg32::Reg1)).as_ref().map(|n| n.as_ref().to_vec()),
                "r256_1": (*vm.registers.get_n(RegR::R256, Reg32::Reg1)).as_ref().map(|n| n.as_ref().to_vec()),
                "r512_1": (*vm.registers.get_n(RegR::R512, Reg32::Reg1)).as_ref().map(|n| n.as_ref().to_vec()),
                "r512_2": (*vm.registers.get_n(RegR::R512, Reg32::Reg2)).as_ref().map(|n| n.as_ref().to_vec()),
                "r512_7": (*vm.registers.get_n(RegR::R512, Reg32::Reg7)).as_ref().map(|n| n.as_ref().to_vec()),
                "r512_31": (*vm.registers.get_n(RegR::R512, Reg32::Reg31)).as_ref().map(|n| n.as_ref().to_vec()),
            })
        })
        .collect();
    result.extend(seeded_float_cases());
    result.extend(float_bytecode_cases());
    result.extend(compare_move_sign_cases());
    result.extend(float_convert_cases());
    result.extend(float_to_int_cases());
    let out = serde_json::to_string_pretty(&result).unwrap();
    println!("{out}");
}
