# RGB rc.3 源码对照表

本页记录独立库 rc.3 的源码对照、固定证据和未对齐项。发布包基线见 [升级方案](RC3_UPGRADE_PLAN.md)，历史快照不可作为本轮发布证明。

## 当前对齐范围：六种固定 Schema 和普通 V1

| 官方源 | Go 调用位置 | 已验收边界 |
| --- | --- | --- |
| `rgb-schemas/src/{nia,cfa,uda,pfa,ifa,bfa}.rs`：Genesis 与 Transition 的 `LibSite` | `schemas/{official_script,validate,transition}.go` | 六种固定 Schema 分别绑定 canonical Schema ID 和脚本 LibID，不以调用方提交的脚本替换；显式无脚本的入口仍走通用结构检查。 |
| `rgb-consensus/src/vm/op_contract.rs`：本次操作的 RGB 指令 | `internal/rgbvm/op_contract.go`、`internal/aluvmexec/vm.go`，共享 `aluvm/vm.go` 的执行路径 | 用已解析状态和元数据，不并跑手写 Schema 规则。BFA 的 PLC 只生成待核声明，外部证据仍由原阶段负责。 |
| 固定发布 Schema、TypeLib 和上游生成器 | `reference/check_rc3_types.mjs`、`testvectors/rc3/`、`consignment/rc3_*_test.go` | 对照官方发布的 6 种 Schema、12 个 TypeLib、补表、Anchor 数据和原始输入。BFA 仍使用模拟跨链凭证。 |

普通 V1 `Validate` 和 `ValidateWithClaims` 按固定 `rgb-ops/src/containers/consignment.rs` 的顺序先本地验证，再取见证、核对声明和投影当前输出。`consignment/{validator,pending_consignment}.go` 共用阶段结果。无效 CFA 普通验证不联网；Prepared、History 的原有取证与报告语义不改。普通同步验证不深拷贝整个凭证，公开 Pending 保留独立快照。

- `rgb-ops/src/containers/file.rs` 与 `rgb-ascii-armor/src/lib.rs` → `consignment/{file,consignment,armor}.go`：标准 CON/TFR 由二进制魔数优先识别，文本字段不会触发 Armor 路由；读入接受省略校验和的官方 Armor，保留实际内容 ID 和已提供校验和的检查，官方写出字节不变。
- `rgb-consensus/src/lib.rs` 的操作 `Ffv`：在 `consignment/{consignment,legacy}.go` 的导入和旧版转换入口拒绝 Genesis 或已披露转移的非零 FFV；不改变外层 V0/V1 版本及通用 U16。
- `rgb-ops/src/contract/builder.rs` 和 `rgb-consensus/src/seals/txout/witness.rs` 的 NullSeal：`issuance/issuance.go`、`operations/builder.go`、`consignment/validator.go` 对齐公开构建和消费的空 outpoint 检查，隐蔽 seal 和 witness 占位不变。固定上游 `null_seal_is_never_closed` 已通过。

当前 `reference/rust-rc3/Cargo.lock` 的 SHA-256 为 `2b3afdee0a7af6105433c9198d42bc11a57e11584556f2e618a5087b569eade6`。下文相异摘要为历史开发快照。

### 冻结验收与保留边界

- 对齐代码与测试输入冻结清单（版本元数据更新前）SHA-256：`3a2361b6bb3121a81d38ff8724a8367862ecee7b369979cd9ac3e1275f1de4ae`。办公 Mac 全仓报告：Go 原生 25 个测试包通过、7 个包无测试文件；WASM、官方类型字节对照和 52 项完整验证差分退出 0，83 项 Rust 基础向量和其中 53 项 Go 直接向量相符。103 同源码真实双向 NIA 报告：新一轮退出 0，132 秒，493 个冻结文件、120 个 Linux 编译输入和 5 个运行器文件匹配。Rust→Go 200 NIA，Go→Rust 321 NIA、Go 找零 913；官方 CLI 两份均有效，4 份链上包含证明由 Core 和独立工具核对。两边 Go 运行输入没有源代码变化；版本清单和文档随后更新。
- 83 个 Rust 基础向量和 53 个 Go 直接向量仍逐字节等于冻结 rc.2 corpus，52 项验证差分也继续沿用历史输入；执行 oracle 为固定 rc.3。343 条独立 VM 对照与六种 Schema 定向样本是独立证据，不计入基础向量数量。
- 官方原始 Rust 的 7 个链上用例单独通过。 Go 的真实 SPV 见证故意不提供该笔完整交易，仍能凭可信链头验证；这不是全节点关闭 txindex 的 Go 端到端验收。Go 的 stale-proof、分支重组拒绝等有本地定向回归；同源码双向 NIA 不等于用 Go 运行全部官方重组、旧证明更新或无 txindex 套件。SDK/PWA 没有验收或切换本库。
- 通用 RGB ISA、AluVM 的剩余指令/寄存器布局、通用 Strict/Armor 组织及错误细分未逐项完全移植。对于上游在普通参数也触发 panic 的已知 VM 路径，Go 返回失败，不计为等价覆盖。任意 Schema 和真实 EVM 跨链不在本次对齐承诺内。
- ASCII 与官方 CON/TFR 文件已验证；无 7 字节文件魔数的原始 strict 载荷仍是既有 Go 自动识别行为，不扩张为官方文件兼容承诺。

