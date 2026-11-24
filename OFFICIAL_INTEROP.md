# RGB11 官方互操作与外部验收

当前 Go 库基线为 **0.11.2-rc.2**，本轮命令、离线验证结果和 SDK/PWA 验收边界见
[`RC2_ALIGNMENT.md`](./RC2_ALIGNMENT.md)。上一版 Go 库结果见 [`RC1_ALIGNMENT.md`](./RC1_ALIGNMENT.md)。

## 当前钱包互操作基线

外部收发对端统一使用 RGB Protocol 的 **`rgb-cmd 0.11.2-rc.2`**，二进制名为 `rgb`。
当前冻结源码为 `rgb-protocol/rgb-api` 的 `b36b4e9618b5f7f9c491b763a44af2c790c47ce8`。
先在 **Bitcoin Regtest** 完成 NIA 双向收发，再按需用同一版本在 **Testnet4** 抽样。
升级 SDK 的 RGB 协议版本时，同步核对 CLI 及其锁定依赖。 [官方发布页](https://github.com/rgb-protocol/rgb-api/releases/tag/0.11.2-rc.2)

将工具安装到本轮私有目录，核对实际运行的版本。`cargo install` 默认使用 release 构建。

```sh
RGB_CLI_DIR=$(mktemp -d)
cargo install rgb-cmd --version '=0.11.2-rc.2' --locked --root "$RGB_CLI_DIR"
"$RGB_CLI_DIR/bin/rgb" --version
```

每轮分别记录 CLI 版本和二进制 SHA-256、PWA 实际加载的 SDK/WASM、Schema ID、Bitcoin 网络和索引端点。CLI 使用独立钱包与 `--data-dir`，Regtest 接同一条本地链的 Esplora 或 Electrum，Testnet4 显式指定 `--network testnet4` 和该网索引端点。CLI 编排 RGB 转移并输出 PSBT，由测试钱包的外部签名器签名。

在 `rgb11` 仓库根目录导入并核对 NIA Schema。

```sh
"$RGB_CLI_DIR/bin/rgb" --network regtest --data-dir "$RGB_CLI_DIR/stock" \
  import testvectors/rc2/schemas/nia.rgb
"$RGB_CLI_DIR/bin/rgb" --network regtest --data-dir "$RGB_CLI_DIR/stock" schemata
```

先导入官方 RC2 NIA Schema，确认两端可用的纯 BTC 手续费和承载资产的 UTXO。用标准发票和二进制 consignment 双向交换。每一腿都核对合约、收款方验证、广播、Bitcoin 确认、双方可用余额及找零。PWA 广播前的回执、页面入口和两种发行来源的验收步骤见 [PWA 第三方互操作指引](https://github.com/sat20-labs/sat20wallet/blob/main/pwa/docs/rgb11-third-party-interoperability.md)。Rust/Go 差分和 CLI/Go 文件读取分别记录。完整双向链上结果仍待执行。

当前已实测 CLI 可在 Regtest 导入 NIA Schema 并读取 Go 生成的 V1 合约，也能在 Testnet4 创建钱包和生成 Go 可解析的 witness 发票。`invoice` 请用 `--address-based`、`--assignment-name` 等长参数。普通调试构建会因重复 `-a` 触发参数断言。独立检查 Schema 导入时用 `import` 加 `schemata`，`inspect` 对 Schema 文件的 YAML 输出可能失败。

SDK 的独立双向门禁使用 `rgb-lib-wallet-interop`，由上游 `rgb-lib` 完成发行、签名及收发。当前工具固定为上游提交 `4d87b372df4bb7544e62a8caea837ef833a3c6d5`，依赖 RGB `0.11.2-rc.2`。确定新 RGB 版本时，同步更新工具的上游提交、依赖和锁文件，并在 Regtest 重跑 NIA 双向收发。 [SDK 测试入口和环境](./reference/rgb-lib-wallet/README.md#official-rgb-lib-regtest-wallet-harness)

2026-11-24，`TestRGB11RegtestOfficialBidirectional` 使用该工具在 Bitcoin Core 31.3 Regtest 上完成 NIA 双向收发。Alice 向 SDK 发 50 枚，SDK 向 Bob 发 20 枚，Bitcoin Core 确认高度分别为 209 和 210。重启后 Alice、SDK、Bob 的余额分别为 950、30、20 枚。

## 历史记录

以下记录覆盖此前的 0.11.1、rc.11 和 alpha.3。历史工具与步骤用于复核当时的证据。

### 0.11.1 正式版升级（2026-09-24）

当时协议基线固定为 `rgb-consensus`、`rgb-ops`、`rgb-invoicing`、`rgb-psbt-utils`、
`rgb-schemas` 的 `0.11.1` 正式版，以及 Strict Encoding / Strict Types `1.0.4`。
旧版本的精确来源见本文件记录及 Git 历史。下面 2026-07-19 的
`rgb-lib 0.3.0-beta.7` 双向钱包转账记录仍是 rc.11 历史互操作证据，
不代表已经用正式版 `rgb-lib` 钱包重新广播交易。

逐文件对照 rc.11 和正式版 crate：共识、ID、Strict Encoding 与 consignment 的
Rust 改动为 `serde` 序列化适配；Esplora witness resolver 改为通过一次
`get_tx_info` 获取交易和确认状态；Go 的 Indexer adapter 仍分两次查询，
短暂链状态变化时可能看到不同时间点的证据，钱包刷新流程会重新核对。
正式版 Rust oracle 重新运行 75 组向量与 45 组 Go 差分向量，
canonical SHA256 仍为
`5dbb3cf4bb27a8db4195d047d7c0594b518db18bbf880475f2c21334f8e796bf`。
Go 生成的 regtest Contract、Transfer 与 Invoice 由正式版 Rust parser
解析、重编码并对 Contract 执行官方验证。Go 引擎的新 build ID 为
`rgb11-go-0.11.1+sat20.1`；恢复旧 `rgb11-go-0.11.1-rc.11+sat20.1` 快照后，
新写入统一使用正式版 build ID。

### 当时使用的外部钱包与工具

1. **官方 `RGB-Tools/rgb-lib`**：实际 RGB 钱包互操作端固定为 commit `538f2abaa67d7ce96be32d94092e8f1b9e3ea38e`（`0.3.0-beta.7`，RGB `0.11.1-rc.11`）。`reference/rgb-lib-wallet` 只提供薄 CLI，钱包状态、签名、Esplora 同步、Consignment 验证和余额均由上游库完成。
2. **RGB 官方 `rgb` 命令行钱包**：用于核对官方命令面和钱包派生。manifest 冻结的 `v0.11.1-alpha.3` 使用 RGB alpha.3 crates，不能代替 rc.11 parser 或 rc.11 钱包接收端。
3. **Bitlight Wallet CLI regtest 环境**：作为真实 Bitcoin carrier 端到端环境。RGB 官方集成页明确给出了 Bitlight 本地 regtest、Alice/Bob BDK wallet CLI service，以及 Esplora API `http://localhost:3002`；它提供 Bitcoin 链、签名广播和浏览器二级查证，RGB 钱包语义由上面的官方 `rgb-lib` 承担。
4. MyCitadel、BitMask、Iris 可保留人工兼容观察，但当前不作为目标一发布门禁：官方钱包页提示现有 GUI 钱包未全部更新到现代 RGB v0.11。

### 当时的自动门禁

#### 1. 冻结版本的 Rust/Go 差分

```bash
cd /Users/yingfeng/github/rgb11
node reference/check_vectors.mjs

CARGO=/tmp/rgb11-cargo-home/bin/cargo \
CARGO_HOME=/tmp/rgb11-cargo-home \
RUSTUP_HOME=/tmp/rgb11-rustup-home \
GOCACHE=/tmp/rgb11-go-build \
node reference/check_interop.mjs
```

第二条命令由 Go 构造真实 Transfer Consignment，再交给冻结的官方 Rust
`0.11.1` 正式版 parser，比较 consignment、contract、schema ID 和 Invoice canonical
round-trip，并执行官方 Contract 和完整 Transfer 验证。Transfer 的 Strict
payload 必须逐字节一致；只重新解析成功不能算 canonical round-trip。

新增的 44 项冻结用例复用 `cmd/rgb11-interop-fixture`、官方 Rust inspector
与现有 `testvectors/rc11`。其中 10 项有效、26 项无效、8 项 Bitcoin 证据错误，
覆盖 NIA / IFA / CFA / UDA 的 tentative、mined、archived witness，金额守恒、
UDA token assignment、IFA 增发授权、缺失历史、seal / Anchor / witness 错配，
以及截断、尾随字节、非法 enum、非 canonical map 顺序。用例名称、结果和
payload SHA256 冻结在 `testvectors/rc11/validation-cases.json`。

语义反例重新计算 transition、bundle、consignment ID 及 Bitcoin commitment，
避免旧 ID 错配掩盖真正的脚本规则。金额与 token 反例还要求官方结果明确到达
`ScriptFailure`。两个实现使用同一份原始 Bitcoin transaction、network、
confirmation height 与 timestamp；官方 trusted type system 来自对应 schema 的
固定官方 fixture，不信任待测 consignment 自带的类型定义。Go 的对照入口是
`ValidateHistory`，和官方 client-side validation 对齐；钱包投影仍额外检查当前
UTXO 的可花费状态。证据不足单独记为 `evidence_error`，不得计为有效。

```bash
RGB11_INTEROP_EVIDENCE_DIR=/path/to/evidence node reference/check_interop.mjs
go test ./...
```

设置证据目录后，保留输入用例和逐项结果，失败也保留输入。普通 `go test`
检查冻结 corpus 与 Go 回归；Rust 差分仍须独立执行。RGB 代码变更需要两者
都通过；发布或更换上游版本还须执行下述三种资产的真实钱包双向门禁。

冻结的官方 CLI 也必须从 manifest 指定的 commit 构建并核对命令面：

```bash
cd /path/to/RGB-WG/rgb
CARGO_HOME=/tmp/rgb11-cargo-home \
RUSTUP_HOME=/tmp/rgb11-rustup-home \
cargo build --locked --release -p rgb-wallet

cd /Users/yingfeng/github/rgb11
node reference/check_official_cli.mjs \
  /path/to/RGB-WG/rgb/target/release/rgb
```

`v0.11.1-alpha.3` 的实际二进制没有在线教程示例中的旧 `rgb check` 子命令。其
`validate / accept` 只用于 alpha.3 同版本线工作流，不能作为正式版文件发布门禁：
该 tag 的 `rgb-core / rgb-std / rgb-psbt` 均为 `0.11.1-alpha.3`，对未经修改的 rc.11
官方 fixture 和 Go 构造的 rc.11 fixture 都返回 `invalid file data`。正式版发布门禁
由上一节的 `0.11.1` 官方 Rust parser 完成。

#### 本地一次性 regtest 实测（2026-10-09）

本次使用本地 Bitcoin Core `28.1` 和原生 Blockstream/electrs
`dd09701e84dc88a2c58a1365f798222b66e13772`，服务仅绑定 loopback；
未使用远程节点。官方 `rgb-lib` CLI 从上述冻结 commit 重新构建，
由上游实际发行、验证、签名及接收。SDK 使用现有
`TestRGB11RegtestOfficialBidirectional` 入口，NIA / IFA / UDA 三项全部通过。

| Schema | 官方 Alice → SDK txid | SDK → 官方 Bob txid | 重启后 Alice / SDK / Bob 余额 |
| --- | --- | --- | --- |
| NIA | `b4a93f4b8876dfb785fe417c424ffa3d2eb8a687b9c335b2fbce72b26d67033c` | `aa0da4f6f28787ba2ed7114b6ab4202a63c001dbb10f1971dbedbb6753008070` | 950 / 30 / 20 |
| IFA | `456840617360f40b44735145ff408fe938ead2507b937037008ef65fd40f84ca` | `056d7e6012b5ec26211ab10c59e863b5766b415523c486b7fd7bebf2b449e620` | 950 / 30 / 20 |
| UDA | `5b6cfc9ecf0d1fc241103dd76973540c778f2d41c1991e217ac0676b56a373c0` | `8cb1beb743fb916b04889962dc0b880eec1c14a241e2e4ad0c6d4e2e8830bb29` | 0 / 0 / 1 |

两笔 Bitcoin 交易均实际广播并确认，官方 Bob 的接收状态均为 `Settled`；
UDA assignment 明确为 `NonFungible`。关闭并重开 SDK 数据库、重新创建同一
助记词的钱包后，余额、proof identity、原始 state data、seal 和 consignment hash
一致；每次官方 CLI 调用也都从磁盘重新加载钱包。

测试适配器同时修正了实际确认后未刷新状态、独立 witness 地址未装载，以及
IFA receipt 首项可能为控制权限的错误假设。Esplora 对未知 txid 的 `/status`
也会返回 `confirmed=false`，不能据此宣称交易已在 mempool；适配器改用实际
transaction info，并增加已复现问题的失败/通过回归。所有 Bitcoin 与资产数据
来自真实本地服务和上游钱包，未修改生产协议或放宽结算断言。

完整成功与失败证据位于
`/private/tmp/sat20-rgb-conformance-20261009/`，三项成功摘要在
`live-final-gate/<schema>/evidence/bidirectional-summary.json`。
临时链服务已停止，链数据、钱包与日志保留。此处钱包证据仍是冻结的
`rgb-lib 0.3.0-beta.7 / rc.11`，正式版 `0.11.1` 的协议验证由前述 Rust 门禁承担。

#### 103 实测记录（2026-07-19）

- `bitlightlabs/bitlight-local-env` 固定在 `349260b9ec4ab9ecd5f3fb630b09349428e15a4d`，
  Alice/Bob、bitcoind、Esplora 正常运行；host 只在 loopback 暴露 `3002/5002`。
- 官方 `rgb` CLI 固定在 `a9bba35ceed7e0c4bc4e477f663ab022d7b0a23e`；Alice
  index 0 地址与 Bitlight `m/86'/1'/0'/9/0` 地址一致。
- Go 构造的 Transfer 被官方 rc.11 Rust parser 接受；consignment、contract、schema
  ID 一致，Transfer、普通 Invoice 和带 SAT20 query 的 Invoice 都 canonical round-trip。
- Alice 的 keychain 9 钱包实际签名并广播到 Bob，Esplora 确认；该项只证明 Bitcoin
  carrier 路径，不代表 RGB 资产转账。
- SDK 已将 `chaincfg.RegressionNetParams` 映射为官方 Invoice `bcrt`，Go issuance 也写入
  `ChainNet::BitcoinRegtest`。Go 生成的 regtest Contract 和 Invoice 已由冻结官方 rc.11
  Rust parser canonical round-trip。
- 官方 `rgb-lib` Alice→Bob 基线真实转账已 settled：125 单位，txid
  `c50b10c729b4539713c6df9269030bd049982d5fd335acb7b27c04600dd3f106`。
- 双向跨实现真实转账已通过：官方 Alice→Go SDK 50 单位，txid
  `693b2a13f37e2629a655c9640ee582449a2e06e1192ecb26d898fb82067a5957`；Go SDK→官方
  Bob 20 单位，txid `74e7336a9704e11c1903a8bd51ce1849e4c81b21ad92b42826ef65be53c62313`。
  两笔交易均由 Esplora 确认，后者在官方 Bob 中为 `ReceiveWitness / Settled`、收款 vout 1。
- 最终双向运行使用全新的官方 Alice/Bob、Go wallet 和 NIA 资产；官方 Bob 的 settled
  余额从 0 变为 20。双方持久化状态后，out-of-band 投递文件已删除，Go 接收方的临时
  Consignment 已压缩，但可花费状态与余额继续保留。
- 互操作过程中发现并修复 Go sender 只嵌入 `PubWitness::Txid` 的问题；witness 接收端需要
  `PubWitness::Tx` 才能在广播前把 assignment vout 与 invoice script 匹配。官方 Bob 的实际
  `provide_out_of_band_consignment` 接收是该修复的发布门禁。
- 完整远程证据位于 103 的
  `/data1/rgb11-regtest/runs/20260719-rc11-bidirectional-final/evidence/`：
  `bidirectional-summary.json`、两份 `browser-*.json`、测试日志和 `SHA256SUMS`。

#### 2. 浏览器二级验证

先启动 RGB 官方集成页认可的 Bitlight regtest 环境，然后执行：

```bash
cd /Users/yingfeng/github/rgb11
go run ./cmd/rgb11-browser-check \
  -manifest ./UPSTREAM_MANIFEST.json \
  -endpoint bitlight-regtest-esplora \
  -txid <witness_txid> \
  -expected-hex <expected_raw_tx_hex> \
  -output ./browser-snapshot.json
```

二级查证只比较 tx status、raw transaction、outspends 和响应 SHA256；它永远不成为
RGB 资产余额或共识权威。远程 endpoint 必须使用 HTTPS；manifest 中仅允许 loopback
HTTP 的本地 Bitlight regtest。

### rc.11 钱包文件交换门禁

使用与 rc.11 wire format 匹配的官方 `rgb-lib`，按官方 Transfer 工作流完成两条方向相反的
真实文件交换；alpha.3 CLI 不得用于宣称 rc.11 文件验收通过。103 已完成前四项和双方
settled 余额核对：

1. 官方 `rgb-lib` 生成 witness Invoice，SAT20 导入 Invoice、生成 Consignment；
2. 官方 `rgb-lib` 用 `provide_out_of_band_consignment` 验证并接收该 Consignment；
3. 官方 `rgb-lib` 生成 Consignment，SAT20 Wallet SDK 导入并本地验证；
4. 对每个方向记录 Invoice、Consignment ID、contract ID、witness txid 和浏览器 snapshot SHA256；
5. 官方 `rgb-lib` 或 SAT20 Wallet SDK 使用各自钱包密钥签名并通过 Bitlight Esplora 广播；
6. 批量场景使用同一资产的两个 witness Invoice，确认一个 Consignment、两个独立 ACK，且缺少任一 ACK 都不能广播。
7. IFA `RejectListUrl` 按冻结的 `rgb-lib 0.3.0-beta.7` 执行五类互操作用例：当前 Opout、祖先 Opout、同项后置 `!allow`、允许的较新后代屏蔽旧拒绝、无关 sibling 拒绝。
8. 接收方命中 Reject List 时不投影余额，并返回钱包签名的 `Accepted=false / ReasonCode=reject-list` NACK；用户也可返回 `user-rejected`。发送方验证 NACK 后取消共享 Bitcoin 批次。

SAT20 的 `/tmp` Relay/ACK 是传输适配层，不写入 RGB Consignment 共识格式。第三方工具提供
无 transport endpoint 的 witness Invoice 时，PWA 自动进入官方 out-of-band 模式：使用文件
交换 Consignment；接收方确认接受后，由用户执行 `broadcastRGB11OutOfBand` 对应的手动确认，
不得伪造 SAT20 wallet-signed ACK。

### 首版明确边界

- RBF replacement API 延后：冻结的 `rgb-lib 0.3.0-beta.7` 未发现可直接移植的 fee-bump/replacement 实现；当前仅保留交易序列兼容性，不对外声明 RBF 功能完成。
- 批量发送已实现为官方模型可表达的“同一资产、多 witness Invoice、一个 Bitcoin transaction、一个 Consignment、逐接收者 ACK”；多资产批量和 blind batch 延后。
- 支持 Relay 模式的钱包签名 NACK：Reject List 自动拒收和用户手动拒收。官方 out-of-band 模式没有 SAT20 Relay Record，因此不伪造 DKVS NACK，由外部渠道通知拒收。
- Reject List 是 IFA 钱包策略，不改变 RGB 共识有效性。服务不可用时保持 pending 并停止发送/接收，不产生 ACK 或 NACK；生产只接受 HTTPS，regtest 仅允许 loopback HTTP。
- Transfer Consignment 不做 DKVS `/blob` 永久备份。发送方在所有接收者 settled 后删除仅用于投递的副本；拒收后删除未广播交易和双方无需保存的临时 Consignment；钱包自己的已结算 change history 和接收方可花费历史继续保留。
