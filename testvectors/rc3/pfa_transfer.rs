//! Offline PFA deterministic validation differential, built with the pinned Rust crates.
use bitcoin::{
    absolute,
    secp256k1::{Message, PublicKey, Secp256k1, SecretKey},
    transaction, Amount as Sats, CompressedPublicKey, Psbt, ScriptBuf, Sequence, Transaction, TxIn,
    TxOut, Txid, Witness,
};
use psrgbt::{RgbOutExt, RgbPsbtExt};
use rgbcore::dbc::Anchor;
use rgbstd::containers::{ConsignmentExt, FileContent, Transfer, WitnessBundle};
use rgbstd::contract::{AllocatedState, ContractBuilder, IssuerWrapper, TransitionBuilder};
use rgbstd::invoice::Precision;
use rgbstd::stl::{ContractTerms, RicardianContract};
use rgbstd::txout::{BlindSeal, CloseMethod, TxoSeal};
use rgbstd::validation::{Failure, ValidationConfig, ValidationError};
use rgbstd::{
    Amount, AssignmentType, BuilderSeal, ChainNet, GenesisSeal, GraphSeal, Operation, Opout,
    Signature, Vout,
};
use schemata::{PermissionedFungibleAsset, PFA_SCHEMA_ID};
use std::{env, path::PathBuf, str::FromStr};
use strict_encoding::StrictDumb;

