//! Offline, generated fixtures; see cfa_transfer.md. Not a published transfer.
use bitcoin::{
    absolute, transaction, Amount as Sats, Psbt, ScriptBuf, Sequence, Transaction, TxIn, TxOut,
    Witness,
};
use psrgbt::{RgbOutExt, RgbPsbtExt};
use rgbcore::{dbc::Anchor, Operation, Vout};
use rgbstd::containers::{
    BuilderSeal, ConsignmentExt, FileContent, Transfer, ValidContract, WitnessBundle,
};
use rgbstd::contract::{AllocatedState, IssuerWrapper, TransitionBuilder};
use rgbstd::txout::{CloseMethod, TxoSeal};
use rgbstd::validation::{Failure, ValidationConfig, ValidationError};
use rgbstd::{AssignmentType, ChainNet, GraphSeal, Opout};
use schemata::CollectibleFungibleAsset;
use std::{env, path::PathBuf};

fn main() {
    let root = PathBuf::from(env::args_os().nth(1).expect("fixture directory"));
    let contract = ValidContract::load_file(root.join("rc2/upstream/cfa-example.rgb"))
        .unwrap()
        .into_consignment();
    let rules = CollectibleFungibleAsset::schema_rules();
    assert_eq!(contract.schema_id(), rules.schema_id());
    let owner = AssignmentType::with(4000);
    let assignments = contract.genesis.assignments_by_type(owner).unwrap();
    let state = assignments.as_fungible().first().unwrap().state;
    assert_eq!(state.as_u64(), 100_000);
    let seal = assignments.revealed_seal_at(0).unwrap().unwrap();
    let cfg = ValidationConfig {
        chain_net: ChainNet::BitcoinTestnet4,
        ..Default::default()
    };

    for (name, change) in [("cfa_transfer", 40_000u64), ("cfa_zero", 0)] {
        let recipient = GraphSeal::with_blinded_vout(Vout::from_u32(1), 101);
        let change_seal = GraphSeal::with_blinded_vout(Vout::from_u32(2), 102);
        let transition = TransitionBuilder::named_transition(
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
            BuilderSeal::Concealed(recipient.to_secret_seal()),
            state.as_u64() - change,
        )
        .unwrap()
        .add_fungible_state("assetOwner", BuilderSeal::Revealed(change_seal), change)
        .unwrap()
        .set_nonce(42)
        .complete_transition()
        .unwrap();
        let id = transition.id();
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
        let verdict = transfer.clone().validate_deterministic(&rules, &cfg);
        if change == 0 {
            assert!(matches!(verdict, Err(ValidationError::InvalidConsignment(
                Failure::ScriptFailure(op, Some(0), None)
            )) if op == id));
            println!("{name}: {id}, expected ScriptFailure(0)");
        } else {
            let mut pending = verdict.unwrap();
            assert_eq!(pending.pending().unresolved_witnesses().count(), 1);
            println!("{name}: {id}, deterministic pass (one unresolved witness)");
        }
        transfer
            .save_file(root.join(format!("rc3/{name}.rgb")))
            .unwrap();
    }
}
