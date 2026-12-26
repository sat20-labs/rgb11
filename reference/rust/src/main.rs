use std::collections::BTreeMap;
use std::env;
use std::fs;
use std::str::FromStr;

use armor::AsciiArmor;
use bitcoin::consensus::serialize;
use bitcoin::key::UntweakedPublicKey;
use bitcoin::psbt::raw::ProprietaryKey;
use bitcoin::{absolute, transaction, Amount as BtcAmount, OutPoint, Psbt, ScriptBuf, Sequence, Transaction, TxIn, TxOut, Txid, Witness};
use psrgbt::{RgbOutExt, RgbPropKeyExt, RgbPsbtExt};
use rgbcore::commit_verify::{mpc, CommitId, ConvolveCommit, MerkleHash};
use rgbcore::seals::txout::{ChainBlindSeal, SingleBlindSeal};
use rgbcore::tapret::TapretPathProof;
use rgbcore::{ContractId, Operation, Vout};
use rgbstd::containers::{ConsignmentExt, Contract, Transfer};
use rgbstd::containers::BuilderSeal;
use rgbstd::contract::{AllocatedState, TransitionBuilder};
use rgbstd::invoice::RgbInvoice;
use rgbstd::contract::IssuerWrapper;
use rgbstd::validation::SchemaRules;
use schemata::{NonInflatableAsset, InflatableFungibleAsset, CollectibleFungibleAsset, UniqueDigitalAsset, BridgedFungibleAsset, PermissionedFungibleAsset};
use rgbstd::txout::CloseMethod;
use rgbstd::validation::{ResolveWitness, ValidationConfig, WitnessResolverError, WitnessStatus};
use rgbstd::vm::{WitnessOrd, WitnessPos};
use rgbstd::{Amount, AssignmentType, ChainNet, GraphSeal, Opout};
use strict_encoding::{StrictDeserialize, StrictEncode, StrictSerialize, StrictWriter};

fn hex(data: &[u8]) -> String {
    const CHARS: &[u8; 16] = b"0123456789abcdef";
    let mut out = String::with_capacity(data.len() * 2);
    for byte in data {
        out.push(CHARS[(byte >> 4) as usize] as char);
        out.push(CHARS[(byte & 0x0f) as usize] as char);
    }
    out
}

fn strict_hex<T: StrictEncode>(value: &T) -> String {
	let writer = StrictWriter::in_memory::<1_000_000>();
	let writer = value.strict_encode(writer).unwrap();
	hex(&writer.unbox().unconfine())
}

