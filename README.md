# SAT20 RGB11 Go Engine

`github.com/sat20-labs/rgb11` 是供 SAT20 Wallet SDK 集成的独立 Go 实现，当前库协议目标为 RGB 0.11.2-rc.2。

> 本仓库是对冻结 RGB Rust 基线的独立 Go 重实现，不是 RGB 上游官方 Go SDK，也不是 Rust FFI wrapper。

## 协议版本

- SAT20 协议名：`rgb11`；
- 协议目标：精确 RGB `0.11.2-rc.2`；
- 共识、operations、invoicing、schema、PSBT/API 冻结基线：`0.11.2-rc.2`；
- 当前协议 oracle：`reference/rust/Cargo.lock` 锁定的官方 rc.2 发布 crates；
- 当前外部钱包对端为官方 `rgb-cmd 0.11.2-rc.2`，先在 Regtest 验收，按需抽样 Testnet4。 [互操作测试指引](./OFFICIAL_INTEROP.md#当前钱包互操作基线)
- 历史钱包互操作 oracle：`RGB-Tools/rgb-lib 0.3.0-beta.7`，不作为本轮 rc.2 链上验证；
- Strict Encoding / Strict Types / ASCII armor：`1.0.6`；
- RGB `0.12` 不属于 `rgb11` 的兼容升级，未来必须使用独立 `rgb12` 协议空间。

本轮对齐的是独立 Go 库。全仓 Go、官方向量和离线互操作的验证范围见 [`RC2_ALIGNMENT.md`](./RC2_ALIGNMENT.md)。

## 冻结的上游 Rust 源码

| 领域 | 版本 | 精确源码 |
| --- | --- | --- |
| Consensus、operation ID、seal、commitment | `rgb-consensus 0.11.2-rc.2` | [`rgb-protocol/rgb-consensus@f5a353e8`](https://github.com/rgb-protocol/rgb-consensus/commit/f5a353e84719f0a8c076d0e7a6152222f1feb4e1) |
| Operations、consignment、invoicing | `rgb-ops` / `rgb-invoicing 0.11.2-rc.2` | [`rgb-protocol/rgb-ops@a15396db`](https://github.com/rgb-protocol/rgb-ops/commit/a15396db9dee9ed097b770c0b42a2450cbe578c0) |
| PSBT utilities / API | `rgb-psbt-utils 0.11.2-rc.2` | [`rgb-protocol/rgb-api@b36b4e96`](https://github.com/rgb-protocol/rgb-api/commit/b36b4e9618b5f7f9c491b763a44af2c790c47ce8) |
| NIA、IFA、CFA、UDA、BFA、PFA 标准定义 | `rgb-schemas 0.11.2-rc.2` | [`rgb-protocol/rgb-schemas@9ae0f35a`](https://github.com/rgb-protocol/rgb-schemas/commit/9ae0f35aee3b572ae47320e7d0300c2719749c74) |
| Strict Encoding | `1.0.6` | [`rgb-protocol/rgb-strict-encoding@b8cd17ff`](https://github.com/rgb-protocol/rgb-strict-encoding/commit/b8cd17ff56db3f3969ea1de2424b4447938924d5) |
| Strict Types | `1.0.6` | [`rgb-protocol/rgb-strict-types@7ad2a6c3`](https://github.com/rgb-protocol/rgb-strict-types/commit/7ad2a6c3a453920af2c1283864c3159f657c4588) |

历史钱包互操作参考：

- [`RGB-Tools/rgb-lib 0.3.0-beta.7@538f2aba`](https://github.com/RGB-Tools/rgb-lib/commit/538f2abaa67d7ce96be32d94092e8f1b9e3ea38e)；
- [`RGB-WG/rgb v0.11.1-alpha.3@a9bba35c`](https://github.com/RGB-WG/rgb/commit/a9bba35ceed7e0c4bc4e477f663ab022d7b0a23e)，仅用于 CLI 命令面和派生路径人工核对，不能替代正式版 parser。

`rgb-lib 0.3.0-beta.7` 依赖 `rc.11` crates，仅保留为历史钱包互操作证据。当前协议门禁使用
本仓库锁定的 `0.11.2-rc.2` Rust oracle。支持官方 V0 到 V1 的转换，旧 IFA 仍会被当前 Schema 校验拒绝。

精确版本、commit、crate SHA256、翻译映射和主动差异记录在 [`UPSTREAM_MANIFEST.json`](./UPSTREAM_MANIFEST.json)。当前门禁见 [`RC2_ALIGNMENT.md`](./RC2_ALIGNMENT.md)，历史外部钱包实测见 [`OFFICIAL_INTEROP.md`](./OFFICIAL_INTEROP.md)。

## SDK 与生产验收

- 官方将 IFA、PFA、BFA 标为 `Not production-ready`，BFA 源码另有明确生产不安全警告。
- 未完成本轮真实 Signet / USDT / EVM bridge 收发；BFA 历史回归使用官方生成的模拟证据。
- 只为钱包收发理解和验证历史，不增加 BFA 发行或 mint / burn 业务入口。
- SPV 格式支持不替代独立 Bitcoin resolver；外部 anchor 证据必须独立确认，不能由“已解析”推导“已验证”。

## 实现原则

- 共识结构、严格编码、ID、Seal、Anchor、Consignment 和 PSBT 字段以冻结的官方 Rust 实现为准；
- Go 运行时不依赖 Rust、SQLite、Wallet SDK 或 Indexer；
- Wallet SDK、Indexer、DKVS 和 PWA 通过 adapter 接入；
- `rgb:` asset ID 进入 SAT20 `AssetName.Ticker` 时只去掉固定前缀，不做额外编码；
- wallet head 只保存恢复状态所需的 wallet、seq、state hash 和 snapshot/operation id，由钱包自己的 DKVS `/personal` 记录签名并按有效序号选择最新记录，不引入 predecessor hash 或 `/system` checkpoint key；
- 未通过 Rust differential suite、官方 parser round-trip 和既有钱包互操作门禁的代码不得标记为 production-ready。

## 当前载体边界

- 接收、导入和验证路径支持 Opret 与 Tapret commitment；
- Tapret carrier 直接使用当前普通 P2TR/BIP86 子账户的 internal key；carrier binding 保存该普通收款/找零地址所用的同一个 derivation index，并按该 index 验证和签名；
- 新建转移优先使用 Opret，不另建 RGB 专用派生路径。

## 首版发行边界

- 发行入口只开放官方 NIA、IFA、UDA；
- CFA 仍可按官方 schema 导入和验证，但首版 SDK/PWA 不提供 CFA 发行入口。

运行基础测试：

```bash
go test ./...
node reference/check_vectors.mjs
node reference/check_interop.mjs
```
