pub mod utils;
use utils::*;

#[test]
fn rust_to_go_live() {
    initialize();
    assert_eq!(*INDEXER.get().unwrap(), Indexer::Electrum);
    let evidence = std::path::PathBuf::from(std::env::var("EVIDENCE_DIR").unwrap());
    let mut wlt_1 = BpTestWallet::with_descriptor(&DescriptorType::Wpkh);
    let mut wlt_2 = BpTestWallet::with_descriptor(&DescriptorType::Wpkh);

    let issued_supply = 600;
    let contract_id = wlt_1.issue_nia(issued_supply, None);
    let schema_id = wlt_1.schema_id(contract_id);
    let (_, tx_1) = wlt_1.send(&mut wlt_2, TransferType::Blinded, contract_id, 400, 1000, None);
    let witness_1 = txid_bp_to_bitcoin(tx_1.txid());
    let core_resolver = wlt_2.get_bitcoind_resolver();
    wlt_2.store_spv_proof(witness_1, &core_resolver);

    let proof = core_resolver.resolve_spv_proof(witness_1).unwrap();
    let header = core_resolver.get_block_header(proof.block_height).unwrap();
    proof.validate(witness_1, &header).unwrap();

    // Explicit witness allocation means Go can project the recipient without the Rust wallet's
    // secret seal. The preceding blinded transfer still exercises Rust's stored proof path.
    let invoice = wlt_1.invoice(contract_id, schema_id, 200, InvoiceType::Witness);
    let (consignment, tx_2, _, _) = wlt_2.pay_full(invoice, Some(1000), None, true, None);
    let witness_2 = txid_bp_to_bitcoin(tx_2.txid());
    wlt_2.mine_tx(&witness_2, false);
    assert!(consignment.bundles.iter().find(|wb| wb.witness_id() == witness_1).unwrap().spv_proof.is_some());
    consignment.save_file(evidence.join("rust-to-go-transfer.rgb")).unwrap();
    let fallback = wlt_1.get_bitcoind_resolver();
    let spv_resolver = SpvOnlyResolver::with(&fallback, [witness_1]);
    wlt_1.accept_transfer_custom(consignment, None, &spv_resolver);
    wlt_1.check_allocations(contract_id, AssetSchema::Nia, vec![issued_supply - 400, 200], false);
    let meta = serde_json::json!({
        "contract_id": contract_id.to_string(), "schema_id": schema_id.to_string(),
        "witness_1": witness_1.to_string(), "witness_2": witness_2.to_string(),
        "spv_height": proof.block_height, "rust_wallet_received": 200
    });
    std::fs::write(evidence.join("rust-facts.json"), serde_json::to_vec_pretty(&meta).unwrap()).unwrap();
    println!("Rust export and official wallet accept: {meta}");
}

#[test]
fn go_to_rust_live() {
    initialize();
    assert_eq!(*INDEXER.get().unwrap(), Indexer::Electrum);
    let evidence = std::path::PathBuf::from(std::env::var("EVIDENCE_DIR").unwrap());
    let mut recipient = BpTestWallet::with_descriptor(&DescriptorType::Wpkh);
    let addr = recipient.get_address().to_string();
    let output = std::process::Command::new("./go-interop")
        .arg(&evidence).arg("go-origin").arg(&addr).output().unwrap();
    std::fs::write(evidence.join("go-origin.stdout.txt"), &output.stdout).unwrap();
    std::fs::write(evidence.join("go-origin.stderr.txt"), &output.stderr).unwrap();
    assert!(output.status.success(), "Go harness failed: {}", String::from_utf8_lossy(&output.stderr));
    let meta: serde_json::Value =
        serde_json::from_slice(&std::fs::read(evidence.join("go-origin-facts.json")).unwrap()).unwrap();
    assert_eq!(meta["recipient_address"].as_str(), Some(addr.as_str()));
    let txid = Txid::from_str(meta["txid"].as_str().unwrap()).unwrap();
    let contract_id = ContractId::from_str(meta["contract_id"].as_str().unwrap()).unwrap();
    let consignment = Transfer::load_file(evidence.join("go-origin-transfer.rgb")).unwrap();
    assert_eq!(consignment.contract_id(), contract_id);
    assert_eq!(consignment.bundles.len(), 1);
    assert_eq!(consignment.bundles.iter().next().unwrap().witness_id(), txid);
    assert_eq!(consignment.schema_id().to_string(), meta["schema_id"].as_str().unwrap());
    let confirmed_height = (0..50).find_map(|_| {
        let height = recipient.get_tx_height(&txid);
        if height.is_none() {
            std::thread::sleep(Duration::from_millis(200));
        }
        height
    }).expect("Electrum did not index the confirmed Go transaction");
    let core = recipient.get_bitcoind_resolver();
    let proof = core.resolve_spv_proof(txid).unwrap();
    let header = core.get_block_header(proof.block_height).unwrap();
    assert_eq!(proof.block_height.get(), confirmed_height);
    proof.validate(txid, &header).unwrap();
    let status = recipient.accept_transfer_custom(consignment, None, &core);
    assert_eq!(status.validity(), Validity::Valid);
    recipient.check_allocations(contract_id, AssetSchema::Nia, vec![321], false);
    let confirmation = serde_json::json!({
        "contract_id": contract_id.to_string(), "witness": txid.to_string(),
        "height": confirmed_height, "rust_accepted": true, "rust_wallet_received": 321
    });
    std::fs::write(evidence.join("rust-accepted-go.json"), serde_json::to_vec_pretty(&confirmation).unwrap()).unwrap();
    println!("Go origin and official wallet accept: {confirmation}");
}