fn run_inspector() -> bool {
    let args = env::args().collect::<Vec<_>>();
    if args.len() != 3 && args.len() != 4 {
        return false;
    }
    match args[1].as_str() {
        "inspect-contract" => {
            let armored = fs::read_to_string(&args[2]).expect("read contract consignment");
            let contract = Contract::from_ascii_armored_str(&armored)
                .expect("official Rust parser rejected contract consignment");
            struct NoWitness;
            impl ResolveWitness for NoWitness {
                fn resolve_witness(
                    &self,
                    _: rgbstd::Txid,
                ) -> Result<WitnessStatus, WitnessResolverError> {
                    Ok(WitnessStatus::Unresolved)
                }
                fn check_chain_net(&self, _: ChainNet) -> Result<(), WitnessResolverError> {
                    Ok(())
                }
            }
            let validation_config = ValidationConfig {
                chain_net: contract.genesis().chain_net,
                ..Default::default()
            };
            let consensus_valid = contract
                .clone()
                .validate(&trusted_rules(contract.schema_id()), &NoWitness, &validation_config)
                .is_ok();
            println!(
                "{}",
                serde_json::json!({
                    "id": contract.consignment_id().to_string(),
                    "contract_id": contract.contract_id().to_string(),
                    "schema_id": contract.schema_id().to_string(),
                    "chain_net": contract.genesis().chain_net.prefix(),
                    "canonical_roundtrip": contract.to_ascii_armored_string() == armored,
                    "consensus_valid": consensus_valid,
                })
            );
            true
        }
        "inspect-transfer" | "inspect-transfer-payload" => {
            let parsed = if args[1] == "inspect-transfer-payload" {
                Transfer::strict_deserialize_from_file::<{ usize::MAX }>(&args[2])
                    .map_err(|e| e.to_string())
            } else {
                Transfer::from_ascii_armored_str(&fs::read_to_string(&args[2]).unwrap())
                    .map_err(|e| e.to_string())
            };
            let transfer = match parsed {
                Ok(value) => value,
                Err(error) => {
                    println!(
                        "{}",
                        serde_json::json!({"outcome": "invalid", "stage": "decode", "error": error.to_string()})
                    );
                    return true;
                }
            };
            let payload = strict_hex(&transfer);
            let roundtrip = Transfer::from_ascii_armored_str(&transfer.to_ascii_armored_string())
                .map(|value| strict_hex(&value) == payload)
                .unwrap_or(false);
            let mut result = serde_json::json!({
                "id": transfer.consignment_id().to_string(),
                "contract_id": transfer.contract_id().to_string(),
                "schema_id": transfer.schema_id().to_string(),
                "canonical_roundtrip": roundtrip,
                "payload_hex": payload,
            });
            if let Some(path) = args.get(3) {
                let evidence: serde_json::Value =
                    serde_json::from_slice(&fs::read(path).expect("read Bitcoin evidence"))
                        .expect("Bitcoin evidence JSON");
                let actual_chain = ChainNet::from_str(evidence["chain_net"].as_str().expect("evidence chain_net"))
                    .expect("known evidence chain_net");
                let resolver = EvidenceResolver(evidence);
                // The trust root is the frozen official fixture, never the candidate's types.
                let trusted = trusted_rules(transfer.schema_id());
                let config = ValidationConfig {
                    chain_net: actual_chain,
                    ..Default::default()
                };
                match transfer.validate(&trusted, &resolver, &config) {
                    Ok(valid) => {
                        result["outcome"] = "valid".into();
                        result["validation_status"] =
                            format!("{:?}", valid.validation_status()).into();
                    }
                    Err(error) => {
                        result["outcome"] = match &error {
                            rgbstd::validation::ValidationError::ResolverError(_) => {
                                "evidence_error"
                            }
                            _ => "invalid",
                        }
                        .into();
                        result["stage"] = "validate".into();
                        result["error"] = format!("{error:?}").into();
                    }
                }
            }
            println!("{result}");
            true
        }
        "inspect-invoice" => {
            let invoice =
                RgbInvoice::from_str(&args[2]).expect("official Rust parser rejected invoice");
            println!("{}", serde_json::json!({"invoice": invoice.to_string()}));
            true
        }
        _ => false,
    }
}

struct EvidenceResolver(serde_json::Value);

fn trusted_rules(id: rgbstd::SchemaId) -> SchemaRules {
    match id {
        schemata::NIA_SCHEMA_ID => NonInflatableAsset::schema_rules(),
        schemata::IFA_SCHEMA_ID => InflatableFungibleAsset::schema_rules(),
        schemata::CFA_SCHEMA_ID => CollectibleFungibleAsset::schema_rules(),
        schemata::UDA_SCHEMA_ID => UniqueDigitalAsset::schema_rules(),
        schemata::BFA_SCHEMA_ID => BridgedFungibleAsset::schema_rules(),
        schemata::PFA_SCHEMA_ID => PermissionedFungibleAsset::schema_rules(),
        _ => panic!("schema outside frozen oracle catalog"),
    }
}

