# RGB 0.11.2-rc.4 测试数据

[发布集与源码映射](../../RC4_UPGRADE_PLAN.md) 给出各 crate 的版本和提交。[上游原件摘要](upstream/sources.json) 固定 3 个仓库的输入路径和 SHA-256。原件、Rust 导出和测试构造的反例分别使用。

## 官方文件

- `rgb-schemas/test` 的 6 份 VCO 二进制原件放在 `upstream/*-example.rgb`，6 份 ASCII armor 原件在本目录。这里的 `*-example.rgb` 是 Rust 按通用文件格式重新封装的合约，保留同一严格编码正文。Go 同时检查文件往返、armor 往返及合约标识。
- `schemas/*.rgb` 与 `rgb-schemas/schemata` 发布的 6 份 SD2 逐字节相同。旁边的 JSON 由 Rust 导出，Go 仅嵌入所需字段。NIA、CFA、UDA 的定义未变。rc.3 使用的 IFA、PFA、BFA 原件只用于测试旧 ID 会被拒绝。
- `consignment_{A,B,C,D,E}.rgb` 来自 `rgb-tests/tests/fixtures`。导出器先校验官方 JSON 重新编码后与二进制原件完全相同，再校验 `txs_*` 中的交易 ID。本目录同名 JSON 仅保存合约 ID、转让 ID 和独立交易证据。A、B、D 为 NIA，C 为 IFA，E 为 BFA。离线验证沿用官方模拟区块高度及桥声明。
- `rgb-api/cli/tests/fixtures` 的两份 NIA 原件未变，继续使用 [rc.3 目录](../rc3/README.md) 中的相同字节。

## 锁定的 Rust 导出

用 [reference/rust-rc4/Cargo.lock](../../reference/rust-rc4/Cargo.lock) 和默认 feature 生成。历史脚本位置沿用旧目录，选择版本以 Cargo manifest 为准。需要复核 rc.3 时使用本仓库提交 `702ebca66db7` 的脚本和锁文件。

- `fixtures` 还生成三份 `*-no-ticker.rgba`，从新版合约省略全局状态 3011，重新做官方确定性验证。
- `ifa_inflate_transfer` 覆盖增发、转让、权利和销毁，含额度不符（31）、零销毁（40）和缺失必需元数据 1000。
- `pfa_transfer` 覆盖签名正确、缺失和绑定错误操作三种情况。拒绝用例必须执行到对应的脚本或结构检查。
- `export_types` 和 `bfa_burn` 覆盖模拟铸造、转让、销毁、金额或权限错误和缺失元数据 1003。模拟证据不能证明真实 EVM 事件。
- `oracle.json` 是完整 83 项 Rust 输出。`core.json` 固定其中 53 项及完整输出的规范摘要。`validation-cases.json` 保存 52 组 Go/Rust 完整验证的结果与正文摘要，来源和额外 3 份 Go 发行的 IFA 合约 ID 见 [验证记录](validation-provenance.json)。

从仓库根目录按 [复验步骤](../../reference/README.md) 运行。复验只比较已有文件，不改写期望值。
