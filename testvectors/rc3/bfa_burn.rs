//! Offline BFA burn fixtures using the existing BFA history producer as-is.

fn main() {
    oracle::generate();
}

mod oracle {
    #[cfg(not(feature = "rc4"))]
    include!("bfa_history.rs");
    #[cfg(feature = "rc4")]
    include!("../../reference/rust/src/bin/bfa_history.rs");

    pub(super) fn generate() {
        main(); // Generate and verify the existing mint + transfer history first.
        let root = env::args_os()
            .nth(1)
            .map(PathBuf::from)
            .expect("fixture directory");
        let contract = Contract::from_ascii_armored_str(
            &fs::read_to_string(root.join("bfa-example.rgba")).unwrap(),
        )
        .unwrap();
        for (name, amount, change) in [
            ("bfa_burn_full", 100u64, false),
            ("bfa_burn_partial_missing", 99, false),
            ("bfa_burn_partial_change", 99, true),
        ] {
            burn_case(&root, &contract, name, amount, change);
        }
    }

    // This extension uses the original mint+transfer producer to build the two
    // prior witnesses, then spends the owner output with the official burn builder.
    fn burn_case(root: &PathBuf, c: &Contract, name: &str, declared: u64, change: bool) {
        let rules = BridgedFungibleAsset::schema_rules();
        let (mut transfer, mint_id, mut evidence) = make_history(c, 100, 0);
        let last = &transfer.bundles[1];
        let prev_opids = last.bundle().known_transitions_opids();
        assert_eq!(prev_opids.len(), 1);
        let prev_opid = *prev_opids.first().unwrap();
        let prev_witness = last.witness_id();

        let mut builder = TransitionBuilder::named_transition(
            c.contract_id(),
            rules.schema().clone(),
            "burn",
            rules.types().clone(),
        )
        .unwrap()
        .add_input(
            Opout::new(prev_opid, AssignmentType::with(4000), 0),
            AllocatedState::Amount(Amount::from(100u64).into()),
        )
        .unwrap()
        .add_global_state("burnedAsset", Amount::from(declared))
        .unwrap()
        .set_nonce(43);
        if change {
            builder = builder
                .add_fungible_state(
                    "assetOwner",
                    BuilderSeal::Revealed(GraphSeal::with_blinded_vout(Vout::from_u32(1), 103)),
                    100 - declared,
                )
                .unwrap();
        }
        let burn = builder.complete_transition().unwrap();
        let burn_opid = burn.id();
        let wb = carrier(c, burn, OutPoint::new(prev_witness, 1));
        let burn_witness = wb.witness_id();
        evidence.txs.insert(burn_witness, wb.tx.clone());
        transfer.bundles.push(wb).unwrap();

        let loc = BridgedFungibleAsset::bridge_location(&c.genesis).unwrap();
        let mint_witness = transfer.bundles[0].witness_id();
        let lock_id = LockId::with(mint_id, mint_witness);
        let ok = ClaimAnswer {
            lock_id,
            amount: 100,
            block: 9,
            chain: 1,
            location: loc.clone(),
        };
        let result = validate(transfer.clone(), &evidence, &ok);
        match name {
            "bfa_burn_full" => {
                assert_eq!(result, Ok(1));
                let negative = ClaimAnswer {
                    lock_id,
                    amount: 99,
                    block: 9,
                    chain: 1,
                    location: loc,
                };
                let rejected = validate(transfer.clone(), &evidence, &negative).unwrap_err();
                assert!(rejected.starts_with("claim: Unconfirmed"), "{rejected}");
                println!(
                    "{name}: verified with simulated witnesses and claim, wrong claim rejected"
                );
            }
            "bfa_burn_partial_missing" => {
                let expected = format!(
                    "deterministic: InvalidConsignment(ScriptFailure({burn_opid:?}, Some(40), None))"
                );
                assert_eq!(result, Err(expected));
                println!("{name}: ScriptFailure errno=40");
            }
            "bfa_burn_partial_change" => {
                let rejected = result.unwrap_err();
                assert!(
                    rejected.starts_with("deterministic: "),
                    "wrong stage {rejected}"
                );
                println!("{name}: {rejected}");
            }
            _ => unreachable!(),
        }
        transfer
            .save_file(root.join(format!("{name}.rgb")))
            .unwrap();
        write_evidence(root, name, &evidence);
        let rights = c
            .genesis
            .assignments_by_type(AssignmentType::with(4013))
            .unwrap();
        for i in 0..rights.len_u16() {
            let seal = rights.revealed_seal_at(i).unwrap().unwrap();
            println!("genesis mintRight[{i}]: {}", seal.outpoint().unwrap());
        }
        println!("{name}: burnOpId={burn_opid}, burnWitness={burn_witness}");
    }
}
