# Rust reference oracle

升级新版本前先读 [RGB Go 库版本升级规范](../VERSION_UPGRADE.md)。

该目录只用于开发期 differential tests。它锁定精确官方 RGB 0.11.2-rc.2
发布 crates，以及 Strict Encoding / Strict Types / ASCII armor 1.0.6，
生成 Go 测试所使用的字节级向量；生产运行时不依赖 Rust。
`testvectors/rc2` 保存当前证据，`testvectors/rc1` 和 `testvectors/rc11` 保留历史证据，不能混用摘要。
验证范围和生产边界见 [`RC2_ALIGNMENT.md`](../RC2_ALIGNMENT.md)。

运行：

```bash
cargo run -j1 \
  --manifest-path reference/rust/Cargo.toml --locked \
  --bin rgb11-reference
```

冻结 oracle 门禁核对完整的 83 个 Rust 输出、Go 测试直接使用的 53 个向量，以及上游清单和验证摘要中的数量与 SHA256。

```bash
node reference/check_vectors.mjs
```

当前 canonical SHA256 为
`eba48266800885a6b21db142eed5a8a3be0de9e8739b380899ed205dfae74320`。

完整 Transfer / Contract / Invoice 与 52 案官方验证另行运行：

```bash
node reference/check_interop.mjs
go test -p=1 ./... -count=1
```

终端日志在 stderr，最终结构化结果是 stdout 的完整 JSON，汇总器分别读取。更新向量时先核对锁定 crate 的输出差异，再从同一份输出同步 `oracle.json`、`core.json`、上游清单和验证摘要，并重跑门禁。
本目录中的 `rgb-lib-wallet` 仍是 rc.11 历史钱包工具，不是当前 rc.2 真实链上验证结果。
