# IFA anchored history fixtures (offline)

These are **generated histories**, not history files distributed by RGB.
Their input is the original revealed inflation-right seal from
`rgb-schemas 0.11.2-rc.3/test/ifa-example.rgb` at
[`e51bc3ff`](https://github.com/rgb-protocol/rgb-schemas/blob/e51bc3fffae40410e23111ebc129029b76cb5fd3/test/ifa-example.rgb).
The source fixture is identical to the existing
`testvectors/rc2/upstream/ifa-example.rgb` (SHA-256
`84a5523aa982b46de3c5ffe8c0e28ca3016391a4de979f9fe91ac067395d1201`).
The generator uses official IFA rules, transfer builders, PSBT Opret
commitments and the deterministic Rust validator.

| Generated file | Transition sequence | Rust rc.3 result | SHA-256 |
| --- | --- | --- | --- |
| `ifa_inflate_transfer.rgb` | Spend 50,000 rights; issue 10,000 assets and retain 40,000 rights; transfer the 10,000 assets | pending, 2 witnesses and 0 claims | `320bfaa0b814ff678aa6762c4f028124f7734a3953e8b6333f3c7481a1dde4f1` |
| `ifa_rights_burn.rgb` | Same inflation; transfer the 40,000 remaining rights; burn those rights only | pending, 3 witnesses and 0 claims | `2b7e5fb205c2e67e1d2783e6ba247d4e8e86c9ffe17d40b402b9ebc3af8e1f35` |
| `ifa_bad_allowance.rgb` | Declare and allocate 40,001 remaining rights despite issuing 10,000 assets from 50,000 rights | ScriptFailure, code 31 | `8812376af8ba1dd8e30e39b359cf2bd83d301f0a32bc4d19dae6189a972c9387` |
| `ifa_bad_burn_zero.rgb` | Spend 40,000 transferred rights with an explicit burned-inflation value of zero | ScriptFailure, code 40 | `4fe8ca84d1d8846d2a6c5793de159d12cfe887e766dff255e264486fcc1a0db3` |

The rights-only burn has no burned-asset global and spends no assets. It
exercises the official missing-global branch for assets and the explicit
amount branch for inflation rights in the same script. The explicit zero
negative reports 40, not 41: the script sets `BURN_MISMATCH` before reading
and checking a present amount.

Go round-trips the four files byte-for-byte, agrees on the outcomes, and
matches the ordered operation IDs and positive pending witness IDs. Go
executes the fixed IFA scripts at this entry point. These
tests do not sign or resolve any Bitcoin witness, fetch the reject list,
check final owned state, or exercise IFA link transitions.

Reproduce from the repository root with the populated Cargo cache. Use the
existing `reference/rust-rc3/Cargo.lock` (SHA-256
`2b3afdee0a7af6105433c9198d42bc11a57e11584556f2e618a5087b569eade6`)
with default features, not `secp-oracle`. An existing `CARGO_TARGET_DIR`
can be reused as a build cache.

```sh
set -e
w=$(mktemp -d)
mkdir -p "$w/src" "$w/fixtures"
awk '/^\[\[bin\]\]/{exit} {print}' reference/rust-rc3/Cargo.toml > "$w/Cargo.toml"
cp reference/rust-rc3/Cargo.lock "$w/"
cp testvectors/rc3/ifa_inflate_transfer.rs "$w/src/main.rs"
cp testvectors/rc2/upstream/ifa-example.rgb "$w/fixtures/"
cargo run --frozen -j2 --manifest-path "$w/Cargo.toml" --target-dir "${CARGO_TARGET_DIR:-$w/target}" -- "$w/fixtures"
for name in ifa_inflate_transfer ifa_rights_burn ifa_bad_allowance ifa_bad_burn_zero; do
  cmp "$w/fixtures/$name.rgb" "testvectors/rc3/$name.rgb"
done
go test -count=1 -run '^TestRC3IFAAnchoredHistory$' -v ./consignment
```
