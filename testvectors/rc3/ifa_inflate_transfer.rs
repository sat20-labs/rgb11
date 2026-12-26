// Generated IFA transfers spending the original published IFA genesis.
// Uses the default feature set of the locked RGB crates.
use bitcoin::{
    absolute, transaction, Amount as Sats, OutPoint, Psbt, ScriptBuf, Sequence, Transaction, TxIn,
    TxOut, Witness,
};
use psrgbt::{RgbOutExt, RgbPsbtExt};
use rgbcore::{dbc::Anchor, Operation, Transition, Vout};
use rgbstd::containers::{
    BuilderSeal, ConsignmentExt, Contract, FileContent, Transfer, ValidContract, WitnessBundle,
};
use rgbstd::contract::{AllocatedState, IssuerWrapper, TransitionBuilder};
use rgbstd::txout::{CloseMethod, TxoSeal};
use rgbstd::validation::{Failure, ValidationConfig, ValidationError};
use rgbstd::{Amount, ChainNet, GraphSeal, OpId, Opout};
use schemata::{
    InflatableFungibleAsset, ERRNO_BURN_MISMATCH, ERRNO_INFLATION_EXCEEDS_ALLOWANCE, OS_ASSET,
    OS_INFLATION,
};
use std::path::Path;

const ISSUED: u64 = 10_000;
const REMAINING: u64 = 40_000;

