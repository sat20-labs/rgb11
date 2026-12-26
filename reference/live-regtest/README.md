# RGB 0.11.2-rc.4 双向 NIA Regtest

当前测试仓库和 9 个子模块按 [rc4-revision.txt](rc4-revision.txt) 固定。公开结果见 [rc4-evidence.json](rc4-evidence.json)。本轮在 macOS 上使用独立的 Bitcoin Core 32.1、Electrs 0.12.1 和临时钱包。官方测试辅助代码调用的容器内 bitcoin-cli 在此次运行中转发给本地隔离节点。链上数据、索引查询、交易广播和挖矿均使用真实进程。临时 Electrs 的 bindex 按发布模式编译并关闭本地 RocksDB 压缩，避免该平台的解压崩溃。RGB 测试源码和断言保持不变。未运行下方 Linux Docker 启动脚本。

- Rust 发行 600 并转出 400，再向显式收款输出转回 200。Rust 钱包核对收到的 200，Go 通过直接验证和分阶段验证分别核对两个已确认见证。第一个见证只用嵌入的 SPV 证明和高度 106 的可信区块头。
- Go 独立发行 1,234，构造转账、承诺及证明。Bitcoin Core 签名并挖矿。官方 Rust 钱包在高度 109 接收 321，Go 验证找零 913。
- `rgb-cmd 0.11.2-rc.4` 通过独立的 Electrs 查询验证两份转账，Core 用 `verifytxoutproof` 验证四笔交易。收录文件摘要、结果和公开包含证明。每次运行使用新钱包，合约和交易 ID 随之变化。
- 本项仅覆盖独立库的 NIA Regtest。SDK 和 PWA 需要另外验收。此处的直接验证指 Go 库校验接口，与钱包 Direct 发送和 ACK 无关。

## Archived rc.3 runs

**Both Regtest transports completed.** The first archived live run used
local JSON-RPC directly. A later run verified the credential-free runner
at that revision using bitcoin-cli inside its isolated fixture instead. It finished in
130 seconds on 2026-12-13 Beijing time, exit 0. Both runs used Bitcoin Core
32.1 and Electrs 0.12.1. The table and bundled evidence describe the first run.

| Direction | Observed wallet and chain result |
| --- | --- |
| Rust → Go | Official Rust wallet received 200 NIA. Go validated two mined witnesses via independent direct and two-phase paths. The earlier carrier resolved only via the real SPV header (height 106); no full-witness lookup. |
| Go → Rust | Go independently issued 1,234 NIA and built the transition, anchor, Bitcoin witness and consignment. The fixture Core signed and mined the BTC carrier. On height 109 the official Rust wallet accepted 321 NIA; Go projected 913 to change. |
| Independent CLI | Unmodified official `rgb-cmd 0.11.2-rc.3` validated both binary transfer files against the running Electrs, without an unknown-transaction warning. This checks validation, not wallet balance. |

The portable run separately verified both CLI validations and four Core
inclusion proofs at heights 106–109. The Go carrier was
`650ab57cee821b99df7e0ce33ae7480b7634c94f9633f09ec36bc55fc97c834a`;
the portable run's evidence manifest SHA-256 was
`5f0c921b8f83d7c6070671f763cddfe33c79d12fdc1d309040231749737eaeeb`.
All 97 Go inputs matched the archived source manifest before and after the run.

This is NIA-only, Regtest-only. It is not a pass for other schemas, the complete
upstream suite, SDK, PWA, protocol deployment, or a production bitcoin node.

## Run rc.4 against a fresh checkout

Use a Linux host with a **local** Docker socket, Compose v2, Bash, Python 3,
Go 1.24+, Rust/Cargo (upstream specifies 1.89+), `ss`, and `timeout`. Image and
Cargo dependencies may need downloading on the first run. Do not run next to
another test suite on the same fixture ports. Never use a personal wallet, Core
data directory, CLI stock directory, or a shared Docker project.

```sh
git clone https://github.com/rgb-protocol/rgb-tests.git /tmp/rgb-tests-rc4
git -C /tmp/rgb-tests-rc4 checkout --detach df647abf97e70eac6cff36c59455a428270a8a0a
git -C /tmp/rgb-tests-rc4 submodule update --init --recursive
reference/live-regtest/run.sh /tmp/rgb-tests-rc4 /absolute/path/to/rgb11
```

The runner checks the exact SHA of the upstream test repo and every submodule,
and requires their tracked files to be clean. The separate test entry in
`tests/luna_interop.rs` imports unmodified official wallet helpers; upstream
test assertions and source files are not edited. The script generates a
temporary Compose file, binding ports to loopback and adding
`-rpcmaxconnections=32` for fixture startup. Wallets and CLI stock are generated
inside the scratch run. The Rust wallet validates the actual received assets.
The runner separately builds the official CLI at the pinned rgb-api commit,
imports the upstream NIA schema, and validates each binary transfer against
local Electrs. It captures public proofs before stopping only its own Compose
project. The scratch directory is printed; keep its `evidence/` directory if
needed, not its generated wallet database, CLI stock, or compiled target tree.

For preparation checks only, add `--prepare-only` before the checkout paths.
It verifies pins and writes the scratch config without touching Docker. To
smoke-test the Go adapter without Docker, from the Go repository root run
`go test reference/live-regtest/main.go reference/live-regtest/main_test.go`.
Neither check constitutes interoperability acceptance.

## Archived rc.3 public evidence

- Transfers: `evidence/rust-to-go-transfer.rgb` and
  `evidence/go-origin-transfer.rgb`. The Go issuance file is included separately
  for inspection. The Rust artifact contains the earlier carrier’s SPV proof.
- `*-facts.json`, `rust-accepted-go.json` and the official CLI logs identify the
  amounts, txids, integration/CLI checks and trusted block evidence.
- The four `*.btc-block.hex` files contain the real generated test blocks.
  Matching public header and Core txout-proof files prove inclusion for both
  Rust carriers, the Go funding transaction and the Go carrier.
- `go-source.sha256` pins the observed 97 Go inputs. Verify file contents from
  the Go repository root with `sha256sum -c reference/live-regtest/evidence/go-source.sha256`
  when reproducing that exact run. HEAD alone is insufficient for the original
  uncommitted candidate. `original-execution.txt` gives the observed results
  and identifies the separate portability smoke. No binary, wallet keyfile,
  authentication value, database, or container data is included.
- Run `sha256sum -c SHA256SUMS` here to verify the current runner and both sets of evidence. Use commit `702ebca66db7` to reproduce the archived runner.