## 源码组织对齐：容器与共识验证

对照基线：rgblib `5694b0c`，上游 `rgb-ops 47019e18`、`rgb-consensus af951d80`。下表区分已经进入运行路径的源码对应、语言／适配差异和未对齐项。已提交并验收的 rc.3 协议路径见上文；本节是下一轮源码组织。

| 固定 Rust 文件与符号 | 本轮 Go 对应 | 仍需对齐或保留的差异 |
| --- | --- | --- |
| `rgb-ops/src/containers/file.rs`：`FileContent::load/save` | `consignment/file.go`：`load/save`，公开 `DecodeFile/EncodeFile` 转发 | 旧入口仍接收和返回字节切片，不以 Rust trait 取代 Go 接口；CON/TFR 文件字节和错误不变。 |
| `rgb-ops/src/containers/consignment.rs`：`Consignment<TRANSFER>`、`Consignment::validate_deterministic` | `consignment/consignment.go`：私有 `consignment` 四字段；`pending_consignment.go`：`Container.ValidateDeterministic` | `readConsignment` 从公开 `Container.Value` 当次取值，解码、承诺、校验、历史和资产读路径实际使用。不创建第二份数据或改变公开字段。Rust const 泛型由既有 contract/transfer 类型检查表达。 |
| `rgb-ops/src/containers/util.rs`：`ConsignmentVer::V1` | `consignment/util.go`：`consignmentVer/consignmentV1` | V0 单独定义；共同的 wire 路由仍接受原先两种格式。 |
| `rgb-ops/src/containers/anchors.rs`：`WitnessBundle` 的 `tx/spv_proof/anchor/bundle` | `consignment/anchors.go`：`witnessBundle` 同四字段，`validator.nextBundle` 实际使用 | 字段保留原始 Strict Value；SPV 仍在原验证阶段解码，保留原有解析回退和错误。 |
| `rgb-ops/src/containers/legacy.rs`：`ConsignmentV0/WitnessBundleV0` | `consignment/legacy.go`：`consignmentV0/witnessBundleV0/upgradeV0` | V0 的 schema、types、scripts、terminals 和 pubWitness 独立归属；V0 的承诺与转换规则保持。 |
| `rgb-ops/src/containers/consignment.rs`：`PendingConsignment`、`ValidConsignment` | `consignment/pending_consignment.go`：私有 `pendingConsignment` 绑定容器和共识结果；公开 `PendingValidation` 为原 facade | Go 公共 Pending 仍按最新证据重复验，不复制 Rust 消费式所有权。Go 仍用报告表达完成状态，尚未新增 `ValidConsignment` 类型或导入其存档格式。 |
| `rgb-consensus/src/validation/validator.rs`：`Validator::validate_deterministic/next_bundle/finish` | `consignment/validator.go`：私有 `validator`、`nextBundle/finish`；`consignment.go` 的 Validate 调用同一核心；`projection.go` 读取完成报告 | Validator 不持有 Container 或公开 Pending facade。保留原 Go import 和本地／Prepared／History 取证顺序，不增加 DAG 或 safe-height 行为。 |
| 同一 Rust 文件：`PendingValidation`、`WitnessTask::resolve`、`resolve_all`、`finalize` | `consignment/validator.go`：私有 `pendingValidation`、`witnessTask.resolve`、`resolveAll`；`pending_consignment.go`：适配 `Finalize` | 共识待验结果不持有容器或钱包状态。Go 仍保持前缀部分报告、SPV 回退和原有 claim 顺序；链号与 provider 检查由现有适配负责。保留同一 Go package，使公开适配不必新增跨包接口；源码职责按文件分开。 |
| 同一 Rust 文件：`validate_anchor/validate_transition` | `consignment/commitments.go`：`validateAnchor`；`consignment/validator.go`：`validateTransition` | 共识 Validator 调用 DBC、Seal 与 Schema 层，不复制校验。按已验收边界继续保持。 |
| `rgb-consensus/src/validation/spv.rs`：`SpvProof::validate` | `consensus/validation/spv.go`：`SpvProof.Validate` | 已直接对应；可信链头 resolver 是外部适配，不属于 SPV 证明结构。 |
| `rgb-consensus/src/dbc/tapret/mod.rs`：`TapretRightBranch` 的严格解码 | `consignment/validator.go`：`decodeTapretProof`；Go anchors 层验证有序分支 | 已知阶段差异：Rust 解码即拒无序分支，Go 消费证明时拒绝。这一项不混进只改源码组织的批次。 |
| SAT20 专有：可花输出和 Prepared 输入检查 | `consignment/projection.go`：`currentStateProjection`、`projectCurrentStates`、`verifyPreparedInputOutpoint` | 明确不对应上游普通 V1 共识检查；不改变允许已有历史带 bundle 的 SAT20 路径。 |

