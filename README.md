# SAT20 RGB11 Go Engine

`github.com/sat20-labs/rgb11` 是供 SAT20 Wallet SDK 集成的独立 Go 实现，当前独立库的协议目标为 RGB 0.11.2-rc.4。

> 本仓库是对冻结 RGB Rust 基线的独立 Go 重实现，不是 RGB 上游官方 Go SDK，也不是 Rust FFI wrapper。

## 协议版本

- SAT20 协议名仍为 `rgb11`。Go 核心库对齐 `0.11.2-rc.4`。
- 对齐范围：普通 V1 consignment 的导入与验证，以及 NIA、CFA、UDA、PFA、IFA、BFA 六种固定 Schema 的正式脚本。真实链上双向证据仅覆盖 NIA/Regtest。没有扩展钱包发行或生产支持范围。
- [Rust 锁文件](reference/rust-rc4/Cargo.lock) 按上游组合使用 rc.4 的 Ops、Schemas、Invoicing 和 PSBT，以及 rc.3 的 Consensus 和 AluVM。Strict Encoding、Strict Types 和 ASCII armor 为 `1.0.7`。
- 固定外部工具为官方 `rgb-cmd 0.11.2-rc.4`。当前证据、复验、历史版本和 Testnet4 边界见 [互操作指引](./OFFICIAL_INTEROP.md#当前钱包互操作基线)。
- RGB `0.12` 不属于 `rgb11` 的兼容升级，未来必须使用独立 `rgb12` 协议空间。

本次是独立库的范围化升级，不等于移植全部 Rust 通用验证器、AluVM 指令或任意 Schema，也不是 SDK、PWA 或生产网络已升级。已验收边界和未覆盖项见 [rc.4 差异对照](./RC4_UPGRADE_PLAN.md#源码符号和验收样本) 和 [既有源码映射](./RC3_SOURCE_MAP.md)。

## 冻结的上游 Rust 源码

上游仓库、发布标签、commit 和 crate SHA-256 见 [版本升级核对](./RC4_UPGRADE_PLAN.md#官方发布集) 与 [机器可读清单](./UPSTREAM_MANIFEST.json)。可按 [升级规范](./VERSION_UPGRADE.md) 复核 Go 符号和官方测试来源。

历史钱包互操作参考：

- [`RGB-Tools/rgb-lib 0.3.0-beta.7@538f2aba`](https://github.com/RGB-Tools/rgb-lib/commit/538f2abaa67d7ce96be32d94092e8f1b9e3ea38e)；
- [`RGB-WG/rgb v0.11.1-alpha.3@a9bba35c`](https://github.com/RGB-WG/rgb/commit/a9bba35ceed7e0c4bc4e477f663ab022d7b0a23e)，仅用于 CLI 命令面和派生路径人工核对，不能替代正式版 parser。

`rgb-lib 0.3.0-beta.7` 依赖 `rc.11` crates，只作为历史钱包证据。历史记录见 [rc.2](./RC2_ALIGNMENT.md) 和 [rc.3](./RC3_UPGRADE_PLAN.md)。

## rc.4 变更

- IFA、PFA、BFA 使用新版 Schema ID。旧 ID 直接返回 `schemas.ErrUnknownSchema`，不迁移。NIA、CFA、UDA 定义不变。
- IFA、PFA、BFA 的 ticker 可省略，有值时为 1 至 16 个 Unicode 标量。Go 的 IFA 发行参数传空字符串会省略这个字段，元数据读取时也用空字符串表示缺失。NIA、UDA 发行参数沿用原规则。
- 仅升级独立库。SDK 依赖、聪网命名和钱包收发流程留待单独验收。

## SDK 与生产验收

- 官方将 IFA、PFA、BFA 标为 `Not production-ready`，BFA 源码另有明确生产不安全警告。
- 未完成本轮真实 Signet / USDT / EVM bridge 收发；BFA 历史回归使用官方生成的模拟证据。
- 只为钱包收发理解和验证历史，不增加 BFA 发行或 mint / burn 业务入口。
- 有可信最佳链区块头时，库可通过内嵌 SPV 校验见证；无此能力或证明失效时，按规则回退到独立 Bitcoin resolver。SDK 未接入可信头，不把可读取证明当作已验证。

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
go test -count=1 ./...
go vet ./...
GOOS=js GOARCH=wasm go build ./...
node reference/check_vectors.mjs
node reference/check_interop.mjs
node reference/check_rc4_types.mjs
```

完整复验需同时传入固定的上游测试目录，步骤见 [参考工具](./reference/README.md) 和 [测试数据](./testvectors/rc4/README.md)。
