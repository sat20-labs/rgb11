// Offline history oracle against the exact 0.11.2-rc.2 dependencies in Cargo.toml.
// The input is an SDK-generated test consignment, never a live wallet.
use armor::AsciiArmor;
use bitcoin::{Transaction, Txid};
use rgbstd::containers::{ConsignmentExt, Transfer};
use rgbstd::validation::{ResolveWitness, ValidationConfig, WitnessResolverError, WitnessStatus};
use rgbstd::vm::{WitnessOrd, WitnessPos};
use rgbstd::ChainNet;
use rgbstd::contract::IssuerWrapper;
use schemata::{NonInflatableAsset, InflatableFungibleAsset, CollectibleFungibleAsset, UniqueDigitalAsset, BridgedFungibleAsset};
use std::{collections::BTreeMap, env, fs, num::NonZeroU32, path::Path, str::FromStr};

struct Resolver {
    txs: BTreeMap<Txid, Transaction>,
    mode: String,
    chain: ChainNet,
}
impl ResolveWitness for Resolver {
    fn resolve_witness(&self, id: Txid) -> Result<WitnessStatus, WitnessResolverError> {
        if self.mode == "unresolved" {
            return Ok(WitnessStatus::Unresolved);
        }
        let tx = self.txs.get(&id).expect("fixture witness").clone();
        let ord = if self.mode == "archived" {
            WitnessOrd::Archived
        } else {
            WitnessOrd::Mined(
                WitnessPos::bitcoin(NonZeroU32::new(100).unwrap(), 1700000000).unwrap(),
            )
        };
        Ok(WitnessStatus::Resolved(tx, ord))
    }
    fn check_chain_net(&self, chain: ChainNet) -> Result<(), WitnessResolverError> {
        if chain == self.chain { Ok(()) } else { Err(WitnessResolverError::WrongChainNet) }
    }
}
fn main() {
    let args: Vec<_> = env::args().collect();
    let path = Path::new(&args[1]);
    let transfer = Transfer::from_ascii_armored_str(&fs::read_to_string(path).unwrap()).unwrap();
    let mode = args.get(2).cloned().unwrap_or_else(|| "mined".into());
    let txs = transfer
        .bundled_witnesses()
        .map(|b| {
            let id = b.witness_id();
            let raw = fs::read(path.parent().unwrap().join(format!("{id}.tx"))).unwrap();
            let tx: Transaction = bitcoin::consensus::deserialize(&raw).unwrap();
            assert_eq!(tx.compute_txid(), id);
            (id, tx)
        })
        .collect();
    // The test evidence network is explicit, never inferred from untrusted consignment bytes.
    let expected_chain = ChainNet::from_str(args.get(3).map(String::as_str).unwrap_or("tb4")).unwrap();
    let config = ValidationConfig {
        chain_net: expected_chain,
        ..Default::default()
    };
    let rules = [NonInflatableAsset::schema_rules(), InflatableFungibleAsset::schema_rules(), CollectibleFungibleAsset::schema_rules(), UniqueDigitalAsset::schema_rules(), BridgedFungibleAsset::schema_rules()].into_iter().find(|r| r.schema_id() == transfer.schema_id()).expect("frozen schema");
    let result = transfer.validate(
        &rules,
        &Resolver {
            txs,
            mode: mode.clone(),
            chain: config.chain_net,
        },
        &config,
    );
    let valid = result.is_ok();
    println!(
        "{}",
        serde_json::json!({"file": path.file_name().unwrap().to_str(), "mode": mode, "valid": valid, "error": result.err().map(|e| format!("{e:?}"))})
    );
    assert_eq!(valid, mode == "mined");
}
