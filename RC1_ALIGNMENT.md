# RGB 0.11.2-rc.1 对齐记录

本轮只升级 `rgb11` Go 库，对齐精确发布版本 **0.11.2-rc.1**，不是 rc.2 或最新开发分支。
SDK、PWA、SatoshiNet 和 transcend 的代码、依赖与版本未由本轮变更更新；本轮没有提交或发布。

## 实现范围

- 使用 Consignment V1、12 个冻结官方 TypeLib，以及 NIA / IFA / CFA / UDA / BFA / PFA 的固定官方 SchemaDefinition。只信任白名单定义，不执行导入文件提供的任意规则。
- Strict Encoding / Strict Types / ASCII armor 对齐 1.0.5；Invoice、assignment、transition 和 bundle 使用 rc.1 格式。
- V0 转换遵循官方 `ConsignmentV0::into_v1`，五组转换样本与官方逐字节一致。转换不是验证：旧 IFA 保留旧 schema ID，并按 rc.1 标准定义拒绝，不添加私有兼容规则。旧 NIA / CFA / UDA 的已测资产 ID 保持不变，V1 consignment ID 则重新计算。
- terminal 按官方 `BuilderSeal` 的 variant 与完整 seal 值匹配。builder 复制 assignment 实际的 revealed / concealed 形态，不再仅按相同 secret hash 接受交叉形态。公共 `BuildTransfer` 签名不变；相关 consignment 字节和 ID 按官方规则改变，operation / bundle / contract ID 不因 disclosure 形态改变。
- `ValidateDeterministic` 产生独立快照，`Finalize` 重新取得独立 Bitcoin 与外部 anchor 证据后验证；不接受调用者提供的“验证完成”布尔值。历史验证与当前可花费余额投影分开。
- BFA 外部义务采用 rc.1 的 `MintEvent(operation, amount, afterBlock)`，不是 rc.2 的字段。resolver 必须确认实际 EVM chain ID、bridge、operation、amount 和 after-block 条件；证据缺失、错误或未确认时拒绝完成验证。
- SPV 数据可解码，但当前仍执行独立 Bitcoin resolver 验证，不宣称已实现 SPV 快捷验证。补充类型不替换发布 TypeLib ID；Anchor 上游 LibBuilder 差异保留在 `testvectors/rc1/supplemental/anchor/diagnostic.json`。

## 已执行门禁（2026-11-17）

由办公 Mac 的本地 Codex Luna Max 经 SSH 在 103 的既有工作树执行。最终代码候选基于
`5c094a6efc873f963a17e15d683da9e42a0ca5d4`，工作树未提交；269 个非忽略文件的清单摘要为
`fa39140bdf5b4636c2eefb7997bbb2ed917df685414c3ff7df7800c82e584ac2`。
文档和来源注释在下列门禁通过后更新，没有后续可执行逻辑改动。

| 门禁 | 实际结果 |
| --- | --- |
| terminal 四种形态组合、builder 正负例、Finalize 生命周期及错误证据 | 通过；先前 `nia-valid` 的 `TerminalSealMismatch` 已有失败证据和通过回归 |
| 原 `nia-valid` 官方检查 | Go / expected / 官方均为 valid，strict payload 逐字节一致 |
| `go test -p=1 ./cmd/rgb11-interop-fixture -run '^TestFrozenFullValidationCases$' -count=1` | exit 0 |
| `go test -p=1 ./... -count=1` | exit 0；22 包中 19 包 PASS、3 包无测试文件，测试级 fail / skip 均为 0 |
| `node reference/check_interop.mjs` | 原命令 exit 0；44 案 Go / expected / 官方 outcome 一致；可解析 payload、ID 与 canonical round-trip 检查通过 |
| `node reference/check_vectors.mjs` | exit 0；75 个官方输出、45 个 Go 直接差分向量通过 |

向量 canonical SHA256：
`80aad8e79cc1d6fb887f3761456710af93b2889447205316c519f3e90fb4247e`。

44 案的 rc.1 golden 位于 `testvectors/rc1/validation-cases.json`，同时冻结 payload SHA256 和官方 outcome。
它只在官方互操作全部通过后生成；原 `testvectors/rc11/validation-cases.json` 未改动。
该 44 案覆盖 NIA / IFA / CFA / UDA，不把它表述成 BFA/PFA 全量官方转移互操作。
BFA 另有官方 Rust 构造的模拟 mint→transfer 历史、金额/权限反例和独立 resolver 回归。

最终日志保留在 103 的 `/data1/dev-tmp/rgb11-rc1-final.7rtL3L/`。
interop 的初始汇总包装器误判 stdout/stderr 布局并报错，不能称包装器全绿。
原 node 命令实际退出 0；未重跑，随后只读核对完整 JSON、44 行 stderr 和各案结果。
旧误判保留在 `03-interop.summary.json`，校正记录在 `03-interop.audit.json` 和 `03-interop.final.meta`。

| 原始证据 | SHA256 |
| --- | --- |
| 全仓 Go JSONL | `8c41cb23be4511de937a96e016fa422e12e010d78653c5f5fece2ae247b381f0` |
| interop stdout | `b5809118bc656c42102d69fd958ce61ca21cabfe84b2d1ad73fe258c9a72e59e` |
| interop differential summary | `f36a89fa793cd1c0ebc19df915b6538debac1ba71ee680c7f07e20ec48bb6d26` |
| vectors stdout | `7d73b86fed5cc3710c488391e0ec028adfd2e90e4aec78acf1e686a8f1a9f786` |

## 未验证与生产边界

- 官方 rc.1 的 `rgb-schemas` README 将 **IFA、PFA、BFA** 标为 `Not production-ready`；`src/bfa.rs` 另有明确生产不安全警告。通过本库门禁不改变该上游风险判断。
- 没有完成真实 Signet / USDT / EVM bridge 端到端收发；BFA 链与事件证据为模拟数据，不能替代真实链上验证。
- 没有新增 BFA 发行、mint / burn 钱包业务入口。本轮只为钱包收发正确理解和验证历史；既有 NIA / IFA / UDA 构造入口不代表这些 schema 获得生产安全背书。
- EVM Reject List 位置能够解码，但当前消费策略明确不支持，不能把空 URL 当作“无拒绝列表”。Reject List 仍是钱包策略，不是共识有效性的替代判据。
- `rgb-lib 0.3.0-beta.7`、alpha.3 CLI 和既有 rc.11 双向 regtest 记录只作为历史证据。本轮没有重新完成 rc.1 外部钱包真实双向广播，也没有宣称 SDK/PWA 已接入此工作树。

精确 crate 版本、commit 与校验和见 `UPSTREAM_MANIFEST.json`、`reference/rust/Cargo.lock` 和
`testvectors/rc1/provenance.json`。后续修改应重跑 Go 全仓和两个独立官方门禁，而不是只重录 golden。
