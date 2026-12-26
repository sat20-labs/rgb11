// Official mint -> transfer history, with explicitly simulated chain evidence.
// No RPC, wallet, real mint authority, or live USDT is used.
use std::{collections::{BTreeMap}, env, fs, path::PathBuf, num::NonZeroU32};
use armor::AsciiArmor;
use bitcoin::{absolute, transaction, Amount as BtcAmount, OutPoint, Psbt, ScriptBuf, Sequence, Transaction, TxIn, TxOut, Txid, Witness};
use psrgbt::{RgbOutExt, RgbPsbtExt};
use rgbcore::{Operation, Vout, Transition};
use rgbstd::containers::{ConsignmentExt, BuilderSeal, Contract, Transfer, WitnessBundle, FileContent, ResolveClaim, ClaimResolverError, LockId};
use rgbstd::contract::{IssuerWrapper, AllocatedState, TransitionBuilder};
use rgbstd::stl::{BlockNumber, BridgeLocation};
use rgbstd::validation::{ResolveWitness, ValidationConfig, WitnessResolverError, WitnessStatus, Claim};
use rgbstd::vm::{WitnessOrd, WitnessPos};
use rgbstd::txout::{CloseMethod, TxoSeal};
use rgbstd::{Amount, AssignmentType, ChainNet, GraphSeal, Opout, OpId};
use schemata::BridgedFungibleAsset;
use strict_encoding::{StrictEncode, StrictWriter};