对照门禁：冻结官方 CON/TFR、Armor、V0/V1 和原有调用入口保持；`TestRC3OrdinaryValidateRecordedNIAReplay`、`TestRC3OrdinaryValidateIntrinsicScriptBeforeResolver`、`TestRC2FinalizeEvidence`、`TestValidatePreparedHistoryReportSeparatesCurrentInputOwnership` 核对字节、错误类别及取证顺序。同一组验证同时覆盖 V0/V1、普通验证和 SPV。共识层的进一步包拆分仍未完成，不把文件内职责分离当成 Rust 和 Go 包边界完全相同。

## Schema、严格类型和 AluVM

| 固定 Rust 文件与符号 | Go 对应 | 已核对的范围和差异 |
| --- | --- | --- |
| `rgb-schemas/src/nia.rs`：`NIA_SCHEMA_ID/nia_schema/nia_lib` | `schemas/nia.go`：`niaSchemaID/niaDescriptor/scriptForNIA` | 运行时加载官方 SD2 的 Schema、TypeSystem 与实际 Lib；Go 不再手写另一份 Schema。NIA 与 CFA 共用的 Validator Lib 在 NIA 定义。 |
| `rgb-schemas/src/cfa.rs`：`CFA_SCHEMA_ID/cfa_schema` | `schemas/cfa.go`：`cfaSchemaID/cfaDescriptor/scriptForCFA` | 独立 CFA Schema，沿用同一官方 NIA Lib，非重复定义。 |
| `rgb-schemas/src/uda.rs`：`UDA_SCHEMA_ID/uda_schema/uda_lib` | `schemas/uda.go`：`udaSchemaID/udaDescriptor/scriptForUDA` | 相同的 Genesis 及 Transfer 入口；使用 UDA 官方原始 SD2。 |
| `rgb-schemas/src/pfa.rs`：`PFA_SCHEMA_ID/pfa_schema` | `schemas/pfa.go`：`pfaSchemaID/pfaDescriptor/scriptForPFA` | Genesis 和 Transfer 的 Lib 分别固定，不改 issuer key 验证。 |
| `rgb-schemas/src/ifa.rs`：`IFA_SCHEMA_ID/ifa_schema` | `schemas/ifa.go`：`ifaSchemaID/ifaDescriptor/scriptForIFA` | 六种 transition 的已有 validator／None 入口；不把 Rust 钱包 wrapper 计入。 |
| `rgb-schemas/src/bfa.rs`：`BFA_SCHEMA_ID/bfa_schema` | `schemas/bfa.go`：`bfaSchemaID/bfaDescriptor/scriptForBFA` | 固定 transfer/burn/mint 与 None 入口；真实外部桥不计入。 |
| `rgb-consensus/src/validation/logic.rs`：`validate_structure/validate_metadata/validate_global_state/validate_new_state/validate_script` | `schemas/logic.go`：`ValidateGenesis/validateMetadata/validateGlobals/validateAssignments/validateOfficialScript/execOfficialScript`；`schemas/transition.go`：`ValidateTransition` | Go 保持原来的分阶段错误和现有报告；实际 VM 包含 LibSite、A16[0] 和转移 claims。尚未抽成 Rust 的 `StructurallyValid` 状态类型。验收为 52 项官方验证差分及六个 Schema 的定向 Go 回归。 |
| `rgb-strict-types/src/typelib/type_lib.rs`：`TypeLib` | `strict_types/type_lib.go`：`typeLibrary/named/semantic` | Go 保留验证所需索引；官方导出加载留在 `registry.go`、版本绑定在 `rc11_registry.go/rc2_registry.go`。尚不移植 Rust TypeLib 编译器。 |
| `rgb-strict-types/src/typesys/type_sys.rs`、`value/val.rs`、`value/{encode,decode}.rs` | `strict_types/type_sys.go`、`val.go`、`encode.go/decode.go`：Registry 的 Semantic 读写、`Value` 与 strict 编解码 | Go 公开名字保持。类型镜像和通用工具并非 Rust 专用的整个 TypeSystem API。用官方 TypeLib、Schema 导出和文件编码比对。 |
| `rgb-strict-encoding/rust/src/{reader,writer}.rs`：`StreamReader/StreamWriter` | `strict_encoding/reader.go/writer.go`：同名类型和 `ReadRaw/WriteRaw` | 读写 Go 流，固定字节与 confinement 由官方向量核对。 |
| `rgb-aluvm/src/{vm.rs,reg/core_regs.rs,library/lib.rs}`：`Vm/CoreRegs/Lib/LibId/LibSite` | `aluvm/vm.go`、`reg/core_regs.go`、`library/lib.go`：同名类型 | Go 的 VM runner 和能力边界仍与 Rust 泛型不同；协议信任边界不改。 |
| `rgb-aluvm/src/isa/{instr,bytecode,exec}.rs`：指令定义、编解码、执行 | `aluvm/isa/{instr,bytecode,exec}.go`：ControlFlow、Put、Move、Cmp、Arithmetic、Bitwise、Bytes、Digest、Secp256k1 的定义、编解码和执行分栏 | 已移植的家族和同名 Rust 文件对应；Go 仍用结构字段表达 Rust enum variant。固定 Rust VM 向量共 343 项，不等于全部 Rust 指令及数值布局已移植。 |

