# CFA script fixtures (offline)

These two transfers are **generated**, not files distributed by the RGB project.
The input `testvectors/rc2/upstream/cfa-example.rgb` is byte-identical to
`rgb-schemas 0.11.2-rc.3/test/cfa-example.rgb` (SHA-256
`0563fe29f4b7ec633f22185a8b4f94aec3492ae7af096ac434820f349cefe18f`).
The generator uses the official CFA issuer rules, transition builder, PSBT
commitment, and deterministic validation. No signing, network or broadcast.

| File | 100000 units in → receiver + change | Rust rc.3 result | SHA-256 |
| --- | --- | --- | --- |
| cfa_transfer.rgb | 60000 + 40000 | pending, 1 unresolved witness | `046ff9161dc1b6fd9b239d0c9bd9d3d3984594ccc105d5b22e7e97fedbf12b02` |
| cfa_zero.rgb | 100000 + 0 | ScriptFailure, code 0 | `dcc8e17676b47193b788aa7bf919d83ca1b392e2dc8cad7f9c0f6fc970009abe` |

Both use the same concealed recipient seal and revealed change seal.
The negative vector deliberately includes a **zero allocation** instead of
omitting change. Conservation alone cannot distinguish it from a valid transfer.

Reproduce from the repository root using the pinned `reference/rust-rc3`
dependency list and `Cargo.lock` (SHA-256
`2b3afdee0a7af6105433c9198d42bc11a57e11584556f2e618a5087b569eade6`).
The commands below require a populated Cargo cache. They do not modify the oracle
or the checked-in fixture files.

```sh
w=$(mktemp -d)
mkdir -p "$w/src" "$w/vectors/rc2/upstream" "$w/vectors/rc3"
awk '/^\[\[bin\]\]/{exit} {print}' reference/rust-rc3/Cargo.toml > "$w/Cargo.toml"
cp reference/rust-rc3/Cargo.lock "$w/"
cp testvectors/rc3/cfa_transfer.rs "$w/src/main.rs"
cp testvectors/rc2/upstream/cfa-example.rgb "$w/vectors/rc2/upstream/"
cargo run --locked --offline --manifest-path "$w/Cargo.toml" --target-dir "$w/target" -- "$w/vectors"
cmp "$w/vectors/rc3/cfa_transfer.rgb" testvectors/rc3/cfa_transfer.rgb
cmp "$w/vectors/rc3/cfa_zero.rgb" testvectors/rc3/cfa_zero.rgb
go test -count=1 -run '^TestRC3NiaScript$' -v ./consignment
```
