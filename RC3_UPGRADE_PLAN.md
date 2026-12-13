# RGB 0.11.2-rc.3 升级核对与下游影响

独立库从 `2ea89fd`（rc.2）升级至 rc.3，验收六种固定 Schema 和普通 V1 路径。精确范围与剩余差异见 [源码对照表](RC3_SOURCE_MAP.md)。下列实施步骤保留作复核顺序，不表示未实现的上游通用能力已交付。

## 固定上游

Crate 索引中的以下版本均未撤回。表中 SHA256 是索引记录的预期发布包摘要，不是本次重新下载所有包的报告。

| 仓库 / crate | 标签 | 标签对应提交 | 发布包预期 SHA256 |
| --- | --- | --- | --- |
| rgb-consensus | 0.11.2-rc.3 | af951d80890258cbecaafa15bcd81c7c323fe70d | 8506cb74da59812395dd70e21eb47800aad0951929ddf3515bb933f009693654 |
| rgb-ops | 0.11.2-rc.3 | 47019e182d2203a9adde37a3632a744de8075d84 | d189cd8b1e316256a9d8763bfb1a648cfb058ffbc23d91993b436c6596125a5d |
| rgb-invoicing | 0.11.2-rc.3 | 47019e182d2203a9adde37a3632a744de8075d84 | b9caf7238b7f5437d19bcfaaea387ba15832e9dd1b23a198498dedffff983116 |
| rgb-api | 0.11.2-rc.3 | 228058e8ecb60b708626837518211bb166715701 | fabb3b91c7384d5a39eb61ed1cbc6a31b7bd10c599308e3fc0ed26eafe4e7a3b |
| rgb-cmd | 0.11.2-rc.3 | 228058e8ecb60b708626837518211bb166715701 | 684eb18d0e418de3b9ca1f7fec7809f389a90c8398b1b085d0e20f8cc76ee55c |
| rgb-psbt-utils | 0.11.2-rc.3 | 228058e8ecb60b708626837518211bb166715701 | d54b7451ad3b79cfe94cf832ecdd76fa0b1c8637ed892383224b8b4085945cca |
| rgb-schemas | 0.11.2-rc.3 | e51bc3fffae40410e23111ebc129029b76cb5fd3 | 6b26d63309a67b593b2b52fc0c2b50ea72a7dd382bdb12eea4bf111cd1f84079 |
| rgb-aluvm | 0.11.2-rc.3 | 6625d7e33737378f401902dea79145df216971ec | 8ab69dea608b9d81f095d213e9d1f1b9c7b170e2c0b78623679b89484c355a50 |
| rgb-strict-encoding | 1.0.7 | 2aec07194b83250f9aab86d7fa35c241cb3d2da4 | ed3c8d98c07e3eb070644128d650d3e7600a0f7b4ec126bd32875b58c3a75adf |
| rgb-strict-encoding-derive | 1.0.7 | 2aec07194b83250f9aab86d7fa35c241cb3d2da4 | 207ee7e9050c7253c736b8c181630db80c8b2f065c49f314330451b995b88a44 |
| rgb-strict-types | 1.0.7 | 5ff5caf07948a12282ba3abc27c5201afd95fb25 | 5edf0b98cbf8da6401715998b3a7ed942b8341aee0dbef89c41d68ace9a51378 |
| rgb-ascii-armor | 1.0.7 | cd88c9a828e4a7d828fdd8245d07af554b2cd79a | 8a280fd376f6e9842249313b981c8ade776959a9116a36150f23f100160c0ba3 |

## 实施方案

本轮按 [版本升级规范](./VERSION_UPGRADE.md) 做源码移植，不继续在当前结构上零散补规则。

