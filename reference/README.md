# Rust reference oracle

该目录只用于开发期 differential tests。它锁定精确官方 RGB 0.11.2-rc.1
发布 crates，以及 Strict Encoding / Strict Types / ASCII armor 1.0.5，
生成 Go 测试所使用的字节级向量；生产运行时不依赖 Rust。
`testvectors/rc1` 保存当前证据；`testvectors/rc11` 保留原始历史证据，不能混用摘要。
验证范围和生产边界见 [`RC1_ALIGNMENT.md`](../RC1_ALIGNMENT.md)。

运行：

```bash
cargo run -j1 \
  --manifest-path reference/rust/Cargo.toml --locked \
  --bin rgb11-reference
```

运行冻结 oracle 门禁（校验全部 75 个 Rust 输出的 canonical digest，并逐项
比较 Go 测试直接使用的 45 个差分向量）：

```bash
node reference/check_vectors.mjs
```

当前 canonical SHA256 为
`80aad8e79cc1d6fb887f3761456710af93b2889447205316c519f3e90fb4247e`。

完整 Transfer / Contract / Invoice 与 44 案官方验证另行运行：

```bash
RGB11_INTEROP_EVIDENCE_DIR=/path/to/evidence node reference/check_interop.mjs
go test -p=1 ./... -count=1
```

终端日志在 stderr，最终结构化结果是 stdout 的完整 JSON；汇总器必须分别读取，
不能把缺少 stdout 文本前缀误报成官方测试失败。只有官方门禁通过后才可更新独立 rc.1 golden。
本目录中的 `rgb-lib-wallet` 仍是 rc.11 历史钱包工具，不是当前 rc.1 真实链上验证结果。