## 操作、锚点、密封和发票

| 固定 Rust 文件与符号 | 本轮 Go 对应 | 差异与验收 |
| --- | --- | --- |
| `rgb-consensus/src/operation/operations.rs`：`Opout/Inputs/Genesis/Transition` | `operations/operations.go`：`Opout/Inputs/genesis/transition`；`readGenesis/readTransition` 给实际承诺入口使用 | Go 用原始 strict 子树保留规范字节，不做二次编解码。签名不进 OpId，由原有 Schema 验证读；无需变更公开接口。 |
| `rgb-consensus/src/operation/commit.rs`：`OpCommitment/AssignmentCommitment/OpDisclose` | `operations/commit.go`：`CommitGenesis/CommitTransition/commitAssignments/EncodeDisclose/DiscloseHash` | Rust 内部 trait 与 Go 公开报告不同；可逐项追到对应的承诺计算。用官方向量核对 OpId、DiscloseHash 和发起转让。 |
| `rgb-consensus/src/operation/bundle.rs`：`TransitionBundle/KnownTransition` | `operations/bundle.go`：`transitionBundle/knownTransition/CommitBundle` | 保持 inputMap 承诺和 known transition 的 ID 检查；官方差分覆盖错误承诺与无关历史。 |
| `rgb-consensus/src/commit_verify/mpc/{block,tree}.rs`：`MerkleProof/MerkleTree` | `anchors/block.go`：`MPCProof/ConvolveMPC`；`anchors/tree.go`：`MPCTree/Proof/StrictBytes` | Go 树负责构造 MerkleBlock 的 strict 输出；不建第二个落库结构。DBC 的 `OpretScript`、`TapretScript` 仍可由 `opret.go/tapret.go` 定位。 |
| `rgb-consensus/src/seals/txout/blind.rs`：`BlindSeal<Txid>/BlindSeal<TxPtr>` | 均放在 `seals/blind.go`：`BlindSeal/GraphBlindSeal` | 两个 Go 结构表达 Rust 泛型实例；未改变密封、盲化、编码或错误。 |
| `rgb-ops/invoice/src/invoice.rs`：`RgbInvoice`；`parse.rs`：其 `FromStr/Display` | `invoicing/invoice.go`：`Invoice/Encryption`；`parse.go`：`Parse/Invoice.String`；`amount.go`：`Amount` | 保留 Go 公共名字、SAT20 查询与验证适配。用固定官方 invoice 样本及 Go 回归验证，不更改发票格式。 |

## 编码、交易构造和本地适配的归属

