# BFA anchored burn fixtures (offline)

These three histories are **generated fixtures**, not files distributed by
the RGB project. Their mint and transfer use `reference/rust/src/bin/bfa_history.rs`
unchanged. The extension uses pinned rc.3 libraries and the official public
transition and PSBT builders to append an Opret-anchored burn. Bitcoin and
bridge evidence are simulated; this is not live BTC, USDT or EVM validation.

| Generated file | Requested burn of a 100-unit allocation | Rust rc.3 result | SHA-256 |
| --- | --- | --- | --- |
| `bfa_burn_full.rgb` | 100, with no RGB change | finalized with 3 mock witnesses and the original mint's 1 confirmed mock claim | `a919e9c6d53945255524a3ec0f78858493ed1a49dde47f26c4b69338ebff60e3` |
| `bfa_burn_partial_missing.rgb` | 99, with no RGB change | deterministic ScriptFailure, code 40 | `c8dfa422179dc319814b045925b0e7d52060c6868af91160883b37b2818ac226` |
| `bfa_burn_partial_change.rgb` | 99, with 1 unit of RGB change | deterministic SchemaUnknownAssignmentType(4000) | `67e9ae7bcdd07fe26e90040aa901742e808e300e99165ffffdf7a82f133dadf5` |

The verified full burn requires a claim because of the **preceding mint**.
The burn adds none. A wrong mock claim is rejected before Go queries any
current outpoint. With the correct mock claim, only the original unused mint
right remains; no BFA assets remain. Go independently reproduces the full
burn transition, Opret witness ID and strict history bytes. It executes the
fixed BFA scripts and matches Rust on these vectors, not on general VM input.
The two negative vectors fail in the deterministic phase and need no stored
mock chain evidence. The positive mock evidence file has SHA-256
`943bce7b9630f2aa7f783a9eb79faf8f471371aae0855bfa5e9eb5f73fb7cc57`.

Run from the repository root with a populated Cargo cache. This uses the
existing `reference/rust-rc3/Cargo.lock` (SHA-256
`2b3afdee0a7af6105433c9198d42bc11a57e11584556f2e618a5087b569eade6`).
It does not enable `secp-oracle` or modify the existing BFA history generator.
An existing `CARGO_TARGET_DIR` can be reused as a build cache.

```sh
set -e
w=$(mktemp -d)
mkdir -p "$w/src" "$w/fixtures"
awk '/^\[\[bin\]\]/{exit} {print}' reference/rust-rc3/Cargo.toml > "$w/Cargo.toml"
cp reference/rust-rc3/Cargo.lock "$w/"
cp testvectors/rc3/bfa_burn.rs "$w/src/main.rs"
cp reference/rust/src/bin/bfa_history.rs "$w/src/"
cp testvectors/rc2/bfa-example.rgba "$w/fixtures/"
cargo run --frozen -j2 --manifest-path "$w/Cargo.toml" --target-dir "${CARGO_TARGET_DIR:-$w/target}" -- "$w/fixtures"
for name in bfa-history.rgb bfa-history.rgba bfa-history.json bfa-history.evidence.json; do
  cmp "$w/fixtures/$name" "testvectors/rc2/$name"
done
for name in bfa_burn_full.rgb bfa_burn_full.evidence.json bfa_burn_partial_missing.rgb bfa_burn_partial_change.rgb; do
  cmp "$w/fixtures/$name" "testvectors/rc3/$name"
done
go test -count=1 -run '^TestRC3BFABurn$' -v ./consignment
```