impl ResolveWitness for EvidenceResolver {
    fn resolve_witness(&self, id: rgbstd::Txid) -> Result<WitnessStatus, WitnessResolverError> {
        let item = self.0["witnesses"]
            .as_array()
            .unwrap()
            .iter()
            .find(|item| item["txid"].as_str() == Some(&id.to_string()))
            .ok_or_else(|| {
                WitnessResolverError::ResolverIssue(Some(id), "missing witness evidence".into())
            })?;
        let state = item["state"].as_str().unwrap();
        if state == "unknown" {
            return Err(WitnessResolverError::ResolverIssue(
                Some(id),
                "witness unresolved".into(),
            ));
        }
        let raw: Vec<u8> = bitcoin::hex::FromHex::from_hex(item["raw_tx"].as_str().unwrap())
            .map_err(|_| WitnessResolverError::InvalidResolverData)?;
        let tx = bitcoin::consensus::deserialize::<bitcoin::Transaction>(&raw)
            .map_err(|_| WitnessResolverError::InvalidResolverData)?;
        let ord = match state {
            "mined" => WitnessOrd::Mined(
                WitnessPos::bitcoin(
                    std::num::NonZeroU32::new(item["height"].as_u64().unwrap() as u32).unwrap(),
                    item["timestamp"].as_i64().unwrap(),
                )
                .unwrap(),
            ),
            "tentative" => WitnessOrd::Tentative,
            "archived" => WitnessOrd::Archived,
            _ => return Err(WitnessResolverError::InvalidResolverData),
        };
        Ok(WitnessStatus::Resolved(tx, ord))
    }
    fn check_chain_net(&self, chain: ChainNet) -> Result<(), WitnessResolverError> {
        if self.0["chain_net"].as_str() == Some(chain.prefix()) {
            Ok(())
        } else {
            Err(WitnessResolverError::WrongChainNet)
        }
    }
}