| 固定 Rust 文件与符号 | Go 对应 | 差异与验收 |
| --- | --- | --- |
| `rgb-consensus/src/vm/{opcodes,op_contract,isa}.rs`：RGB 指令号、`ContractOp`、`RgbIsa` | `internal/rgbvm/{opcodes,op_contract,isa}.go`：指令号、`contractOp/decodeContractOp`、`OpContext.Step` | 只实现六种已固定 Schema 用到的 opcode；未实现的仍拒绝。以实际 Schema 脚本差分验，不把通用 ISA 算作已移植。 |
| `rgb-ascii-armor/src/lib.rs`：Armor 外壳、长度、校验和 | `ascii_armor/lib.go`：`ASCIIArmorMaxLen`；`consignment/armor.go`、`encode.go`：`ParseArmor/EncodeArmor` | 通用格式与 RGB header／类型绑定分开；保留 writer 字节及可省略校验和的 reader 规则。 |
| `rgb-api/psbt/src/lib.rs`：MPC、Opret、Tapret 和 RGB 专有键前缀／子类型 | `psbt/lib.go`：`ProprietaryKey`、键构造与解析 | 仅本库实现的原始 PSBT 键规则，不把上游钱包 PSBT 操作算作已移植。 |
| `rgb-consensus/src/{operation/commit,commit_verify/merkle,commit_verify/digest}.rs`：ID、Merkle 和域分离摘要 | `consensus/{id,merkle,tagged_hash}.go`：`ContractID/OperationID/MerkleRoot/TaggedHash` | 保留 Go 公开类型及调用，按固定 ID/Merkle vectors 复验。 |
| `rgb-ops/src/contract/`：合同构建与发行 | `issuance/issuance.go`：`Issue/Spec/Allocation`；`operations/builder.go`、`consignment/builder.go` 构建转让 | 仅已有 NIA、IFA、UDA 发行入口，使用官方 Schema 模板。Go 的 SAT20 输入适配，不是完整 Rust wallet builder。 |
| SAT20 本地组成，无上游一一对应文件 | `assetid`、`browser`、`wallet`、`storage`、`sync`、`relay`，以及 `consignment/projection.go`、`history_report.go` | 不把本地资产命名、浏览器适配、钱包存储、同步和当前 UTXO 投影塞进 Rust 共识对应层；不改这些业务边界。 |

## 本轮源码组织验收（2026-12-13）

- 全部源码对照完成后冻结 496 个文件，冻结清单 SHA-256 为 `b9c58c2607dba05af6b06b09987b6394815d9505dc1f0cf2e650ba66c442e496`，跨机器及测试前后核对一致。此段是验收后的记录，不属于受测源文件内容。
- 办公 Mac：Go 全仓 25 个测试包通过，另有 7 个包无测试文件；7 个测试包通过 race 检测。WASM 构建、9 个改动相关包的公开声明核对、83 项 Rust 基础向量与其中 53 项 Go 向量、官方类型与 Schema 字节对照、52 项验证差分全部通过。
- 103：同一候选的 NIA Regtest 双向互操作通过。Rust→Go 路径对应 200 NIA，两个已确认见证分别通过普通和两阶段验证，首个走 SPV；Go→Rust 的 Rust 钱包收到 321 NIA，Go 找零 913。官方 `rgb-cmd 0.11.2-rc.3` 验证两份转让，4 份链上包含证明独立核对通过，专用环境已清理。证据清单 SHA-256：`1e5d80bcadfca9328527fc391b000139dd126d9f3cd5e4a8d1c021f136678871`。
- 范围是已支持的 rc.3 协议核心及明确列出的 Go 适配，不是完整 Rust 库移植，不代表其他资产实链、SDK、PWA 或 STP 已更新或验收。

## 历史开发快照

以下对照表和各阶段状态采集自此前开发过程；其中的 SHA、未完成项和门禁数量不是最新候选的结果。

