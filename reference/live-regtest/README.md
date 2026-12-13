# RGB 0.11.2-rc.3: live Go / Rust NIA Regtest interoperability

**Both Regtest transports completed.** The first archived live run used
local JSON-RPC directly. A later run verified the credential-free runner
below using bitcoin-cli inside its isolated fixture instead. It finished in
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

## Run against a fresh checkout

Use a Linux host with a **local** Docker socket, Compose v2, Bash, Python 3,
Go 1.24+, Rust/Cargo (upstream specifies 1.89+), `ss`, and `timeout`. Image and
Cargo dependencies may need downloading on the first run. Do not run next to
another test suite on the same fixture ports. Never use a personal wallet, Core
data directory, CLI stock directory, or a shared Docker project.

```sh
git clone https://github.com/rgb-protocol/rgb-tests.git /tmp/rgb-tests-rc3
git -C /tmp/rgb-tests-rc3 checkout --detach d0b181c8605cf81b7325f29c808ed08e96caa2c3
git -C /tmp/rgb-tests-rc3 submodule update --init --recursive
reference/live-regtest/run.sh /tmp/rgb-tests-rc3 /absolute/path/to/rgb11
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

## Public evidence and scope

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
- Archive integrity: from this directory, run `sha256sum -c SHA256SUMS`.
