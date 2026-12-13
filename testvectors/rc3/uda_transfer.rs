// Generated offline transfers spending the original published UDA genesis.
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
use rgbstd::{Allocation, AssignmentType, ChainNet, GraphSeal, Opout};
use schemata::{UniqueDigitalAsset, ERRNO_NON_EQUAL_IN_OUT, ERRNO_NON_FRACTIONAL};
use std::{env, path::PathBuf};

fn main() {
    let root = PathBuf::from(env::args_os().nth(1).expect("fixture directory"));
    let contract = ValidContract::load_file(root.join("uda-example.rgb"))
        .unwrap()
        .into_consignment();
    let rules = UniqueDigitalAsset::schema_rules();
    assert_eq!(contract.schema_id(), rules.schema_id());
    let owner = AssignmentType::with(4000);
    let assignments = contract.genesis.assignments_by_type(owner).unwrap();
    let state = assignments
        .as_structured()
        .first()
        .unwrap()
        .state
        .as_unconfined();
    assert_eq!(&state[..12], &[2, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0]);
    let input = assignments
        .revealed_seal_at(0)
        .unwrap()
        .unwrap()
        .outpoint()
        .unwrap();
    let cfg = ValidationConfig {
        chain_net: ChainNet::BitcoinTestnet4,
        ..Default::default()
    };

    for (name, index, fraction, expect_error) in [
        ("uda_transfer", 2u32, 1u64, None),
        ("uda_bad_token", 3, 1, Some(ERRNO_NON_EQUAL_IN_OUT)),
        ("uda_bad_fraction", 2, 2, Some(ERRNO_NON_FRACTIONAL)),
    ] {
        let recipient = GraphSeal::with_blinded_vout(Vout::from_u32(1), 101);
        let transition = TransitionBuilder::named_transition(
            contract.contract_id(),
            rules.schema().clone(),
            "transfer",
            rules.types().clone(),
        )
        .unwrap()
        .add_input(
            Opout::new(contract.genesis.id(), owner, 0),
            AllocatedState::Data(assignments.as_structured().first().unwrap().state.clone()),
        )
        .unwrap()
        .add_data(
            "assetOwner",
            BuilderSeal::Revealed(recipient),
            Allocation::with(index, fraction),
        )
        .unwrap()
        .set_nonce(42)
        .complete_transition()
        .unwrap();
        let opid = transition.id();

        let tx = Transaction {
            version: transaction::Version::TWO,
            lock_time: absolute::LockTime::ZERO,
            input: vec![TxIn {
                previous_output: input,
                script_sig: ScriptBuf::new(),
                sequence: Sequence::ENABLE_RBF_NO_LOCKTIME,
                witness: Witness::default(),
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
        match expect_error {
            None => {
                let mut pending = verdict.expect("valid UDA transfer must reach pending witness");
                let witnesses: Vec<_> = pending.pending().unresolved_witnesses().collect();
                assert_eq!(witnesses.len(), 1);
                assert_eq!(pending.pending().unresolved_claims().count(), 0);
                println!("{name}: contract={}, schema={}, input={input}, opid={opid}, pending_witness={:?}",
                    transfer.contract_id(), transfer.schema_id(), witnesses[0]);
            }
            Some(code) => {
                let Err(ValidationError::InvalidConsignment(Failure::ScriptFailure(
                    failed_op,
                    Some(errno),
                    None,
                ))) = verdict
                else {
                    panic!("{name}: expected ScriptFailure, got {verdict:?}")
                };
                assert_eq!(failed_op, opid);
                assert_eq!(errno, code);
                println!("{name}: opid={opid}, ScriptFailure errno={errno}");
            }
        }
        transfer
            .save_file(root.join(format!("{name}.rgb")))
            .unwrap();
    }
}