| 官方源码与符号 | Go 位置 | 当前覆盖与余项 |
| --- | --- | --- |
| strict-encoding 1.0.7: rust/src/reader.rs, StreamReader::read_raw | strict_encoding/reader.go, StreamReader.ReadRaw | 按实际读取增长，预分配不超过 64 KiB；Go 小读使用 ReadFull，并在切片长度不可表示时直接报错。 |
| strict-encoding 1.0.7: rust/src/writer.rs, StreamWriter::write_raw | strict_encoding/writer.go, StreamWriter.WriteRaw | 核心命名已对应；Rust 的 ConfinedWriter 与类型层 trait 仍需要单独映射。SAT20 名称代理只转发同一实现，不兼容任何旧格式。SDK 有 9 个文件直接使用这些旧 Go 构造名称，其中包含账户与 DKVS 编解码。 |
| strict-types 1.0.7: src/value/decode.rs, prealloc_cap / read_len_u64 | strict_types/decode.go, preallocCap / readCollectionLen | 带长度的集合限制预分配并检查目标平台可寻址范围；测试使用官方四组有效 U64 长度数据。还未逐项对齐全部类型与结构。 |
| ascii-armor 1.0.7: src/lib.rs, ASCII_ARMOR_MAX_LEN | ascii_armor/lib.go, ASCIIArmorMaxLen；consignment/armor.go | 调整到 64 MiB，Go 解析/输出共用同一边界；尚未把全部通用 armor 结构从 consignment 移出。 |
| rgb-consensus rc.3: src/validation/spv.rs, SpvProof::validate | consensus/validation/spv.go, SpvProof.Validate | 复算路径、检查位置和根及交易歧义。Go 以有界解析检查 64 字节交易结构，避免为该探针预分配交易列表。正常两交易测试对照官方源。 |
| rgb-consensus rc.3: src/validation/validator.rs, WitnessTask::resolve | consignment/spv.go, resolveBundleWitness | 有可信头时验证内嵌见证，不查整笔交易；过期/无效回退并提示；不支持回退；其他头查询错误原样保留为解析错误。库层注入头，不修改 SDK/PWA；完整 WitnessTask/PendingValidation 两阶段模型仍待移植。 |
| rgb-consensus rc.3: src/validation/validator.rs, validate_anchor / validate_transition；src/validation/commitments.rs | consignment/commitments.go、validator.go | 拆分每 bundle 的承诺和每 transition 的输入；仍使用 Go 原有 typed value 与报表。上游 DBC 错误细分、校验/解析分阶段和顺序仍需核对。 |
| rgb-api rc.3: cli/tests/fixtures | testvectors/rc3, consignment/rc3_transport_test.go | 原始 NIA schema 与 transfer 未重生成，以 SHA256 固定；Go 核对 strict 字节往返，不当作链上通过。 |
| rgb-aluvm rc.3: src/library/lib.rs 与 segs.rs，LibId、LibSite、IsaSeg、LibSeg | aluvm/library/{lib,segs,constants}.go | AluVM 库标识使用一份上游算法，Strict Types 排序和 Consignment ID 共同调用。官方 LibId 显示与解析向量通过。 |
| rgb-aluvm rc.3: src/library/cursor.rs，Cursor 的位序、寻址、数据读取与写入 | aluvm/library/cursor.go | 使用官方正常字节向量核对位段读取与越界，保留段数据截取和重复数据写入规则。数值整形仍在上层待补。 |
| rgb-aluvm rc.3: src/isa/{opcodes,flags,instr,bytecode,exec}.rs 与 src/reg/{core_regs,families}.rs | aluvm/{isa,reg} | 已移植常量、控制流编解码/执行及整数/原始字节寄存器的 Put、部分 Move、整数与原始字节比较。浮点、混合寄存器整形、剩余算术/位运算/哈希/扩展未接入执行。 |
| rgb-aluvm rc.3: src/vm.rs / src/library/lib.rs，Vm::exec / Lib::exec_with_id | aluvm/vm.go | 独立执行器已可跑官方局部控制流场景，包括调用、返回、运行到段尾、复杂度上限；未支持指令直接失败。暂未作为 RGB 共识验证器替换现有 schema 检查。 |

Rust 差分候选由 reference/rust-rc3/Cargo.toml + Cargo.lock 锁定。已有 rc.2 程序继续使用自己的锁文件。独立记录官方原始 CLI 文件、Rust 差分二进制、Linux 链上测试和 CLI 双向操作，任何一项都不能替代其余门槛。

### 中间阶段结果

- Rust 差分入口全部通过锁定构建。Cargo.lock SHA256: 1e2a6b74df0fe35cdf573b230e05691b825b53b426bc7a1c7cb11977e6ce62d8（新增独立 AluVM 向量入口后）。
- rc.3 Rust 重新生成的 83 个向量与冻结的 rc.2 corpus 字节值完全相同。53 个 Go 直接向量仍通过。Canonical SHA256: eba48266800885a6b21db142eed5a8a3be0de9e8739b380899ed205dfae74320。保留历史 corpus，不重写期望值。
- Go 与 rc.3 Rust 完整验证差分 52/52，包含 13 个有效、31 个无效、8 个见证证据错误。Go 全仓一轮 20 个有测试包通过，独立库 js/wasm 编译通过。
- 官方 Linux 链上 Rust harness 已按锁文件与 9 个子模块提交编译。第一次执行在准备 Regtest 时停止：Docker daemon 代理不可达，未进入业务用例。不能把上面的差分结果当作该套件通过。

- 103 的第二次测试准备已解决镜像拉取。诊断证明四个 regtest bitcoind 均达到 103/103 并退出 IBD，但三个 regtest Electrum RPC 未响应；单独先挖块再启动索引器也仍在 electrs_1 就绪检查失败。官方 7 案未进入业务步骤。专用 Compose 测试环境已清理，不涉及节点或 Docker 全局配置。

- 官方 AluVM Rust 原始集合：VM 控制流 6/6、Cursor 6/6。Go 执行子集有对应的正常返回、跨库调用、段尾返回、空栈与复杂度测试。既有 83 个向量和 52 案协议差分保持通过；它们不代表新 Go VM 已覆盖所有指令。