fn hex(b: &[u8]) -> String { b.iter().map(|v| format!("{v:02x}")).collect() }
fn bytes<T: StrictEncode>(v: &T) -> Vec<u8> {
    v.strict_encode(StrictWriter::in_memory::<16777216>()).unwrap().unbox().unconfine()
}
struct Evidence { txs: BTreeMap<Txid, Transaction> }
impl ResolveWitness for Evidence {
    fn resolve_witness(&self, id: Txid) -> Result<WitnessStatus,WitnessResolverError> {
        let tx = self.txs.get(&id).ok_or(WitnessResolverError::InvalidResolverData)?;
        Ok(WitnessStatus::Resolved(tx.clone(), WitnessOrd::Mined(
            WitnessPos::bitcoin(NonZeroU32::new(100).unwrap(), 1713261844).unwrap())))
    }
    fn check_chain_net(&self, n: ChainNet) -> Result<(),WitnessResolverError> {
        if n == ChainNet::BitcoinTestnet4 { Ok(()) } else { Err(WitnessResolverError::WrongChainNet) }
    }
}
struct ClaimAnswer { lock_id: LockId, amount: u64, block: u64, chain: u64, location: BridgeLocation }
impl ResolveClaim for ClaimAnswer {
    fn evm_chain_id(&self) -> Result<u64,ClaimResolverError> { Ok(self.chain) }
    fn is_confirmed(&self, location: &BridgeLocation, a: &Claim) -> Result<bool,ClaimResolverError> {
        let Claim::Lock { amount, before_block, .. } = a;
        Ok(*location == self.location && LockId::from(a) == self.lock_id
            && *amount == self.amount && self.block < *before_block)
    }
}
fn carrier(c: &Contract, t: Transition, input: OutPoint) -> WitnessBundle {
    let tx = Transaction { version:transaction::Version::TWO, lock_time:absolute::LockTime::ZERO,
        input:vec![TxIn{previous_output:input, script_sig:ScriptBuf::new(),sequence:Sequence::ENABLE_RBF_NO_LOCKTIME,witness:Witness::new()}],
        output:vec![TxOut{value:BtcAmount::ZERO,script_pubkey:ScriptBuf::from_hex("6a").unwrap()},
            TxOut{value:BtcAmount::from_sat(546),script_pubkey:ScriptBuf::new()}] };
    let mut psbt = Psbt::from_unsigned_tx(tx).unwrap();
    psbt.outputs[0].set_opret_host();
    psbt.outputs[0].set_mpc_entropy(42).unwrap();
    psbt.push_rgb_transition(t).unwrap();
    psbt.set_rgb_close_method(CloseMethod::OpretFirst);
    psbt.set_as_unmodifiable();
    let fascia = psbt.rgb_commit().unwrap();
    let w = fascia.seal_witness().clone();
    let bundle = fascia.bundles().get(&c.contract_id()).unwrap().clone();
    let anchor = rgbcore::dbc::Anchor::new(w.mpc_merkle_block.into_merkle_proof(c.contract_id().into()).unwrap(), w.dbc_proof);
    WitnessBundle::with(w.tx,anchor,bundle)
}
fn make_history(c: &Contract, issued: u64, right: u16) -> (Transfer, OpId, Evidence) {
    mint_history(c, issued, right, true)
}
fn mint_history(c: &Contract, issued: u64, right: u16, with_metadata: bool) -> (Transfer, OpId, Evidence) {
    let rules = BridgedFungibleAsset::schema_rules();
    let mint_seal = GraphSeal::with_blinded_vout(Vout::from_u32(1), 101);
    let mint = TransitionBuilder::named_transition(c.contract_id(),rules.schema().clone(),"mint",rules.types().clone()).unwrap()
        .add_input(Opout::new(c.genesis.id(),AssignmentType::with(4013),right),AllocatedState::Void).unwrap();
    let mint = if with_metadata {
        mint.add_metadata("beforeBlock",BlockNumber::from(10u64)).unwrap()
    } else {
        mint
    };
    let mint = mint
        .add_global_state("issuedSupply",Amount::from(issued)).unwrap()
        .add_fungible_state("assetOwner",BuilderSeal::Revealed(mint_seal),100u64).unwrap()
        .set_nonce(41).complete_transition().unwrap();
    let mint_id = mint.id();
    let original = c.genesis.assignments_by_type(AssignmentType::with(4013)).unwrap().revealed_seal_at(0).unwrap().unwrap();
    let mb = carrier(c,mint,original.outpoint().expect("genesis mint seal has a concrete outpoint"));
    let spend_seal = GraphSeal::with_blinded_vout(Vout::from_u32(1),102);
    let spend = TransitionBuilder::named_transition(c.contract_id(),rules.schema().clone(),"transfer",rules.types().clone()).unwrap()
        .add_input(Opout::new(mint_id,AssignmentType::with(4000),0),AllocatedState::Amount(Amount::from(100u64).into())).unwrap()
        .add_fungible_state("assetOwner",BuilderSeal::Revealed(spend_seal),100u64).unwrap()
        .set_nonce(42).complete_transition().unwrap();
    let sb = carrier(c,spend,OutPoint::new(mb.witness_id(),1));
    let txs = BTreeMap::from([(mb.witness_id(),mb.tx.clone()),(sb.witness_id(),sb.tx.clone())]);
    let mut t=Transfer{version:c.version,transfer:true,genesis:c.genesis.clone(),bundles:Default::default()};
    t.bundles.push(mb).unwrap();
    t.bundles.push(sb).unwrap();
    (t,mint_id,Evidence{txs})
}
fn validate(t: Transfer, e:&Evidence, a:&ClaimAnswer) -> Result<usize,String> {
    let rules = BridgedFungibleAsset::schema_rules();
    let location = BridgedFungibleAsset::bridge_location(&t.genesis).unwrap();
    let cfg = ValidationConfig{chain_net:ChainNet::BitcoinTestnet4,..Default::default()};
    let mut p = t.validate_deterministic(&rules,&cfg).map_err(|e|format!("deterministic: {e:?}"))?;
    let claims = p.pending().unresolved_claims().count();
    p.pending().resolve_all(e).map_err(|e|format!("bitcoin: {e:?}"))?;
    p.resolve_all_claims(location,a).map_err(|e|format!("claim: {e:?}"))?;
    assert!(p.pending().is_resolved());
    let _ = p.finalize();
    Ok(claims)
}
fn write_evidence(root:&PathBuf,name:&str,e:&Evidence) {
    let mut witnesses=Vec::new();
    for (id,tx) in &e.txs {
        let raw=bitcoin::consensus::serialize(tx);
        fs::write(root.join(format!("{id}.tx")),&raw).unwrap();
        witnesses.push(serde_json::json!({"txid":id.to_string(),"raw_tx":hex(&raw),"height":100,"timestamp":1713261844,"state":"mined"}));
    }
    fs::write(root.join(format!("{name}.evidence.json")),serde_json::to_vec_pretty(&serde_json::json!({"chain_net":"tb4","witnesses":witnesses})).unwrap()).unwrap();
}
fn main() {
    let root=env::args_os().nth(1).map(PathBuf::from).expect("bfa_history <fixture-dir>");
    let c=Contract::from_ascii_armored_str(&fs::read_to_string(root.join("bfa-example.rgba")).unwrap()).unwrap();
    let (missing, op, _) = mint_history(&c, 100, 0, false);
    missing.save_file(root.join("bfa_missing_metadata.rgb")).unwrap();
    let cfg = ValidationConfig { chain_net: ChainNet::BitcoinTestnet4, ..Default::default() };
    let rules = BridgedFungibleAsset::schema_rules();
    use rgbstd::validation::{Failure, ValidationError};
    assert!(matches!(missing.validate_deterministic(&rules, &cfg),
        Err(ValidationError::InvalidConsignment(Failure::SchemaNoMetadata(id, ty)))
        if id == op && ty == rgbstd::schema::MetaType::with(1003)));
    let (valid,id,e)=make_history(&c,100,0);
    let location=BridgedFungibleAsset::bridge_location(&c.genesis).unwrap();
    let mut rows=Vec::new();
    let witness_id = valid.bundles[0].witness_id();
    let lock_id = LockId::with(id, witness_id);
    let other_lock = LockId::with(id, valid.bundles[1].witness_id());
    for (name,lock,amount,block,chain,pass) in [
        ("valid",lock_id,100,9,1,true),
        ("wrong_claim_amount",lock_id,99,9,1,false),
        ("lock_at_bound",lock_id,100,10,1,false),
        ("wrong_witness",other_lock,100,9,1,false),
        ("wrong_chain",lock_id,100,9,2,false),
    ] {
        let result=validate(valid.clone(),&e,&ClaimAnswer{lock_id:lock,amount,block,chain,location:location.clone()});
        assert_eq!(result.is_ok(),pass,"{name}: {result:?}");
        rows.push(serde_json::json!({"name":name,"valid":result.is_ok(),"claims":result.as_ref().ok(),"error":result.err()}));
    }
    for (name,issued,right) in [("mint_supply_mismatch",99,0),("missing_mint_right",100,99)] {
        let (t,id,e)=make_history(&c,issued,right);
        let result=validate(t.clone(),&e,&ClaimAnswer{lock_id:LockId::with(id,t.bundles[0].witness_id()),amount:issued,block:9,chain:1,location:location.clone()});
        assert!(result.is_err(),"{name} unexpectedly passed");
        t.save_file(root.join(format!("{name}.rgb"))).unwrap();
        write_evidence(&root,name,&e);
        rows.push(serde_json::json!({"name":name,"valid":false,"error":result.err()}));
    }
    valid.save_file(root.join("bfa-history.rgb")).unwrap();
    fs::write(root.join("bfa-history.rgba"),valid.to_ascii_armored_string()).unwrap();
    write_evidence(&root,"bfa-history",&e);
    fs::write(root.join("bfa-history.json"),serde_json::to_vec_pretty(&serde_json::json!({
        "scope":"Official Rust-built mint and transfer; simulated Bitcoin and bridge lock evidence; no live USDT or EVM",
        "mintOpIdHex":hex(id.as_slice()),"claimAmount":100,"beforeBlock":10,
        "mintWitnessId":witness_id.to_string(),"transferWitnessId":valid.bundles[1].witness_id().to_string(),"lockIdHex":lock_id.to_string(),
        "bridgeLocationHex":hex(&bytes(&location)),
        "schemaId":valid.schema_id().to_string(),"contractId":valid.contract_id().to_string(),
        "consignmentId":valid.consignment_id().to_string(),"payloadHex":hex(&bytes(&valid)),"cases":rows
    })).unwrap()).unwrap();
}