fn main() {
    let root = PathBuf::from(env::args_os().nth(1).expect("fixture output directory"));
    // Public, hard-coded test secret. Do not use it for any actual assets or transactions.
    let secp = Secp256k1::new();
    let issuer_secret = SecretKey::from_slice(&[0x42; 32]).unwrap();
    let issuer_key = CompressedPublicKey(PublicKey::from_secret_key(&secp, &issuer_secret));
    let rules = PermissionedFungibleAsset::schema_rules();
    assert_eq!(rules.schema_id(), PFA_SCHEMA_ID);
    let beneficiary = GenesisSeal::from(BlindSeal::with_blinding(
        Txid::from_str("4444444444444444444444444444444444444444444444444444444444444444").unwrap(),
        1,
        100_001,
    ));
    let terms = ContractTerms {
        text: RicardianContract::default(),
        media: None,
    };
    let input_amount = 100_000u64;
    let chain_net = ChainNet::BitcoinTestnet4;
    let builder = ContractBuilder::with("ssi:anonymous".into(), rules.clone(), chain_net);
    #[cfg(feature = "rc4")]
    let builder = builder
        .add_global_state("ticker", rgbstd::stl::UnicodeTicker::from("PAF")).unwrap()
        .add_global_state("name", rgbstd::stl::Name::from("PFA offline differential")).unwrap()
        .add_global_state("precision", Precision::CentiMicro).unwrap();
    #[cfg(not(feature = "rc4"))]
    let builder = builder.add_global_state("spec", rgbstd::stl::AssetSpec::new(
        "PAF", "PFA offline differential", Precision::CentiMicro)).unwrap();
    let contract = builder
        .add_global_state("terms", terms)
        .unwrap()
        .add_global_state("issuedSupply", Amount::from(input_amount))
        .unwrap()
        .add_global_state("pubkey", issuer_key)
        .unwrap()
        .add_fungible_state("assetOwner", beneficiary, input_amount)
        .unwrap()
        .issue_contract_raw(1_713_261_744)
        .unwrap()
        .into_consignment();
    let cfg = ValidationConfig {
        chain_net,
        ..Default::default()
    };

    let owner = AssignmentType::with(4000);
    let assignments = contract.genesis.assignments_by_type(owner).unwrap();
    let state = assignments.as_fungible().first().unwrap().state;
    assert_eq!(state.as_u64(), input_amount);
    let seal = assignments.revealed_seal_at(0).unwrap().unwrap();
    let receiver = GraphSeal::with_blinded_vout(Vout::from_u32(1), 101);
    let change = GraphSeal::with_blinded_vout(Vout::from_u32(2), 102);
    let unsigned_transition = TransitionBuilder::named_transition(
        contract.contract_id(),
        rules.schema().clone(),
        "transfer",
        rules.types().clone(),
    )
    .unwrap()
    .add_input(
        Opout::new(contract.genesis.id(), owner, 0),
        AllocatedState::Amount(state),
    )
    .unwrap()
    .add_fungible_state(
        "assetOwner",
        BuilderSeal::Concealed(receiver.to_secret_seal()),
        60_000u64,
    )
    .unwrap()
    .add_fungible_state("assetOwner", BuilderSeal::Revealed(change), 40_000u64)
    .unwrap()
    .set_nonce(42)
    .complete_transition()
    .unwrap();
    assert!(unsigned_transition.signature.is_none());
    let opid = unsigned_transition.id();
    let opid_bytes: [u8; 32] = opid.as_slice().try_into().unwrap();
    let valid_message = Message::from_digest(opid_bytes);
    let mut wrong_opid = opid_bytes;
    wrong_opid[0] ^= 1;
    let wrong_message = Message::from_digest(wrong_opid);
    println!(
        "schema={}; contract={}; issuer={issuer_key}; opid={opid}",
        contract.schema_id(),
        contract.contract_id()
    );
    let mut fixed_anchor = None;

    for (name, message) in [
        ("pfa_signed", Some(valid_message)),
        ("pfa_missing", None),
        ("pfa_wrong_opid", Some(wrong_message)),
    ] {
        let mut transition = unsigned_transition.clone();
        if let Some(message) = message {
            let compact = secp
                .sign_ecdsa(&message, &issuer_secret)
                .serialize_compact();
            println!("{name}: signature={}", compact.iter().map(|b| format!("{b:02x}")).collect::<String>());
            let mut signature = Signature::strict_dumb();
            *signature = compact.into();
            transition.signature = Some(signature);
        }
        // The signature is in the wire transition but outside its operation commitment.
        assert_eq!(transition.id(), opid);
        let tx = Transaction {
            version: transaction::Version::TWO,
            lock_time: absolute::LockTime::ZERO,
            input: vec![TxIn {
                previous_output: seal.outpoint().unwrap(),
                script_sig: ScriptBuf::new(),
                sequence: Sequence::ENABLE_RBF_NO_LOCKTIME,
                witness: Witness::new(),
            }],
            output: vec![
                TxOut {
                    value: Sats::ZERO,
                    script_pubkey: ScriptBuf::from_hex("6a").unwrap(),
                },
                TxOut {
                    value: Sats::from_sat(546),
                    script_pubkey: ScriptBuf::from_hex(
                        "00141111111111111111111111111111111111111111",
                    )
                    .unwrap(),
                },
                TxOut {
                    value: Sats::from_sat(546),
                    script_pubkey: ScriptBuf::from_hex(
                        "00142222222222222222222222222222222222222222",
                    )
                    .unwrap(),
                },
            ],
        };
        let mut psbt = Psbt::from_unsigned_tx(tx).unwrap();
        psbt.outputs[0].set_opret_host();
        psbt.outputs[0].set_mpc_entropy(42).unwrap();
        psbt.push_rgb_transition(transition).unwrap();
        psbt.set_rgb_close_method(CloseMethod::OpretFirst);
        psbt.set_as_unmodifiable();
        let fascia = psbt.rgb_commit().unwrap();
        let witness = fascia.seal_witness().clone();
        let bundle = fascia.bundles()[&contract.contract_id()].clone();
        let key = (bundle.bundle_id(), witness.tx.compute_txid());
        if let Some(expected) = fixed_anchor {
            assert_eq!(key, expected, "only PFA signature bytes may differ");
        } else {
            fixed_anchor = Some(key);
        }
        let path = witness
            .mpc_merkle_block
            .into_merkle_proof(contract.contract_id().into())
            .unwrap();
        let anchor = Anchor::new(path, witness.dbc_proof);
        let mut transfer = Transfer {
            version: contract.version,
            transfer: true,
            genesis: contract.genesis.clone(),
            bundles: Default::default(),
        };
        transfer
            .bundles
            .push(WitnessBundle::with(witness.tx, anchor, bundle))
            .unwrap();
        let path = root.join(format!("{name}.rgb"));
        transfer.save_file(&path).unwrap();
        let verdict = Transfer::load_file(&path)
            .unwrap()
            .validate_deterministic(&rules, &cfg);
        match (name, verdict) {
            ("pfa_signed", Ok(mut pending)) => {
                assert_eq!(pending.pending().unresolved_witnesses().count(), 1);
                println!(
                    "{name}: deterministic pass (one unresolved witness); bundle={}; witness={}",
                    key.0, key.1
                );
            }
            (
                "pfa_missing" | "pfa_wrong_opid",
                Err(ValidationError::InvalidConsignment(Failure::ScriptFailure(
                    failed_opid,
                    Some(21),
                    None,
                ))),
            ) => {
                assert_eq!(failed_opid, opid);
                println!(
                    "{name}: ScriptFailure(21 = VTS invalid signature); bundle={}; witness={}",
                    key.0, key.1
                );
            }
            (_, verdict) => panic!("unexpected result for {name}: {:?}", verdict.err()),
        }
    }
}
