// Export rc.4-only fixtures from the pinned rgb-tests and rgb-schemas sources.
use std::{collections::BTreeMap, env, fs, path::PathBuf};

use armor::AsciiArmor;
use bitcoin::{consensus::serialize, Transaction};
use rgbstd::containers::{ConsignmentExt, Contract, UncheckedTransfer};
use rgbstd::contract::IssuerWrapper;
use rgbstd::validation::ValidationConfig;
use rgbstd::ChainNet;
use schemata::{
    BridgedFungibleAsset, InflatableFungibleAsset, PermissionedFungibleAsset, GS_TICKER,
};
use strict_encoding::{StrictEncode, StrictWriter};

fn main() {
    let input = PathBuf::from(env::args_os().nth(1).expect("rgb-tests/tests/fixtures"));
    let output = PathBuf::from(env::args_os().nth(2).expect("output directory"));
    for (kind, rules) in [
        ("ifa", InflatableFungibleAsset::schema_rules()),
        ("bfa", BridgedFungibleAsset::schema_rules()),
        ("pfa", PermissionedFungibleAsset::schema_rules()),
    ] {
        let armor = fs::read_to_string(output.join(format!("{kind}-example.rgba"))).unwrap();
        let mut contract = Contract::from_ascii_armored_str(&armor).unwrap();
        contract.genesis.globals.remove(&GS_TICKER).unwrap();
        let config = ValidationConfig {
            chain_net: contract.genesis.chain_net,
            ..Default::default()
        };
        contract
            .clone()
            .validate_deterministic(&rules, &config)
            .unwrap();
        fs::write(
            output.join(format!("{kind}-no-ticker.rgba")),
            contract.to_ascii_armored_string(),
        )
        .unwrap();
    }

    for scenario in ["A", "B", "C", "D", "E"] {
        let name = format!("consignment_{scenario}");
        let json = fs::File::open(input.join(format!("{name}.json"))).unwrap();
        let transfer = serde_json::from_reader::<_, UncheckedTransfer>(json)
            .unwrap()
            .into_checked()
            .unwrap();
        assert_eq!(transfer.genesis.chain_net, ChainNet::BitcoinRegtest);
        let payload = transfer
            .strict_encode(StrictWriter::in_memory::<16777216>())
            .unwrap()
            .unbox()
            .unconfine();
        assert_eq!(
            payload,
            fs::read(input.join(format!("{name}.rgb"))).unwrap()
        );
        fs::write(output.join(format!("{name}.rgb")), payload).unwrap();
        let mut txs = BTreeMap::new();
        for entry in fs::read_dir(input.join(format!("txs_{scenario}"))).unwrap() {
            let path = entry.unwrap().path();
            let tx: Transaction = serde_json::from_reader(fs::File::open(&path).unwrap()).unwrap();
            let id = tx.compute_txid().to_string();
            assert_eq!(path.file_stem().unwrap().to_str().unwrap(), id);
            let raw = serialize(&tx)
                .iter()
                .map(|b| format!("{b:02x}"))
                .collect::<String>();
            assert!(txs.insert(id, raw).is_none());
        }
        let evidence = serde_json::json!({
            "contract": transfer.contract_id().to_string(), "id": transfer.consignment_id().to_string(), "txs": txs
        });
        fs::write(
            output.join(format!("{name}.json")),
            serde_json::to_vec_pretty(&evidence).unwrap(),
        )
        .unwrap();
    }
}