| 顺序 | 对齐对象 | 现有差异与处理 |
| --- | --- | --- |
| 1 | Strict Encoding、Strict Types、ASCII Armor | 按发布源码建文件与符号映射；先核对整数、长度、顺序、TypeLib 和文件封装。用同版本工具重新导出规范，不拿旧 Go 输出作期望值。 |
| 2 | AluVM、共识数据结构、承诺与 Schema | 按上游依赖顺序对齐指令执行、MPC、DBC、seal、operation、bundle。Schema 仓库两标签间未改实现源码，但仍用官方产物逐字节确认定义、ID 和依赖的 TypeLib。 |
| 3 | 校验流程与 SPV | 官方把 next_bundle、validate_anchor、validate_transition 和见证处理拆开。Go 当前主要由 consignment/validator.go 的 validateMode 串起；应按 Rust 文件和函数拆分，而不只改函数名。SPV 字段在 rc.2 就存在；Go 当前只解码、仍依赖 Bitcoin resolver，本轮应移植 SpvProof、区块头证据和回退规则。用可注入的可信证据测试库层路径；SDK 接入可信链头是后续集成事项。 |
| 4 | 容器、构建、发票、PSBT 钱包操作 | 官方 Consignment/PendingConsignment 与 Go Container/PendingValidation 的所有权和生命周期不同。先做逐符号映射再调整；不能只改名然后保留不同语义。SAT20 的 Prepared、历史报表、浏览器、同步和存储适配与协议实现分离，按实际调用核对是否保留。 |
| 5 | 官方测试与互操作 | 先原样使用官方 CLI 仓库的 nia_transfer.rgb、NonInflatableAsset.rgb、官方 Schema 样例与发布标签内联测试，再补同标签 Rust 生成的差分样本，最后做 rc.3 CLI 双向 Regtest。比对严格字节、ID、Schema/TypeLib、校验结果和错误分类。Go 全仓和旧向量只作回归佐证。 |

## 官方验收基线

