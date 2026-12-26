# RGB 0.11.2-rc.4 独立库复验

遵循 [升级规范](../VERSION_UPGRADE.md)，按 [上游版本清单](../RC4_UPGRADE_PLAN.md) 复核来源。生产 Go 代码不依赖 Rust。当前工具统一读取 `reference/rust-rc4/Cargo.lock`，测试数据见 [rc.4 向量说明](../testvectors/rc4/README.md)。旧版的脚本和向量摘要按对应历史提交复核。

## 离线与差分验证

以下命令从仓库根目录执行。将第一个路径参数指向共用的 Cargo 构建目录。最后一条命令的第二个路径参数指向 [固定版本](live-regtest/rc4-revision.txt) 的 rgb-tests 夹具。省略夹具路径时仅复验无需外部 rgb-tests 仓库的部分。

```sh
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
GOOS=js GOARCH=wasm go build ./...
node reference/check_vectors.mjs /path/to/target
node reference/check_interop.mjs /path/to/target
node reference/check_rc4_types.mjs /path/to/target /path/to/rgb-tests/tests/fixtures
```

- `check_vectors` 比较 83 项 Rust 输出、Go 直接引用的 53 项、清单和验证摘要。完整输出的规范 SHA-256 为 `039057faf27a44c78a0e66e8f6a99127b10c0eb7bb9e7c7cdca8a2070f31a142`。
- `check_interop` 比较 Transfer、Contract、Invoice、52 例验证及 3 例 Go 发行的 IFA 合约。日志写到 stderr，结构化结果写到 stdout。
- `check_rc4_types` 重新导出类型库、补表、锚点、六套 Schema、示例和历史交易，以字节比较。不要给协议导出启用 `secp-oracle`，它会改变脚本库标识。仅在单独复核 AluVM 时启用该 feature。

## 链上互操作

命令面检查使用 `cargo build --locked --release -p rgb-cmd --bin rgb` 生成的发布版。调试版的 invoice 短选项冲突见 [验收记录](../RC4_UPGRADE_PLAN.md#官方工具验收)。

```sh
node reference/check_official_cli.mjs /path/to/rgb
reference/live-regtest/run.sh /path/to/rgb-tests /path/to/rgb11
```

[核心库 NIA 双向 Regtest](live-regtest/README.md) 使用固定的官方 Rust 钱包辅助代码和 rgb-cmd。[rgb-lib 钱包工具](rgb-lib-wallet/README.md) 供 SDK 单独做钱包级端到端验收。核心库测试不代表 SDK、PWA 或聪网已切换版本。