fn main() {
	if run_inspector() {
		return;
	}
    let mut vectors = BTreeMap::<&str, String>::new();

    let first = mpc::ProtocolId::from([1u8; 32]);
    let second = mpc::ProtocolId::from([9u8; 32]);
    let message_a = mpc::Message::from([0xAA; 32]);
    let mut output = bitcoin::psbt::Output::default();
    output.set_mpc_entropy(0x1122334455667788).unwrap();
    output.set_mpc_message(first, message_a).unwrap();
    output.set_mpc_message(second, mpc::Message::from([0xBB; 32])).unwrap();
    let (commitment, block) = output.mpc_commit().expect("commit both messages");
    let first_proof = block.to_merkle_proof(first).unwrap();
    vectors.insert("mpc_multi_commitment", hex(commitment.as_slice()));
    vectors.insert("mpc_multi_block", strict_hex(&block));
    vectors.insert("mpc_multi_first_proof", strict_hex(&first_proof));
    vectors.insert("mpc_multi_second_proof", strict_hex(&block.to_merkle_proof(second).unwrap()));

    for (key, cofactor) in [
        ("mpc_cofactor_equals_width", 8),
        ("mpc_cofactor_exceeds_width", 9),
    ] {
        let proof: mpc::MerkleProof = serde_json::from_value(serde_json::json!({
            "pos": 0, "cofactor": cofactor, "path": first_proof.as_path(),
        }))
        .expect("decode MPC proof");
        let commitment = proof
            .convolve(first, message_a)
            .expect("convolve cofactor edge case");
        vectors.insert(key, hex(commitment.as_slice()));
    }

    let contract = ContractId::from_str(
        "rgb:Ar4ouaLv-b7f7Dc_-z5EMvtu-FA5KNh1-nlae~jk-8xMBo7E",
    )
    .expect("official contract id vector");
    vectors.insert("contract_id", contract.to_string());
    let txid = Txid::from_str(
        "1f1e1d1c1b1a191817161514131211100f0e0d0c0b0a09080706050403020100",
    )
    .expect("test txid");
    let seal = SingleBlindSeal::with_blinding(
        txid,
        Vout::from_u32(0x11223344),
        0x0102030405060708,
    );
    let writer = StrictWriter::in_memory::<1024>();
    let writer = seal.strict_encode(writer)
        .expect("strict blind seal serialization");
    let strict = writer.unbox().unconfine();
	vectors.insert("blind_seal_strict_hex", hex(&strict));
    vectors.insert("blind_seal_concealed", seal.to_secret_seal().to_string());
	let witness_seal = ChainBlindSeal::with_blinded_vout(7u32, 0x0102030405060708);
	let writer = StrictWriter::in_memory::<1024>();
	let writer = witness_seal
		.strict_encode(writer)
		.expect("strict witness graph seal serialization");
	let strict = writer.unbox().unconfine();
	vectors.insert("graph_seal_strict_hex", hex(&strict));
	vectors.insert(
		"graph_seal_concealed",
		witness_seal.to_secret_seal().to_string(),
	);

	let transfer = Transfer::from_ascii_armored_str(include_str!(
		"../../../testvectors/rc2/armored_transfer.txt"
	))
	.expect("official armored transfer vector");
	vectors.insert("armored_transfer_id", transfer.consignment_id().to_string());
	vectors.insert(
		"armored_transfer_json",
		serde_json::to_string(&transfer).expect("serialize armored transfer"),
	);
	let nia_contract = Contract::from_ascii_armored_str(include_str!(
		"../../../testvectors/rc2/nia-example.rgba"
	))
	.expect("official NIA contract vector");
	let nia_rules = trusted_rules(nia_contract.schema_id());
	let genesis = nia_contract.genesis();
	vectors.insert("nia_contract_id", genesis.contract_id().to_string());
	vectors.insert("nia_contract_consignment_id_hex", hex(nia_contract.consignment_id().as_slice()));
	vectors.insert("nia_genesis_disclose_hash", genesis.disclose_hash().to_string());
	vectors.insert("nia_genesis_disclose_strict_hex", strict_hex(&genesis.disclose()));
	let genesis_assigns = genesis.assignments_by_type(AssignmentType::with(4000)).expect("NIA genesis owner assignment");
	let genesis_seal = genesis_assigns.revealed_seal_at(0).unwrap().unwrap();
	vectors.insert("nia_genesis_graph_seal_strict_hex", strict_hex(&genesis_seal));
	vectors.insert("nia_genesis_graph_seal_secret", genesis_assigns.confidential_seal_at(0).unwrap().to_string());
	vectors.insert("nia_typesystem_id", nia_rules.types().id().to_string());
	vectors.insert("nia_typesystem_id_hex", hex(nia_rules.types().id().as_slice()));
	vectors.insert("nia_script_ids", nia_rules.scripts().values().map(|lib| lib.id().to_string()).collect::<Vec<_>>().join(","));
	vectors.insert("nia_script_ids_hex", nia_rules.scripts().values().map(|lib| hex(lib.id().as_slice())).collect::<Vec<_>>().join(","));
	vectors.insert("nia_schema_id", nia_contract.schema_id().to_string());
	vectors.insert("nia_issuer_hash", hex(genesis.issuer.commit_id().as_slice()));
	vectors.insert("nia_metadata_hash", hex(genesis.metadata.commit_id().as_slice()));
	vectors.insert(
		"nia_globals_root",
		hex(MerkleHash::merklize(&genesis.globals).as_slice()),
	);
	vectors.insert(
		"nia_assignments_root",
		hex(MerkleHash::merklize(&genesis.assignments).as_slice()),
	);

	macro_rules! contract_vectors {
		($prefix:literal, $fixture:literal) => {{
			let contract = Contract::from_ascii_armored_str(include_str!($fixture))
				.expect(concat!("official ", $prefix, " contract vector"));
			let rules = trusted_rules(contract.schema_id());
			let genesis = contract.genesis();
			vectors.insert(concat!($prefix, "_contract_id"), genesis.contract_id().to_string());
			vectors.insert(
				concat!($prefix, "_contract_consignment_id_hex"),
				hex(contract.consignment_id().as_slice()),
			);
			vectors.insert(
				concat!($prefix, "_genesis_disclose_hash"),
				genesis.disclose_hash().to_string(),
			);
			vectors.insert(
				concat!($prefix, "_genesis_disclose_strict_hex"),
				strict_hex(&genesis.disclose()),
			);
			let assignments = genesis
				.assignments_by_type(AssignmentType::with(4000))
				.expect(concat!($prefix, " genesis owner assignment"));
			let seal = assignments.revealed_seal_at(0).unwrap().unwrap();
			vectors.insert(
				concat!($prefix, "_genesis_graph_seal_strict_hex"),
				strict_hex(&seal),
			);
			vectors.insert(
				concat!($prefix, "_genesis_graph_seal_secret"),
				assignments.confidential_seal_at(0).unwrap().to_string(),
			);
			vectors.insert(concat!($prefix, "_typesystem_id"), rules.types().id().to_string());
			vectors.insert(
				concat!($prefix, "_typesystem_id_hex"),
				hex(rules.types().id().as_slice()),
			);
			vectors.insert(
				concat!($prefix, "_script_ids"),
				rules.scripts().values().map(|lib| lib.id().to_string()).collect::<Vec<_>>().join(","),
			);
			vectors.insert(
				concat!($prefix, "_script_ids_hex"),
				rules.scripts().values().map(|lib| hex(lib.id().as_slice())).collect::<Vec<_>>().join(","),
			);
			vectors.insert(concat!($prefix, "_schema_id"), contract.schema_id().to_string());
			(contract, rules)
		}};
	}

	#[cfg(feature = "rc4")]
	let (ifa_contract, ifa_rules) = contract_vectors!("ifa", "../../../testvectors/rc4/ifa-example.rgba");
	#[cfg(not(feature = "rc4"))]
	let (ifa_contract, ifa_rules) = contract_vectors!("ifa", "../../../testvectors/rc2/ifa-example.rgba");
	let (cfa_contract, cfa_rules) = contract_vectors!("cfa", "../../../testvectors/rc2/cfa-example.rgba");
	let (uda_contract, uda_rules) = contract_vectors!("uda", "../../../testvectors/rc2/uda-example.rgba");

	let input = Opout::new(genesis.id(), AssignmentType::with(4000), 0);
	let output_seal = GraphSeal::with_blinded_vout(Vout::from_u32(1), 0x0102030405060708);
	let transition = TransitionBuilder::named_transition(
		nia_contract.contract_id(),
		nia_rules.schema().clone(),
		"transfer",
		nia_rules.types().clone(),
	)
	.expect("NIA transfer builder")
	.add_input(input, AllocatedState::Amount(Amount::from(100_000u64).into()))
	.expect("NIA transfer input")
	.add_fungible_state(
		"assetOwner",
		BuilderSeal::Revealed(output_seal),
		100_000u64,
	)
	.expect("NIA transfer output")
	.set_nonce(42)
	.complete_transition()
	.expect("complete NIA transition");
	vectors.insert("nia_transition_id", transition.id().to_string());
	vectors.insert(
		"nia_transition_strict_hex",
		hex(&transition.to_strict_serialized::<{ usize::MAX }>().unwrap()),
	);
	let confidential_transition = TransitionBuilder::named_transition(
		nia_contract.contract_id(),
		nia_rules.schema().clone(),
		"transfer",
		nia_rules.types().clone(),
	)
	.expect("NIA confidential transfer builder")
	.add_input(input, AllocatedState::Amount(Amount::from(100_000u64).into()))
	.expect("NIA confidential transfer input")
	.add_fungible_state(
		"assetOwner",
		BuilderSeal::Concealed(output_seal.to_secret_seal()),
		100_000u64,
	)
	.expect("NIA confidential transfer output")
	.set_nonce(42)
	.complete_transition()
	.expect("complete NIA confidential transition");
	vectors.insert("nia_confidential_transition_id", confidential_transition.id().to_string());
	vectors.insert("nia_confidential_transition_strict_hex", strict_hex(&confidential_transition));

	macro_rules! fungible_transfer_vectors {
		($prefix:literal, $contract:expr, $rules:expr) => {{
			let contract = &$contract;
			let rules = &$rules;
			let genesis = contract.genesis();
			let assignments = genesis
				.assignments_by_type(AssignmentType::with(4000))
				.expect(concat!($prefix, " owner assignment"));
			let state = *assignments
				.as_fungible().first().map(|a| &a.state)
				.expect(concat!($prefix, " fungible state"));
			let transition = TransitionBuilder::named_transition(
				contract.contract_id(),
				rules.schema().clone(),
				"transfer",
				rules.types().clone(),
			)
			.expect(concat!($prefix, " transfer builder"))
			.add_input(
				Opout::new(genesis.id(), AssignmentType::with(4000), 0),
				AllocatedState::Amount(state),
			)
			.expect(concat!($prefix, " transfer input"))
			.add_fungible_state_raw(
				AssignmentType::with(4000),
				BuilderSeal::Concealed(output_seal.to_secret_seal()),
				state.as_u64(),
			)
			.expect(concat!($prefix, " transfer output"))
			.set_nonce(42)
			.complete_transition()
			.expect(concat!("complete ", $prefix, " transfer"));
			vectors.insert(
				concat!($prefix, "_confidential_transition_id"),
				transition.id().to_string(),
			);
			vectors.insert(
				concat!($prefix, "_confidential_transition_strict_hex"),
				strict_hex(&transition),
			);
		}};
	}

	fungible_transfer_vectors!("ifa", ifa_contract, ifa_rules);
	fungible_transfer_vectors!("cfa", cfa_contract, cfa_rules);

	let uda_genesis = uda_contract.genesis();
	let uda_assignments = uda_genesis
		.assignments_by_type(AssignmentType::with(4000))
		.expect("UDA owner assignment");
	let uda_state = uda_assignments
		.as_structured().first().map(|a| &a.state)
		.expect("UDA structured state")
		.clone();
	let uda_transition = TransitionBuilder::named_transition(
		uda_contract.contract_id(),
		uda_rules.schema().clone(),
		"transfer",
		uda_rules.types().clone(),
	)
	.expect("UDA transfer builder")
	.add_input(
		Opout::new(uda_genesis.id(), AssignmentType::with(4000), 0),
		AllocatedState::Data(uda_state.clone()),
	)
	.expect("UDA transfer input")
	.add_data_raw(
		AssignmentType::with(4000),
		BuilderSeal::Concealed(output_seal.to_secret_seal()),
		uda_state,
	)
	.expect("UDA transfer output")
	.set_nonce(42)
	.complete_transition()
	.expect("complete UDA transfer");
	vectors.insert(
		"uda_confidential_transition_id",
		uda_transition.id().to_string(),
	);
	vectors.insert(
		"uda_confidential_transition_strict_hex",
		strict_hex(&uda_transition),
	);

	let validation_config = ValidationConfig {
		chain_net: ChainNet::BitcoinTestnet4,
		..Default::default()
	};
	struct ReferenceResolver;
	impl ResolveWitness for ReferenceResolver {
		fn resolve_witness(&self, _: rgbstd::Txid) -> Result<WitnessStatus, WitnessResolverError> {
			Ok(WitnessStatus::Unresolved)
		}
		fn check_chain_net(&self, _: ChainNet) -> Result<(), WitnessResolverError> {
			Ok(())
		}
	}
	let _valid_contract = nia_contract
		.clone()
		.validate(&nia_rules, &ReferenceResolver, &validation_config)
		.expect("validate official NIA contract");

	let prev_txid = Txid::from_str(
		"14295d5bb1a191cdb6286dc0944df938421e3dfcbf0811353ccac4100c2068c5",
	)
	.unwrap();
	let duplicate = GraphSeal::with_blinded_vout(Vout::from_u32(256), 7);
	let multi = TransitionBuilder::named_transition(
		nia_contract.contract_id(), nia_rules.schema().clone(),
		"transfer", nia_rules.types().clone(),
	).unwrap()
		.add_input(input, AllocatedState::Amount(Amount::from(100_000u64).into())).unwrap()
		.add_fungible_state("assetOwner", BuilderSeal::Concealed([1u8; 32].into()), 10u64).unwrap()
		.add_fungible_state("assetOwner", BuilderSeal::Revealed(duplicate), 20u64).unwrap()
		.add_fungible_state("assetOwner", BuilderSeal::Revealed(output_seal), 30u64).unwrap()
		.add_fungible_state("assetOwner", BuilderSeal::Revealed(duplicate), 99_940u64).unwrap()
		.set_nonce(43).complete_transition().unwrap();
	vectors.insert("nia_multi_transition_hex", strict_hex(&multi));
	vectors.insert("nia_multi_transition_id", hex(multi.id().as_slice()));

	let unsigned_tx = Transaction {
		version: transaction::Version::TWO,
		lock_time: absolute::LockTime::ZERO,
		input: vec![TxIn {
			previous_output: OutPoint { txid: prev_txid, vout: 1 },
			script_sig: ScriptBuf::new(),
			sequence: Sequence::ENABLE_RBF_NO_LOCKTIME,
			witness: Witness::new(),
		}],
		output: vec![
			TxOut { value: BtcAmount::ZERO, script_pubkey: ScriptBuf::from_hex("6a").unwrap() },
			TxOut { value: BtcAmount::from_sat(546), script_pubkey: ScriptBuf::new() },
		],
	};
	let mut psbt = Psbt::from_unsigned_tx(unsigned_tx).unwrap();
	psbt.outputs[0].set_opret_host();
	psbt.outputs[0].set_mpc_entropy(0x1122334455667788).unwrap();
	psbt.push_rgb_transition(transition.clone()).unwrap();
	psbt.set_rgb_close_method(CloseMethod::OpretFirst);
	psbt.set_as_unmodifiable();
	let fascia = psbt.rgb_commit().expect("commit NIA PSBT");

    // Construct the same single-bundle transfer directly from the official PSBT fascia.
    // This avoids testing a database implementation in the protocol oracle.
    let witness = fascia.seal_witness().clone();
    let bundle = fascia.bundles().get(&nia_contract.contract_id()).unwrap().clone();
    let anchor = rgbcore::dbc::Anchor::new(
        witness.mpc_merkle_block.into_merkle_proof(nia_contract.contract_id().into()).unwrap(),
        witness.dbc_proof,
    );
    let mut real_transfer = Transfer {
        version: nia_contract.version,
        transfer: true,
        genesis: nia_contract.genesis.clone(),
        bundles: Default::default(),
    };
    real_transfer.bundles.push(rgbstd::containers::WitnessBundle::with(witness.tx, anchor, bundle)).unwrap();

	let witness_bundle = real_transfer.bundles.first().unwrap();
	vectors.insert("nia_witness_bundle_disclose_hash", witness_bundle.commit_id().to_string());
	vectors.insert("nia_bundle_id", witness_bundle.bundle.bundle_id().to_string());
	vectors.insert(
		"nia_bundle_strict_hex",
		strict_hex(&witness_bundle.bundle),
	);
	vectors.insert(
		"nia_anchor_json",
		serde_json::to_string(&witness_bundle.anchor).unwrap(),
	);
	vectors.insert("nia_transfer_id", real_transfer.consignment_id().to_string());
	vectors.insert("nia_transfer_armored", real_transfer.to_string());
	vectors.insert("nia_witness_tx_hex", hex(&serialize(&psbt.unsigned_tx)));

	let invoice_text = "rgb:eIbQx5Am-XRDjj01-RM~5eo7-rv2nluD-OnBJRAy-S9~Yfts/\
		XvmU3d4_nQQ8S7oagbXi07x5vjMm7P~ERukQNX6SC4M/BF/bc:utxob:\
		4vm1CX2Z-K8hMo59-e7dgGBS-Jka7mYn-Xe~yP85-yUiHHxr-aVlYa";
	let invoice = RgbInvoice::from_str(invoice_text).expect("official NIA invoice vector");
    vectors.insert("invoice_nia", invoice.to_string());
	let operation_id = rgbcore::OpId::copy_from_slice([
		0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
		16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
	])
	.expect("operation id vector");
	let key = ProprietaryKey::rgb_transition(operation_id);
	vectors.insert("psbt_rgb_transition_key_data_hex", hex(&serialize(&key)));
	let internal_pk = UntweakedPublicKey::from_str(
		"c5f93479093e2b8f724a79844cc10928dd44e9a390b539843fb83fbf842723f3",
	)
	.expect("tapret internal key");
	let commitment = mpc::Commitment::from([8u8; 32]);
	let (output_key, _) = internal_pk
		.convolve_commit(&TapretPathProof::root(0), &commitment)
		.expect("tapret root path");
	vectors.insert("tapret_root_output_key", hex(&output_key.serialize()));

	println!("{}", serde_json::to_string_pretty(&vectors).unwrap());
}
