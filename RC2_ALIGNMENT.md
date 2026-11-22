# RGB 0.11.2-rc.2 对齐记录

本轮从 `official-rgb-0.11.2-rc.1`（`f22213b`）升级独立 Go 库。先对照官方两个发布标签的代码，再翻译 Go 中对应的实现。Rust 参考程序通过 `Cargo.lock --locked` 使用同一组发布 crate。精确的 Git 提交、crate SHA256 和源码映射见 [上游清单](./UPSTREAM_MANIFEST.json)。

## 代码变化

- V1 Consignment 的严格编码和 ID 移除 `terminals`。领取方按 secret seal 或已揭示的 outpoint 查找分配，并可用 bundle input map 确认哪些 Opout 已被消耗。V0 转换遵循官方 `into_v1`，丢弃旧 terminals。两版 V1 的线格式不同。
- 交易构造按官方 `BuilderSeal` 顺序排列分配。同一 seal 可有多条分配，顺序按原输入保留。合并同一 bundle 的补充披露时，父操作排在子操作之前。Go 历史图在同一操作的输出之间共享输入边。
- 多合约 MPC 按官方 `0.11.2-rc.2` 生成一个 Bitcoin 承诺，并按合约生成 MerkleProof。`NewMPCTreeWithEntropy` 可用 PSBT 中的 entropy 复算承诺。构树前按调用方给出的上限检查完整 MerkleBlock 的编码大小。SDK 使用其 PSBT 读取上限 4,000,000 字节。
- MPC 构树和证明校验使用同一套官方槽位计算。`cofactor` 达到树宽时，取模除数为 1。Rust 锁定向量覆盖双合约槽位碰撞、承诺、完整 MerkleBlock 和两份合约证明，并核对 `cofactor` 等于及超过树宽时的证明。
- IFA、BFA、PFA 使用新 Schema ID，NIA、CFA、UDA 的 Schema ID 不变。IFA 通胀权和链接权有独立转移类型，IFA 和 BFA 的销毁按完整分配核对。PFA 使用发布版的脚本和签名规则。
- BFA 的 `LockClaim` 将 mint 操作与 Bitcoin 见证交易绑定。外链 resolver 按 genesis 中的 bridge、`LockID`、金额及排他的 `BeforeBlock` 确认锁定。BFA 的 ticker、名称和精度从独立的 genesis 全局字段读取。
- 参考版本包含 Strict Encoding、Strict Types、ASCII Armor `1.0.6`。运行时的 TypeLib、Schema 和发行模板由官方 crate 及同版本样例生成。

## 验证

| 门禁 | 结果 |
| --- | --- |
| `go test -p=1 ./... -count=1` | 19 个包通过，3 个包无测试文件 |
| `node reference/check_vectors.mjs` | 83 个 Rust 输出和 53 个 Go 直接差分向量通过 |
| `node reference/check_interop.mjs` | 52 案通过，含 13 个有效、31 个无效、8 个见证证据错误 |
| 官方发布包的六套 SchemaDefinition | 导出结果与官方二进制逐字节一致 |
| BFA 官方 Rust 构造的 mint → transfer 样例 | Go 与 Rust 验证了有效历史及错误金额、错误见证、链和区块边界等反例 |

可解析的 Consignment 严格字节与 Rust 输出一致。两边还核对了 Transfer ID、Contract ID、Schema ID 和 Invoice 往返编码。测试数据和校验和见 [完整 Rust 向量](./testvectors/rc2/oracle.json)、[数据来源](./testvectors/rc2/provenance.json)、[验证用例](./testvectors/rc2/validation-cases.json) 和 [差分结果摘要](./testvectors/rc2/validation-provenance.json)。

## 下游验收

SDK/PWA 切换到本版本时，需要更新直接读取 `terminals` 的路径并以新的 V1 数据验证收发。钱包双向收发统一以官方 `rgb-cmd 0.11.2-rc.2` 为对端，先做 Regtest 验收。完整双向收发和 BFA 的 Signet/EVM bridge 均待独立验收。BFA 样例使用模拟的 Bitcoin 和外链证据。官方在本发布版本仍将 IFA、PFA、BFA 标为试验用途。 [钱包互操作指引](./OFFICIAL_INTEROP.md#当前钱包互操作基线) · [官方 Schema 目录](https://github.com/rgb-protocol/rgb-schemas/blob/9ae0f35aee3b572ae47320e7d0300c2719749c74/README.md)

下次升级先固定上游 tag、commit 和发布包 SHA256，再按源码差异修改 Go，并用同版本 Rust 重新导出 Schema、TypeLib 和向量。全仓 Go 回归、官方向量、完整验证差分分别执行。差分通过后再更新冻结的预期结果。 [参考工具及命令](./reference/README.md)
