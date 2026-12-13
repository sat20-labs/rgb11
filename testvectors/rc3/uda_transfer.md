# UDA anchored transfer fixtures (offline)

These are **generated transfers**, not upstream-distributed transfer files.
The generator spends the original revealed genesis seal in
`rgb-schemas 0.11.2-rc.3/test/uda-example.rgb` at
[`e51bc3ff`](https://github.com/rgb-protocol/rgb-schemas/blob/e51bc3fffae40410e23111ebc129029b76cb5fd3/test/uda-example.rgb).
The published VCO is byte-identical to the existing
`testvectors/rc2/upstream/uda-example.rgb` (SHA-256
`09ce29ac394382913e788e53e96c15d4d280c53288cae85b9abdb2aba982d6cb`).
Its stored status is not evidence for validation of the new transfer.

Each transfer uses the same genesis, input, and recipient seal, and has its own
Opret anchor computed by official RGB PSBT utilities. Rust runs the official
deterministic validator; no Bitcoin witness is signed, broadcast, or resolved.

| Generated file | Output token / fraction | Rust rc.3 result | SHA-256 |
| --- | --- | --- | --- |
| `uda_transfer.rgb` | 2 / 1 | pending, 1 unresolved witness and 0 claims | `66a861d5c7bb604c2dbf2764ff82316d7d9a3edeb28fed3f107b2bfc33780f01` |
| `uda_bad_token.rgb` | 3 / 1 | ScriptFailure, code 0 | `1d2601a02fa666a0d0b051fa6aa1ce84b50f0d50f2e53ded556cb78105e52672` |
| `uda_bad_fraction.rgb` | 2 / 2 | ScriptFailure, code 10 | `51b51bfdb899b02bf4dafab9a193dea992498d30b0f644231653abc0b2786008` |

Go round-trips all three byte-for-byte and agrees on deterministic acceptance
and rejection. The Go validator executes the fixed UDA scripts; the two failures share
the `ErrSchemaScript` class and carry the upstream diagnostic codes.
This does not establish general VM or on-chain parity.

Reproduce from the repository root with a populated Cargo cache. This reuses
`reference/rust-rc3/Cargo.lock` (SHA-256
`2b3afdee0a7af6105433c9198d42bc11a57e11584556f2e618a5087b569eade6`)
and uses default features, not `secp-oracle`.
An existing `CARGO_TARGET_DIR` can be reused as a build cache.

```sh
set -e
w=$(mktemp -d)
mkdir -p "$w/src" "$w/fixtures"
awk '/^\[\[bin\]\]/{exit} {print}' reference/rust-rc3/Cargo.toml > "$w/Cargo.toml"
cp reference/rust-rc3/Cargo.lock "$w/"
cp testvectors/rc3/uda_transfer.rs "$w/src/main.rs"
cp testvectors/rc2/upstream/uda-example.rgb "$w/fixtures/"
cargo run --frozen -j2 --manifest-path "$w/Cargo.toml" --target-dir "${CARGO_TARGET_DIR:-$w/target}" -- "$w/fixtures"
for name in uda_transfer uda_bad_token uda_bad_fraction; do
  cmp "$w/fixtures/$name.rgb" "testvectors/rc3/$name.rgb"
done
go test -count=1 -run '^TestRC3UDAAnchoredTransfer$' -v ./consignment
```
