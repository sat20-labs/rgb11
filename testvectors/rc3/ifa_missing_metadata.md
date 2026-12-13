# IFA rc.3 required inflation metadata

`ifa_missing_metadata.rgb` is generated with the pinned official Rust libraries,
not distributed by RGB. It uses the published IFA genesis and the existing
`ifa_inflate_transfer.rs::genesis_inflate` builder. Only
`allowedInflation` (metadata type 1000) is omitted. The operation, bundle
and OP_RETURN anchor are built from that transition, not patched in an
already serialized transfer. No Bitcoin transaction was signed or broadcast.

- File SHA-256: `38364912b14983bf6cf4e3b3319c53872f941ce209d1690146c7c4379fc91a3a`
- OpId: `cfc8f009d9d6eb7c1ca3dd91c0a40d386cf0afecd27340dc1e1db17df5fa4367`
- Bitcoin witness TxID: `2931f35d547f71462b2aa10a89514154a470552d38bf71d02d1c094e0c9bb9a7`

The official builder and file decoder accept the encoding. The deterministic
validator returns `SchemaNoMetadata(1000)` before running the script. The Go
test checks the corresponding structure error and no pending result. A
present zero allowance is not the same as a missing metadata entry.

Official source: [the required metadata rule][logic] and
[the IFA inflate schema][ifa]. For the valid IFA input and prior tests,
see [anchored IFA histories](ifa_inflate_transfer.md).

[logic]: https://github.com/rgb-protocol/rgb-consensus/blob/af951d80890258cbecaafa15bcd81c7c323fe70d/src/validation/logic.rs#L287-L326
[ifa]: https://github.com/rgb-protocol/rgb-schemas/blob/e51bc3fffae40410e23111ebc129029b76cb5fd3/src/ifa.rs#L378-L393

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
  fd16c14bd8e7a6b84655113438ac17da74def699b0e7c5e97c20217cc7d15886 testvectors/rc3/ifa_inflate_transfer.rs \
  84a5523aa982b46de3c5ffe8c0e28ca3016391a4de979f9fe91ac067395d1201 testvectors/rc2/upstream/ifa-example.rgb \
  | shasum -a 256 -c
cp testvectors/rc2/upstream/ifa-example.rgb "$w/fixtures/"
python3 - "$w/src/main.rs" <<'PY'
from pathlib import Path
import sys
src = Path("testvectors/rc3/ifa_inflate_transfer.rs").read_text()
line = '    .add_metadata("allowedInflation", Amount::from(remaining))\n    .unwrap()\n'
assert src.count(line) == 1
assert src.count("\nfn main() {") == 1
Path(sys.argv[1]).write_text(src.replace(line, "").replace("\nfn main() {", "\nfn original_main() {") + """
fn main() {
    let root = std::path::PathBuf::from(std::env::args_os().nth(1).unwrap());
    let c = ValidContract::load_file(root.join("ifa-example.rgb")).unwrap().into_consignment();
    let (op, bundle) = genesis_inflate(&c, REMAINING);
    let mut transfer = Transfer { version: c.version, transfer: true, genesis: c.genesis, bundles: Default::default() };
    transfer.bundles.push(bundle).unwrap();
    let file = root.join("ifa_missing_metadata.rgb");
    transfer.save_file(&file).unwrap();
    let cfg = ValidationConfig { chain_net: ChainNet::BitcoinTestnet4, ..Default::default() };
    let rules = InflatableFungibleAsset::schema_rules();
    match Transfer::load_file(&file).unwrap().validate_deterministic(&rules, &cfg) {
        Err(ValidationError::InvalidConsignment(Failure::SchemaNoMetadata(id, ty))) => {
            assert_eq!(id, op);
            assert_eq!(ty, rgbstd::schema::MetaType::with(1000));
            println!("IFA: SchemaNoMetadata(1000) at {id}");
        }
        result => panic!("unexpected IFA result: {result:?}"),
    }
}
""")
PY
cargo run --locked --offline -j2 --manifest-path "$w/Cargo.toml" --target-dir "${CARGO_TARGET_DIR:-$w/target}" -- "$w/fixtures"
cmp "$w/fixtures/ifa_missing_metadata.rgb" testvectors/rc3/ifa_missing_metadata.rgb
go test -count=1 -run '^TestRC3IFAMissingMetadata$' ./consignment
```
