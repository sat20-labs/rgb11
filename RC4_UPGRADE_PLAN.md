# RGB 0.11.2-rc.4 升级核对

本轮从 Go 基线 `702ebca66db7dca6c9cdb1711d2d261d8b8052f4`（rc.3）升级到官方 `0.11.2-rc.4`，范围为独立库及其参考工具。机器可读版本见 [上游清单](UPSTREAM_MANIFEST.json)。旧版本失败样本和新版验收结果分列。

## 官方发布集

按 [升级规范](VERSION_UPGRADE.md) 对照了 [rgb-ops](https://github.com/rgb-protocol/rgb-ops/compare/0.11.2-rc.3...0.11.2-rc.4)、[rgb-schemas](https://github.com/rgb-protocol/rgb-schemas/compare/0.11.2-rc.3...0.11.2-rc.4) 和 [rgb-api](https://github.com/rgb-protocol/rgb-api/compare/0.11.2-rc.3...0.11.2-rc.4) 的发布标签。官方发布集混用 rc.4 和 rc.3，详见 [官方说明](https://rgb.info/rgb-protocol-v0-11-2-rc4-rgb-lib-update/)。

逐包下载 crates.io 原件，核对文件 SHA-256 和包内 `.cargo_vcs_info.json`。摘要来自发布索引，`rgb-baid64` 用官方 `rgb-api/Cargo.lock` 交叉核对。最后一行仅用于 SDK 外部钱包验收。

| crate | 版本 | 源码提交 | 发布包 SHA-256 |
| --- | --- | --- | --- |
| rgb-ops | 0.11.2-rc.4 | `58d4e74fb4383c9f926b0e86796e07dbbee7d5b9` | `8005205ad78b98f3aeea2cb7a91c15a00bc4555b2e07ae6f95e8d376584722e4` |
| rgb-invoicing | 0.11.2-rc.4 | `58d4e74fb4383c9f926b0e86796e07dbbee7d5b9` | `8b6a7d2d8cf583e10cb24e1e3f490c37d64dc591637d0e525e3c3dee61eaca6a` |
| rgb-api | 0.11.2-rc.4 | `199a48458a3c5ede1686ba2e71e5e145117e7460` | `e0e6ae0ccc64267c415938d1877221dc114a48bc24fbc279cc76dc458682ec86` |
| rgb-psbt-utils | 0.11.2-rc.4 | `199a48458a3c5ede1686ba2e71e5e145117e7460` | `ce0b25f14d25e22f00be5f2bf1f54619aa6a972d7147b03e844c7f6d3a90d502` |
| rgb-cmd | 0.11.2-rc.4 | `199a48458a3c5ede1686ba2e71e5e145117e7460` | `e1d092f52d15932bcc1a1025d619661540fe0f6d682d3c10667c885fe3dfd560` |
| rgb-schemas | 0.11.2-rc.4 | `97b9a3cc3c52a396ed259743cda145f4048acb89` | `7def7d13a2dfe3853f7eb29f050742900711c29e2b7c7127722b501f0cab8fb5` |
| rgb-consensus | 0.11.2-rc.3 | `af951d80890258cbecaafa15bcd81c7c323fe70d` | `8506cb74da59812395dd70e21eb47800aad0951929ddf3515bb933f009693654` |
| rgb-aluvm | 0.11.2-rc.3 | `6625d7e33737378f401902dea79145df216971ec` | `8ab69dea608b9d81f095d213e9d1f1b9c7b170e2c0b78623679b89484c355a50` |
| rgb-strict-encoding | 1.0.7 | `2aec07194b83250f9aab86d7fa35c241cb3d2da4` | `ed3c8d98c07e3eb070644128d650d3e7600a0f7b4ec126bd32875b58c3a75adf` |
| rgb-strict-encoding-derive | 1.0.7 | `2aec07194b83250f9aab86d7fa35c241cb3d2da4` | `207ee7e9050c7253c736b8c181630db80c8b2f065c49f314330451b995b88a44` |
| rgb-strict-types | 1.0.7 | `5ff5caf07948a12282ba3abc27c5201afd95fb25` | `5edf0b98cbf8da6401715998b3a7ed942b8341aee0dbef89c41d68ace9a51378` |
| rgb-ascii-armor | 1.0.7 | `cd88c9a828e4a7d828fdd8245d07af554b2cd79a` | `8a280fd376f6e9842249313b981c8ade776959a9116a36150f23f100160c0ba3` |
| rgb-baid64 | 1.0.1 | `82711b7fce55d4718520b3624e7a362a3b2dbd3e` | `a9c1c17893a845b991690aa4397d94e27812c5631d1c1eacb6c6e08cae8a211b` |
| rgb-lib | 0.3.0-beta.9 | `be7ce810fa56f4390b49dde83f7a6481821538e8` | `8981f34a99934a671d5b8649e03a5638d2edaca88236f53d2e8bb63b90a502f1` |

官方测试固定到 [rgb-tests df647ab](https://github.com/rgb-protocol/rgb-tests/tree/df647abf97e70eac6cff36c59455a428270a8a0a)，其 9 个子模块提交与表中对应仓库一致。该提交的 `Cargo.lock` SHA-256 为 `3cec3b4d1d83e045f8badc3b8ae6e8f0bda58254fe773435cad1089fb22386e4`。后续提交更改了 consensus 和 ops 的 SPV 行为，复验需按此提交的 gitlink 还原。官方 `rgb-api` 的 `Cargo.lock` SHA-256 为 `5d024be52badc0066450e546aac6d8c93ae5563d2128d3873c7b528bec020653`。

## 升级前复现

在 Go 基线使用 `consignment.DecodeArmor` 直接读取 [rgb-schemas/test](https://github.com/rgb-protocol/rgb-schemas/tree/97b9a3cc3c52a396ed259743cda145f4048acb89/test) 的原始 `*.rgba`，成功时用 `EncodeArmor` 对比全部字节并提取元数据。另依照 `consignment/rc3_ifa_test.go` 的做法从官方 `*.rgb` 的 VCO 封装取出严格编码的正文，交给 `consignment.Decode`，对比 `EncodeFile` 去掉文件头后的正文。两条路径结果相同。官方转账 C、E 用 `Decode` 直接导入。

| 官方样本 | 原件 SHA-256 | 升级前结果（rc.3） |
| --- | --- | --- |
| `test/nia-example.rgba` | `1ab2421c56e0f07f93d4f2382fd9e12c0702a52de96ef06f299465b88fa3af23` | 逐字节一致 |
| `test/cfa-example.rgba` | `6c0c82d8188a45273aeaae14f53c3ab9f45daa9b1ad7c6fc920649e0cc1a11e0` | 逐字节一致 |
| `test/uda-example.rgba` | `c82d80457d0d35a582c4c8473eac8617eb26ecddab19ea5e5396f731926b5791` | 逐字节一致 |
| `test/ifa-example.rgba` | `1d7bd270139f8a68abbc2b75b733c2bc0f51757f38519377d157373964472e0d` | unknown RGB11 standard schema |
| `test/pfa-example.rgba` | `57c29aba4c946f7222a8d38d452a0475410910169cdebb071f80318a3b37b32e` | unknown RGB11 standard schema |
| `test/bfa-example.rgba` | `3c3ae2829b10f584c004c4903186af1defb7a7ed4ec2b9851811416d7dbe3771` | unknown RGB11 standard schema |
| `rgb-tests/tests/fixtures/consignment_C.rgb`（IFA） | `cc5b7eb588a95d95de2eeba0fc3f74fec7d82c4845406373efd15139ffd6477d` | unknown RGB11 standard schema |
| `rgb-tests/tests/fixtures/consignment_E.rgb`（BFA） | `9c93fe30663e995b6c6910a47cc9a0a0bb35c9e3877c982b2bb2bfe99d20033c` | unknown RGB11 standard schema |

## 源码、符号和验收样本

本表列出相对 [rc.3 源码对照](RC3_SOURCE_MAP.md) 的差异。前三行已移植或以相同类型库导出复核，最后一行是上游工具与本地适配的边界。未发生协议变化的部分沿用既有映射。

| Rust 源文件与符号 | Go 对应位置与处理 | 验收依据 |
| --- | --- | --- |
| `rgb-ops/src/stl/{mod,specs,stl}.rs` 的 `TickerChar`、`UnicodeTicker`、`rgb_unicode_ticker_stl`、`rgb_bridge_stl`、`rgb_burn_stl` | 从锁定 Rust 重新导出独立的 RGBUnicodeTicker 和更新后的 RGBBridge，复核 RGBBurn。`strict_types/rc2_registry.go` 的公开函数 `RC2Registry` 沿用原名，只装载 rc.4 的定义。核对 `strict_types/rc2_registry.go`、`encode.go`、`decode.go`、`val.go` 的集合长度及字符编解码。 | 官方 `unicode_ticker_strict_val_roundtrip`、`unicode_ticker_char_bounds`、`unicode_ticker_type_system_bounds`。有值时为 1 至 16 个 Unicode 标量，16 个四字节字符合法，编码空列表或 17 个字符非法。 |
| `rgb-schemas/src/{ifa,pfa}.rs` 的 `ifa_schema`、`pfa_schema`、`IfaWrapper`、`PfaWrapper` | 更新 `schemas/{ifa,pfa,definition}.go` 的 ID 和冻结数据。将旧 `spec` 全局 2000 拆为 name 3001、details 3004、precision 3005、ticker 3011，name 和 precision 必填，details 和 ticker 可省略。调整 `schemas/metadata.go` 的 `ExtractGenesisAssetMetadata` 和 `issuance/issuance.go` 的 `validateSpec`、`setGenesisGlobals`、`setGenesisAssignments` 及 IFA 模板。没有分配的可选组必须省略，不能写入空列表。 | 官方 IFA、PFA 示例、`rgb-tests/tests/issuance.rs::issue_without_ticker`、转账 C 和配套 `txs_C`。用锁定的 Rust 重新生成 IFA 增发与销毁、PFA 签名的正反例。 |
| `rgb-schemas/src/bfa.rs` 的 `bfa_schema`、`BfaWrapper::ticker` | 更新 `schemas/bfa.go`、`StandardDefinition` 和元数据提取。将 ticker 出现次数从一次改为零或一次。 | 官方 BFA 示例、无 ticker 发行样本、转账 E 和 `txs_E`、含模拟桥证据的 BFA 历史及销毁样本。 |
| `rgb-ops/src/indexers/{esplora_blocking,mempool_blocking}.rs`、`rgb-api`、`rgb-invoicing`、`rgb-psbt-utils` | 索引客户端差异限于 Rust 测试。API、CLI、Invoice 和 PSBT 以发布集和依赖锁定为主。 | 核对 CLI 原始 NIA 样本、Invoice 字节与转账验证。保留 Direct 和 invoice 各自的 ACK 语义。 |

## 独立库验收（2026-12-26）

本轮按 [复验命令](reference/README.md) 使用 [rc.4 测试数据](testvectors/rc4/README.md)。`reference/rust-rc4/Cargo.lock` 的 SHA-256 为 `bb3f724780aedaa1dc62937a864ebc1cdc7a5f0beb6295185b4da090f270cdb4`。

- `go test -count=1 ./...` 和 `go test -race -count=1 ./...` 各有 25 个包通过，7 个包没有测试文件。`go vet ./...` 和 `GOOS=js GOARCH=wasm go build ./...` 通过。复验逐一核对了 50 份上游文件的 SHA-256。
- `TestRC4OfficialContracts` 对六类合约做完整往返，旧版 IFA、PFA、BFA 的 ID 必须被拒绝。`TestRC4OfficialTransfers` 读取 A 至 E 五份转账，检查来源交易、合约标识、状态转换数量和验证结果。此前失败的 C、E 已覆盖。
- `TestRC4UnicodeTicker`、`TestRC4OptionalTicker` 和 `TestRC4IFATicker` 覆盖有无 ticker、字符数量、无效 UTF-8 和编码边界。缺省 ticker 在 Go 元数据中表示为空字符串。发行入口仍限 NIA、IFA、UDA。
- 13 个类型库、2 份补表、2 个锚点检查及 6 个 SD2 与锁定的 Rust 输出相符。83 项基础向量中有 9 项 IFA 相关值变化。53 项由 Go 直接对照。52 组完整验证的判定与 Rust 一致，原有正反例的期望判定全部保留。Go 发行的 3 份 IFA 分别省略 ticker、使用 `₮EST` 和 16 个四字节字符，Rust 校验和规范往返通过。
- 只为测试使用模拟桥证据。未测试真实 EVM、USDT、Signet 或生产环境。此次升级不改变 SDK 和聪网的版本字段、Direct 发送、invoice ACK、DKVS 或其他协议。

## 官方工具验收

1. `rgb-ops` 和 `rgb-invoicing` 使用上游工作区的原始测试及锁文件。执行 `cargo test --locked --workspace --lib --features serde,fs,legacy`，共 59 项通过、2 项上游生成任务默认忽略。独立生成的 343 项 AluVM 执行向量与上版相同。
2. [NIA 双向 Regtest](reference/live-regtest/README.md) 的四笔交易在本地 Bitcoin Core 上确认。Rust 钱包核对 200，Go 直接及分阶段验证各通过 2 个见证。Go 发行的另一份合约总量 1,234，Rust 收到 321，找零 913。官方 `rgb-cmd 0.11.2-rc.4` 独立验过两份转账。详见 [公开结果](reference/live-regtest/rc4-evidence.json)。
3. `reference/rgb-lib-wallet` 使用 Rust 1.98 与 `rgb-lib 0.3.0-beta.9`。锁文件 SHA-256 为 `cba3de007f40c3bdbde5e1aab271cfee3afc32b3e4b7e32f50e20a8f20fc751b`。5 份转账（本轮双向 NIA、IFA 增发转让、PFA 签名、BFA 模拟历史）经钱包工具 armor/dearmor 往返逐字节一致。另验证创建、重开，以及 Any 和指定数量的收款发票。
4. `rgb-cmd` 使用上游 `rgb-api` 锁文件编译。发布版的 7 项命令检查通过，调试版和发布版均验证两份链上转账。上游调试版的 `invoice --help` 会触发 clap 重复短选项断言，见 [command.rs](https://github.com/rgb-protocol/rgb-api/blob/199a48458a3c5ede1686ba2e71e5e145117e7460/cli/src/command.rs#L152-L161)。`address_based` 和 `assignment_name` 均使用 `-a`，使用长选项可明确区分。未修改上游 CLI。

### 官方 rgb-tests 原始测试

使用锁定的源码、子模块和 Electrum 配置，单线程执行。未运行整个上游多节点矩阵。

| 测试入口 | 通过 | 失败 | 上游忽略 | 本轮未选 | 范围 |
| --- | ---: | ---: | ---: | ---: | --- |
| `issuance` | 27 | 0 | 1 | 1 | 包括 IFA、PFA、BFA 无 ticker 发行及重开。排除需访问外部主网的 `issue_on_different_layers::case_3`。 |
| `validation` | 84 | 0 | 6 | 0 | 包括 5 组夹具重建核对、Unicode 和 64 MiB 文件边界。 |
| `transfers` | 26 | 0 | 0 | 81 | 选取 IFA、PFA、BFA、多资产、钱包重开和单节点 SPV 相关用例。未选多节点重组等场景。 |

`issuance` 忽略全局状态排序的一项已知问题。`validation` 忽略生成、计时及上游标记的四项已知限制，涉及 LibId、全局状态计数和 Merkle 编码。以上忽略项不计为通过。临时索引的运行方式和双向链上证据见 [Regtest 记录](reference/live-regtest/README.md)。

## 后续单独验收

1. SDK 尚未切换到新库。切换后使用 [钱包参考工具](reference/rgb-lib-wallet/README.md) 单独执行 SDK 双向 Regtest、确认和重启恢复，PWA 重新构建 WASM 并验收。
2. SDK、SatoshiNet、Transcend 和 xap-indexer 的主线 `go.mod` 当前引用 `702ebca66db7`。切换依赖前需核对 SDK 的 `RGB11ProtocolVersion` 和 `RGB11EngineBuildID`，后者参与回执及恢复快照检查。
3. 实测 `dkvs.RGB11NameAsset` 的现有规则可以处理 `₮EST` 和 16 位英文字母，空 ticker、纯中文或纯 emoji 返回 `invalid dkvs key`。调用路径为 SDK `NewContractAssetKey` → DKVS `RGB11NameAsset` → `nativeproof.RGB11AssetName`。聪网命名、注册和恢复的取舍另审。该限制会影响 SDK 对此类资产的接收，核心解析通过不能替代钱包验收。
