# BFA rc.3 required mint metadata

`bfa_missing_metadata.rgb` is generated with the pinned official Rust libraries,
not distributed by RGB. It reuses the BFA genesis and the existing
`reference/rust/src/bin/bfa_history.rs::make_history` mint and transfer
builder. Only `beforeBlock` (metadata type 1003) is omitted from the mint.
Both operations, bundles and OP_RETURN anchors are built anew. No Bitcoin
transaction was signed or broadcast, and no EVM or bridge resolver was used.

- File SHA-256: `56bb2afb4d173fe98f2bbfdfec944e9777586daebe069a90324f93aa7d895720`
- Mint OpId: `a4362cca643e9180d9769c4e795781d458ab9dacd00adba098e54b472d99928c`
- Mint Bitcoin witness TxID: `039889b6c7abc1b8041e63c5afd7749f9ad39f62cf03d3e8de12b12711d973d7`

The official builder and file decoder accept the encoding. The deterministic
validator returns `SchemaNoMetadata(1003)` before running the mint script or
collecting a lock claim. The Go test checks the corresponding structure error
and no pending result. The valid BFA history exercises external claim
resolution only with simulated evidence, not a real bridge.

Official source: [the required metadata rule][logic] and
[the BFA mint schema][bfa]. For the same BFA genesis and valid prior history,
see [the BFA burn fixtures](bfa_burn.md).

[logic]: https://github.com/rgb-protocol/rgb-consensus/blob/af951d80890258cbecaafa15bcd81c7c323fe70d/src/validation/logic.rs#L287-L326
[bfa]: https://github.com/rgb-protocol/rgb-schemas/blob/e51bc3fffae40410e23111ebc129029b76cb5fd3/src/bfa.rs#L305-L319

## Reproduce offline

From repository root with the Cargo cache populated. This uses a temporary
copy of the existing generator, the locked default features, and the
unmodified official registry crates. Do not enable `secp-oracle`.

```sh
set -eu
w=$(mktemp -d)
mkdir -p "$w/src" "$w/fixtures"
awk '/^\[\[bin\]\]/{exit} {print}' reference/rust-rc3/Cargo.toml > "$w/Cargo.toml"
cp reference/rust-rc3/Cargo.lock "$w/"
printf '%s  %s\n' \
  2b3afdee0a7af6105433c9198d42bc11a57e11584556f2e618a5087b569eade6 "$w/Cargo.lock" \
  a5115b4a5009a564984bc41e69313518c03331a2892c691f161ffcd02b4691fe reference/rust/src/bin/bfa_history.rs \
  e0ee7e8a3a22b10786f13d470d214ba9d51ea67e23d34c9ba6241243fdc07f93 testvectors/rc2/bfa-example.rgba \
  | shasum -a 256 -c
cp testvectors/rc2/bfa-example.rgba "$w/fixtures/"
python3 - "$w/src/main.rs" <<'PY'
from pathlib import Path
import sys
src = Path("reference/rust/src/bin/bfa_history.rs").read_text()
line = '        .add_metadata("beforeBlock",BlockNumber::from(10u64)).unwrap()\n'
assert src.count(line) == 1
assert src.count("\nfn main() {") == 1
Path(sys.argv[1]).write_text(src.replace(line, "").replace("\nfn main() {", "\nfn original_main() {") + """
fn main() {
    use rgbstd::schema::MetaType;
    use rgbstd::validation::{Failure, ValidationError};
    let root = PathBuf::from(std::env::args_os().nth(1).unwrap());
    let c = Contract::from_ascii_armored_str(&fs::read_to_string(root.join("bfa-example.rgba")).unwrap()).unwrap();
    let (transfer, op, _) = make_history(&c, 100, 0);
    let file = root.join("bfa_missing_metadata.rgb");
    transfer.save_file(&file).unwrap();
    let cfg = ValidationConfig { chain_net: ChainNet::BitcoinTestnet4, ..Default::default() };
    let rules = BridgedFungibleAsset::schema_rules();
    match Transfer::load_file(&file).unwrap().validate_deterministic(&rules, &cfg) {
        Err(ValidationError::InvalidConsignment(Failure::SchemaNoMetadata(id, ty))) => {
            assert_eq!(id, op);
            assert_eq!(ty, MetaType::with(1003));
            println!("BFA: SchemaNoMetadata(1003) at {id}");
        }
        result => panic!("unexpected BFA result: {result:?}"),
    }
}
""")
PY
cargo run --locked --offline -j2 --manifest-path "$w/Cargo.toml" --target-dir "${CARGO_TARGET_DIR:-$w/target}" -- "$w/fixtures"
cmp "$w/fixtures/bfa_missing_metadata.rgb" testvectors/rc3/bfa_missing_metadata.rgb
go test -count=1 -run '^TestRC3BFAMissingMetadata$' ./consignment
```