- 新增同版本 Rust 执行向量：6/6 Go 与 Rust 的执行结果、寄存器值一致。官方 Rust 原始 VM/Cursor 单测分别 6/6。当前独立库 Go 回归 23 个包通过，5 个包无测试，js/wasm 编译通过；53 个 Go 直接向量和 52 案协议差分仍通过。

- AluVM 新增有符号和无符号 Add/Sub/Mul/Div 子集。官方 rc.3 的 IntFlags::from_u2 以右移后的掩码读取 Wrap，实际与 Signed 同取第 0 位，尽管编码把 Wrap 写在第 1 位。Go 按官方执行结果保留这个不对称，不自行修上游规则。新增 12 项 Rust/Go 算术向量，累计 18 项均一致。浮点及 STP/NEG/ABS/REM 指令尚未纳入。

- 位运算已移植逻辑组合、取反、倒序、移位和循环移位。字节串已移植 Put/Mov/Swp/Fill/Len/Cnt/Eq/Find/Rev。含符号与无符号右移、非完整数据段、空值与未设置、重叠匹配等，同版本 Rust/Go 执行差分累计 40 案通过。剩余字节操作、哈希、浮点和 RGB 指令仍待对齐，不把子集接入生产共识。
- 103 已拆开用例并试过单 Electrum；环境仍未就绪。只启动一个 Core 时，它挖到 103 且 REST 正常，Electrum 启动和重启后均未返回 103 区块头。故本次六个普通用例和真实重组均未执行；不能只靠缩减实例数量宣布恢复。

- 同版本 Rust/Go 执行差分扩至 46 案。新增 RIPEMD-160、SHA-256、SHA-512，并区分未设置寄存器和空串；RIPEMD 字节按官方反转。rc.3 的 DigestOp 调度范围没有覆盖 Blake3 常量，原始 Rust 对照不执行该操作，Go 没有自行扩张。

下一段 validator 对齐：现有 Go 的 PendingValidation.Finalize 仍重入 ValidateWithClaims、再跑一次本地校验；官方阶段二消费阶段一生成的待核实见证、声明和状态。移植后让同一份不可变阶段产物承接两阶段，不通过跳过校验或伪造默认状态消除重复。对照测试必须覆盖挂起对象隔离、无额外确定性执行、失败不发布、正常和过期见证、历史与 Prepared 的 SAT20 策略分界。

## AluVM 整数辅助运算
- 对齐 `isa/bytecode.rs` 与 `isa/exec.rs` 的 STP、NEG、ABS 和 REM 整数路径。A 寄存器是无符号布局，故 NEG 清空该寄存器并置失败，ABS 保留已有值；REM 按对照结果支持至 128 位和混合寄存器宽度。官方未实现的超宽 REM、STP 的 -128 上游溢出边界、浮点执行均未声明对齐。
- 累计 57 案使用固定 rc.3 Rust VM 的实际输出做逐寄存器差分。尚未接入正式共识路径。

## 两阶段 consignment 验证
- `ValidateDeterministic` 将已检查的 DBC、输入 seal、转换状态和历史分支归属保留在私有快照中；`Finalize` 按 bundle 重新取得可信的链上 witness/SPV 结果，并核对其 txid 与第一阶段一致，再重新获取 BFA claim 和当前输出证据。DBC 和 seal 的输入只读取 txid 已承诺的非隔离见证字段，不把缓存当作最新链上状态。
- 普通、Prepared 和 History 入口不切换到新分阶段路径；沿用原错误分类、SPV 回退和输出筛选。分阶段路径仍要求 consignment 内嵌交易。只含 txid 的分阶段支持、RGB AluVM 的共识接入和真实链测试尚未完成。

- 官方 rc.3 的 V1 `rgb-ops/src/containers/anchors.rs::WitnessBundle` 持有完整的 `Tx`；只有 txid 的条目在 `legacy.rs::WitnessBundleV0`，上游转入 V1 需要解析交易。当前不为 SAT20 增加旧格式恢复路径。私有 `witnessTask` 只需要保存 txid、bundle ID、解析后的 SPV proof 和链时间约束；第二阶段无需再解码第一阶段已经检查的内嵌交易。普通和 Prepared 入口保留各自的证据要求。
- 官方原始 Rust 链上基线：固定 `rgb-protocol/rgb-tests` 提交 `d0b181c8` 的 7 项 SPV 相关用例实际通过（79.59 秒）。测试 Core 32.1 的 `-rpcmaxconnections=32` 只用于隔离测试，electrs 仍是 0.12.1。该结果不等价于 Go↔Rust 链上互操作。