fn carrier(
    contract: &Contract,
    transition: Transition,
    input: OutPoint,
    outputs: usize,
) -> WitnessBundle {
    let tx = Transaction {
        version: transaction::Version::TWO,
        lock_time: absolute::LockTime::ZERO,
        input: vec![TxIn {
            previous_output: input,
            script_sig: ScriptBuf::new(),
            sequence: Sequence::ENABLE_RBF_NO_LOCKTIME,
            witness: Witness::new(),
        }],
        output: std::iter::once(TxOut {
            value: Sats::ZERO,
            script_pubkey: ScriptBuf::from_hex("6a").unwrap(),
        })
        .chain((0..outputs).map(|_| TxOut {
            value: Sats::from_sat(546),
            script_pubkey:
                ScriptBuf::from_hex("00141111111111111111111111111111111111111111").unwrap(),
        }))
        .collect(),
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
    WitnessBundle::with(witness.tx, Anchor::new(path, witness.dbc_proof), bundle)
}

fn amount_state(amount: u64) -> AllocatedState {
    AllocatedState::Amount(Amount::from(amount).into())
}

fn genesis_inflate(contract: &Contract, remaining: u64, with_metadata: bool) -> (OpId, WitnessBundle) {
    let rules = InflatableFungibleAsset::schema_rules();
    let assignments = contract.genesis.assignments_by_type(OS_INFLATION).unwrap();
    let rights = assignments.as_fungible().first().unwrap().state;
    assert_eq!(rights.as_u64(), 50_000);
    let input = assignments
        .revealed_seal_at(0)
        .unwrap()
        .unwrap()
        .outpoint()
        .unwrap();
    let tx = TransitionBuilder::named_transition(
        contract.contract_id(),
        rules.schema().clone(),
        "inflate",
        rules.types().clone(),
    )
    .unwrap()
    .add_input(
        Opout::new(contract.genesis.id(), OS_INFLATION, 0),
        AllocatedState::Amount(rights),
    )
    .unwrap()
    .add_global_state("issuedSupply", Amount::from(ISSUED))
    .unwrap();
    let tx = if with_metadata {
        tx.add_metadata("allowedInflation", Amount::from(remaining)).unwrap()
    } else {
        tx
    };
    let tx = tx.add_fungible_state(
        "assetOwner",
        BuilderSeal::Revealed(GraphSeal::with_blinded_vout(Vout::from_u32(1), 101)),
        ISSUED,
    )
    .unwrap()
    .add_fungible_state(
        "inflationAllowance",
        BuilderSeal::Revealed(GraphSeal::with_blinded_vout(Vout::from_u32(2), 102)),
        remaining,
    )
    .unwrap()
    .set_nonce(41)
    .complete_transition()
    .unwrap();
    (tx.id(), carrier(contract, tx, input, 2))
}

fn transfer_output(
    contract: &Contract,
    inflate_op: OpId,
    inflate: &WitnessBundle,
    move_rights: bool,
) -> (OpId, WitnessBundle) {
    let rules = InflatableFungibleAsset::schema_rules();
    let (name, assignment_name, assignment, amount, vout) = if move_rights {
        (
            "transferInflation",
            "inflationAllowance",
            OS_INFLATION,
            REMAINING,
            2,
        )
    } else {
        ("transfer", "assetOwner", OS_ASSET, ISSUED, 1)
    };
    let tx = TransitionBuilder::named_transition(
        contract.contract_id(),
        rules.schema().clone(),
        name,
        rules.types().clone(),
    )
    .unwrap()
    .add_input(Opout::new(inflate_op, assignment, 0), amount_state(amount))
    .unwrap()
    .add_fungible_state(
        assignment_name,
        BuilderSeal::Revealed(GraphSeal::with_blinded_vout(Vout::from_u32(1), 103)),
        amount,
    )
    .unwrap()
    .set_nonce(42)
    .complete_transition()
    .unwrap();
    (
        tx.id(),
        carrier(contract, tx, OutPoint::new(inflate.witness_id(), vout), 1),
    )
}

fn burn_rights(
    contract: &Contract,
    transfer_op: OpId,
    rights: &WitnessBundle,
    declared: u64,
) -> (OpId, WitnessBundle) {
    let rules = InflatableFungibleAsset::schema_rules();
    // No burnedAsset global and no asset input: the asset branch must take the
    // CNG/IFZ/JIF path. The inflation branch has an explicit burnedInflation.
    let tx = TransitionBuilder::named_transition(
        contract.contract_id(),
        rules.schema().clone(),
        "burn",
        rules.types().clone(),
    )
    .unwrap()
    .add_input(
        Opout::new(transfer_op, OS_INFLATION, 0),
        amount_state(REMAINING),
    )
    .unwrap()
    .add_global_state("burnedInflation", Amount::from(declared))
    .unwrap()
    .set_nonce(43)
    .complete_transition()
    .unwrap();
    (
        tx.id(),
        carrier(contract, tx, OutPoint::new(rights.witness_id(), 1), 1),
    )
}

fn check(
    root: &Path,
    contract: &Contract,
    name: &str,
    bundles: Vec<(OpId, WitnessBundle)>,
    errno: Option<u8>,
) {
    let rules = InflatableFungibleAsset::schema_rules();
    let cfg = ValidationConfig {
        chain_net: ChainNet::BitcoinTestnet4,
        ..Default::default()
    };
    let mut transfer = Transfer {
        version: contract.version,
        transfer: true,
        genesis: contract.genesis.clone(),
        bundles: Default::default(),
    };
    let (ops, witnesses): (Vec<_>, Vec<_>) = bundles
        .iter()
        .map(|(op, bundle)| (op.to_string(), bundle.witness_id().to_string()))
        .unzip();
    let offending_op = bundles.last().unwrap().0;
    for (_, bundle) in bundles {
        transfer.bundles.push(bundle).unwrap();
    }

    let verdict = transfer.clone().validate_deterministic(&rules, &cfg);
    if let Some(code) = errno {
        let Err(ValidationError::InvalidConsignment(Failure::ScriptFailure(
            failed_op,
            Some(got),
            None,
        ))) = verdict
        else {
            panic!("{name}: expected ScriptFailure, got {verdict:?}");
        };
        assert_eq!(failed_op, offending_op);
        assert_eq!(got, code);
        println!("{name}: ops={ops:?}, witnesses={witnesses:?}, ScriptFailure errno={got}");
    } else {
        let mut pending = verdict.expect("valid IFA history must reach pending witnesses");
        assert_eq!(pending.pending().unresolved_witnesses().count(), ops.len());
        assert_eq!(pending.pending().unresolved_claims().count(), 0);
        println!("{name}: ops={ops:?}, pending witnesses={witnesses:?}, claims=0");
    }
    transfer
        .save_file(root.join(format!("{name}.rgb")))
        .unwrap();
}

fn main() {
    let dir = std::path::PathBuf::from(std::env::args_os().nth(1).expect("fixture directory"));
    let source = if cfg!(feature = "rc4") { dir.join("upstream") } else { dir.clone() };
    let contract = ValidContract::load_file(source.join("ifa-example.rgb"))
        .unwrap()
        .into_consignment();
    assert_eq!(
        contract.schema_id(),
        InflatableFungibleAsset::schema_rules().schema_id()
    );
    println!(
        "published genesis: contract={}, schema={}",
        contract.contract_id(),
        contract.schema_id()
    );

    let (id, bundle) = genesis_inflate(&contract, REMAINING, false);
    let mut missing = Transfer {
        version: contract.version, transfer: true,
        genesis: contract.genesis.clone(), bundles: Default::default(),
    };
    missing.bundles.push(bundle).unwrap();
    missing.save_file(dir.join("ifa_missing_metadata.rgb")).unwrap();
    let cfg = ValidationConfig { chain_net: ChainNet::BitcoinTestnet4, ..Default::default() };
    let rules = InflatableFungibleAsset::schema_rules();
    assert!(matches!(missing.validate_deterministic(&rules, &cfg),
        Err(ValidationError::InvalidConsignment(Failure::SchemaNoMetadata(op, ty)))
        if op == id && ty == rgbstd::schema::MetaType::with(1000)));
    let (op, inflate) = genesis_inflate(&contract, REMAINING, true);
    let send = transfer_output(&contract, op, &inflate, false);
    check(
        &dir,
        &contract,
        "ifa_inflate_transfer",
        vec![(op, inflate.clone()), send],
        None,
    );

    let (rights_op, rights) = transfer_output(&contract, op, &inflate, true);
    let burn = burn_rights(&contract, rights_op, &rights, REMAINING);
    check(
        &dir,
        &contract,
        "ifa_rights_burn",
        vec![(op, inflate.clone()), (rights_op, rights.clone()), burn],
        None,
    );

    let wrong_inflate = genesis_inflate(&contract, REMAINING + 1, true);
    check(
        &dir,
        &contract,
        "ifa_bad_allowance",
        vec![wrong_inflate],
        Some(ERRNO_INFLATION_EXCEEDS_ALLOWANCE),
    );

    // The official explicit-zero path sets BURN_MISMATCH before checking the value.
    let wrong_burn = burn_rights(&contract, rights_op, &rights, 0);
    check(
        &dir,
        &contract,
        "ifa_bad_burn_zero",
        vec![(op, inflate), (rights_op, rights), wrong_burn],
        Some(ERRNO_BURN_MISMATCH),
    );
}
