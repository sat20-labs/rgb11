# PFA rc.3 offline transfer fixtures

These are **generated fixtures**, not files published by the RGB project.
`pfa_transfer.rs` uses the unmodified `0.11.2-rc.3` crates to issue a PFA
contract, build an RGB transition, anchor it with an OP_RETURN PSBT commitment,
and validate the serialized transfer. The issuer key is a public, hard-coded
test dummy. The genesis seal uses a fabricated outpoint. No real wallet,
Bitcoin input signing, chain access, or broadcast is involved.

All transfers assign 100,000 units to a concealed receiver (60,000) and
revealed change (40,000). They differ only in the PFA transition signature,
which is not part of the OpId commitment. The invalid signature uses the
correct issuer and a digest with one bit flipped. The shared OpId, BundleId
and witness txid ensure the negative cases reach the signature check, rather
than failing on an invalid anchor or changed amount.

| Fixture | Official deterministic result | SHA-256 |
| --- | --- | --- |
| pfa_signed.rgb | Pass, 1 unresolved witness | `10ce6d459a34462c79023614543e792e577bbbf253dad6c5dea24916ffb238fe` |
| pfa_missing.rgb | ScriptFailure, code 21 (VTS) | `5966826a91933b49dfa2db5c06933c077ae7c71902ce44daa743e49f67973e08` |
| pfa_wrong_opid.rgb | ScriptFailure, code 21 (VTS) | `9157c91d4f4ac14817a604b62b790c9e77745f288a1ea1c924f71adc92802995` |

The Go validator executes the fixed PFA script and the test requires the
same decisions and exact pending witness. The transfer is not finalized.

## Reproduce

From the repository root with the pinned dependencies cached. The generator
uses the dependencies and features from `reference/rust-rc3/Cargo.toml`
and its unmodified lockfile (SHA-256
`2b3afdee0a7af6105433c9198d42bc11a57e11584556f2e618a5087b569eade6`).
The `secp-oracle` feature is not enabled. The official `rgb-schemas` and
`rgb-consensus` crate revisions are
`e51bc3fffae40410e23111ebc129029b76cb5fd3` and
`af951d80890258cbecaafa15bcd81c7c323fe70d`, respectively.

```sh
w=$(mktemp -d)
mkdir -p "$w/src" "$w/vectors"
awk '/^\[\[bin\]\]/{exit} {print}' reference/rust-rc3/Cargo.toml > "$w/Cargo.toml"
cp reference/rust-rc3/Cargo.lock "$w/"
cp testvectors/rc3/pfa_transfer.rs "$w/src/main.rs"
cargo run --locked --offline --manifest-path "$w/Cargo.toml" --target-dir "$w/target" -- "$w/vectors"
for name in signed missing wrong_opid; do
  cmp "$w/vectors/pfa_${name}.rgb" "testvectors/rc3/pfa_${name}.rgb" || exit 1
done
go test -count=1 -run '^TestRC3PFAAnchoredTransfer$' -v ./consignment
```