## AluVM 字节串指令
- `aluvm/isa/bytes.go` 对照官方 `isa/bytecode.rs`、`isa/exec.rs` 实现 CON、EXTR，以及 SPLT/INS/DEL 的清空目标、置失败状态、继续执行语义；INJ 缺参数和 JOIN 空右串/缺参数的可执行路径已对照。新增固定 Rust assembler/VM 样本 15 个，累计 72 个；官方原始 Rust 字节操作测试 3/3，Go AluVM race 与 WASM 编译通过。
- 固定 rc.3 的 INJ 普通写入和 JOIN 普通非空右串经 Rust 实跑出现 panic。Go 遇到这些路径终止 VM 并报失败，不返回未定义数据，也不把这两条路径算作行为对齐通过。此阶段仍未接入正式共识。

## AluVM Secp256k1 指令
- 固定上游可选 `secp256k1` feature 的 Gen/Mul/Add/Neg 由既有 btcec 的公开点运算实现，保留寄存器字节序、St0 不变、目标清空和复杂度 1000。Rust 普通协议 oracle 仍用默认 feature；`secp-oracle` 只为指令对照启用。16 个新增 Rust VM 样本，总计 88 个。
- 现有纯 Go 曲线入口不保证恒定时间，非钱包私钥/机密标量计算入口。独立 VM 并未接入生产共识。

## NIA 正常双向 Regtest
- 固定官方 Rust 钱包生成真实转让，Go 用普通入口和两阶段入口校验，两笔 witness 均已确认。首笔通过可信高度 106 区块头校验 SPV，不查询该笔完整交易。官方 Rust 钱包验收收到 200 NIA。
- Go 独立发行 1234 NIA，生成新转让、交易与文件；临时 Core 签名并在高度 109 确认。官方 Rust 钱包验收 321 NIA，Go 找零 913。固定官方 `rgb-cmd 0.11.2-rc.3 validate` 使用真实 Electrum 分别验证原 Rust 和原 Go 转让文件，两条均通过。
- 本项只验收 NIA，不等于其余 Schema、生产共识脚本接入或 SDK/PWA 已验收。未改公开协议或正式节点参数。

## 两种浮点寄存器的算术
- `aluvm/data/float.go` 支持 F32/F64 的 Add/Sub/Mul/Div，以精确有理数运算后按固定上游四种模式舍入一次；覆盖正常值、NaN/Inf、负零、次正规和溢出。128 个由固定 Rust VM 生成并实际对照的预置寄存器案例，累计 216；另一个固定种子抽样 8192 项没有差异，不计入固定向量。
- 尚不支持字节码 PUT/CLR 浮点输入、比较、搬运、NEG/ABS 以及其余浮点宽度；不声明正式共识已启用。

## 发布 Schema 核对
- `node reference/check_rc3_types.mjs` 使用固定 rc.3 Cargo.lock 的默认协议导出，核对 12 个 TypeLib、2 个补表、Anchor 数据及 6 个发布 Schema 的原件和可重生成工件，均逐字节一致。无需改现有 Registry 内容。可选 `secp-oracle` 仅用于 VM 指令差分，不能用于生成发布 Schema：它会新增脚本 ISA 名称，改变 LibId 和 SchemaId。
- NullSeal 是另一个独立的上游对齐项：专指全零 txid 且 vout=0xffffffff，不是金额零值、witness 占位或 concealed seal。官方 builder 和 seal 验证都明确拒绝；Go 主路径尚无等价分类。静态排查未发现 SDK 正常流程生成它，本轮不把它混进 NIA/CFA 接入。

- F32/F64 的 PUTF/CLRF 已与固定原始 Rust 字节码实跑对照。新增 14 个输入、算术、清空、NaN、负零和短立即数组合，累计 230 案。其他浮点宽度仍不执行。
- 同宽 F32/F64 MOV/DUP/SWP、GT/LT/EQ、NEG/ABS 新增 50 个固定 Rust 字节码执行向量，累计 280。Rounded 模式按上游实际位比较执行，不把注释当作相邻 ULP 容差规则。
- F32↔F64 CNF 新增 29 个原版 Rust 用例，累计 309。实际行为是先按十进制格式化，再按目标格式解析；不是二进制 cast。上游跨宽无穷值会 panic，Go 中止且不写入，明确不计为等价覆盖。
- CFA 从 F32/F64 转 A8/A16/A32/A64：新增 34 个原版 Rust 用例，累计 343。先朝零转为有符号 i256，按该精度饱和，再取目标寄存器低位；状态反映前一步转换，不反映最后截断。反向 CAF 未覆盖。
- `reference/live-regtest/run.sh` 的便携入口实际复验通过（130 秒，exit 0），独立于首次结果；两份文件通过原官方 CLI，Core 核验 106–109 高度的四个包含证明，隔离资源清理。