- **官方链上测试：** 固定 [rgb-protocol/rgb-tests 的 rc.3 提交](https://github.com/rgb-protocol/rgb-tests/commit/d0b181c8605cf81b7325f29c808ed08e96caa2c3)。除了 Cargo.lock，还必须复原该提交记录的各子模块 Git SHA，因为 Cargo 通过本地路径使用它们。按官方说明在 Linux + Docker Compose 运行原始 Rust 用例，记录结果后用 Go 对照关键场景，包括 SPV、重组、过期证明更新、无 txindex 和 bitcoind。只读文件往返不能替代链上用例。
- **CLI 双向互操作：** 使用表中固定的 rgb-cmd rc.3（二进制 rgb）；与原样官方链上套件分别记录。
- **Rust 钱包互操作：** SDK 原有钱包工具不是官方 CLI。若后续升级该测试工具，可选 [RGB-Tools/rgb-lib 的 rc.3 对齐提交](https://github.com/RGB-Tools/rgb-lib/commit/d6c1b0f61886496eee3c6c591409ef17ca8ab7e5)。单列钱包互操作结果，不将旧版本通过或 PWA 验收计入。

## 提交门槛与当前证据

| 验收项 | 进度 |
| --- | --- |
| 官方固定版本、原始文件、源码映射 | 已固定发布包、Git 提交及 Rust 锁文件。已验证路径和剩余通用移植项分别记在源码对照表。 |
| 官方 Rust 链上基线 | 103 的隔离 Regtest 已通过 7 个 SPV 相关用例，79.59 秒，原始业务断言未改。 |
| 独立 Go 库原生与 WASM | 同源码冻结最终报告见 [源码对照表的冻结验收](RC3_SOURCE_MAP.md#冻结验收与保留边界)；历史 343 案 VM、52 项协议验证差分与临时样本分别记录。 |
| 合约 Schema 定向对照 | UDA 转账、PFA 签名、IFA 增发/转账/销毁、BFA 全额销毁都有固定的 Rust/Go 正反例，可从锁定上游重生成。前三类对照不代替链上见证解析；BFA 用模拟见证和 claim，不代表真实跨链。 |
| AluVM 与共识源码对齐 | NIA、CFA、UDA、PFA、IFA、BFA 六种固定 Schema 已由正式校验执行官方脚本；旧手写规则不再并跑。独立 VM 已对照 343 案，不代表所有指令或任意 Schema 已覆盖。 |
| 与固定官方 CLI 的链上双向互操作 | 使用固定官方 Rust 钱包库的 Rust→Go 已通过：真实 Regtest 200 NIA，前序证明命中，两阶段和普通验证一致。反向由 Go 独立发行和构造，Rust 钱包实际收取 321 NIA，Go 找零 913；并非重编码。官方 `rgb-cmd 0.11.2-rc.3` 已在真实 Electrum 后端验证两份转让文件。此验收只覆盖 NIA/Regtest，其他 Schema 不计入。见 [复验说明](reference/live-regtest/README.md)，重新包装的无凭据运行入口也完成一次全链复验（130 秒，退出 0）。 |
| 独立回归评审和提交 | 提交只涉及本库；两个独立评审和办公 Mac / 103 同源验收证据应在提交前核对。 |

## SDK 和 PWA 的后续改动（本轮只评估）

- **依赖切换：** 办公 Mac 的 SDK（`sdk/go.mod:31`）、satoshinet（`go.mod:25`）和 transcend（`go.mod:34`）目前各自实际选择同一个 rc.2 提交 `d71d2bf3142e`，不能只依赖本地 rgblib checkout 或只改 SDK 就认为独立构建的节点已经切换。indexer 不直接导入 rgb11，无需跟着改依赖。当前独立库相对 SDK 所锁提交没有增加 Go 模块依赖；后续对原解析到的依赖图做差分。
- **SDK 版本与证据：** `sdk/wallet/rgb11/validation_rgb11.go:25–26` 的版本常量会影响 `EngineBuildID`。它既用于验证/恢复/快照的相等检查，也写入现有回执与恢复数据。对齐后应一并确认依赖版本和版本字段，以新建测试数据验收；字段值变化不等同于存储格式变化，也不需要加旧值兼容。SDK resolver 目前没有可信 `GetBlockHeader`，会继续拉完整交易；生成端当前不主动附 SPV。主动接入另行审查链头来源和回退，不在通道或合约新增验证动作。
- **可选 SPV 提速（不属于依赖切换）：** 当前独立库的 `consignment.BlockHeaderResolver` 要求按高度提供最佳链的完整 `wire.BlockHeader`，并据其重新计算区块哈希。Indexer 现有 `GET /v3/bitcoin/block-header/:height` 可返回当前链哈希、Merkle root 和块时间，但未返回 version、bits、nonce，不能直接还原完整区块头。SDK 的 settlement 回退只有高度、哈希和确认数，也不能作为 SPV 证据。若后续接入，先核对同一已选数据源是否已有可信的完整区块头能力，不混合数据源或补零伪造；能力缺失时沿用完整交易路径。以浏览器实际加载的 WASM 哈希及网络记录验收，不把重编译视作已启用 SPV。
- **非 RGB 回归：** SDK 的账户管理索引、恢复包、根账户封装和 DKVS 应用也调用通用 strict codec；保留构造器别名，验收需确认这些消费者的固定字节往返和错误分类。独立库 Armor 大小限制不扩张 STP 或 nativeproof 的限制。
- **PWA：** 现有 WASM 通过 `getVersion().rgb_protocol_version` 将 `RGB11ProtocolVersion` 透传到 `RGBVersion.vue`，并在构建时替换 WASM、运行时、版本与完整性清单。暂无改 UI 或 WASM 接口的证据；用新 SDK 重编，`npm run build` 仍为生产包，regtest 显式用 `npm run build:regtest`。重新验收首次导入、两种 RGB 收发和通道恢复。双向官方 Invoice 验收脚本 `pwa/scripts/verify/rgb-official-invoice{,-out}-e2e.mjs` 尚固定旧 CLI，后续换成经过验证的 rc.3 工件与对应平台哈希，不跳过对照。官方 rc.3 NIA 定义 SHA-256 已与脚本的现有固定值一致，无需改；回执工具哈希只在工件确实变化时更新。
- **不做旧数据迁移、不为旧版本留兼容分支。** 尚未发布，使用新建的测试数据验证新版本的恢复和收发；本轮不处理已有实际数据，不以旧钱包能否打开作为门槛。

独立库本次声明不覆盖全部 Rust 通用核心。SDK、PWA 和现有数据均未修改。

官方资料：[开发指南](https://rgb.info/developing-on-rgb/)、[rgb-consensus 版本差异](https://github.com/rgb-protocol/rgb-consensus/compare/0.11.2-rc.2...0.11.2-rc.3)、[rgb-ops 版本差异](https://github.com/rgb-protocol/rgb-ops/compare/0.11.2-rc.2...0.11.2-rc.3)、[rgb-api 版本差异](https://github.com/rgb-protocol/rgb-api/compare/0.11.2-rc.2...0.11.2-rc.3)。
