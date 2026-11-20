// Differential conversion of frozen V0 inputs using the official rc2 legacy API.
use std::{env,fs,path::PathBuf};
use armor::{AsciiArmor,ArmorHeader,ArmorParseError};
use rgbstd::containers::{FileContent,ConsignmentExt};
use rgbstd::containers::legacy::{ContractV0,TransferV0};
use rgbstd::contract::IssuerWrapper;
use rgbstd::validation::{ResolveWitness,ValidationConfig,WitnessResolverError,WitnessStatus};
use rgbstd::{ChainNet,Txid};
use schemata::{NonInflatableAsset,InflatableFungibleAsset,CollectibleFungibleAsset,UniqueDigitalAsset};
use strict_encoding::{StrictDecode,StrictEncode,StrictWriter,StreamReader};

// Armor validates its transport checksum; payload is then parsed by the official V0 codec.
// The original fixed fixture hash is retained, and byte-identical reencoding rejects tails.
struct Raw(Vec<u8>);
impl AsciiArmor for Raw {
    type Err=ArmorParseError;
    const PLATE_TITLE:&'static str="RGB CONSIGNMENT";
    fn to_ascii_armored_data(&self)->Vec<u8>{self.0.clone()}
    fn with_headers_data(_:Vec<ArmorHeader>,data:Vec<u8>)->Result<Self,Self::Err>{Ok(Self(data))}
}
fn bytes<T:StrictEncode>(v:&T)->Vec<u8>{v.strict_encode(StrictWriter::in_memory::<16777216>()).unwrap().unbox().unconfine()}
fn hex(b:&[u8])->String{b.iter().map(|v|format!("{v:02x}")).collect()}
struct NoWitness;
impl ResolveWitness for NoWitness {
    fn resolve_witness(&self,_:Txid)->Result<WitnessStatus,WitnessResolverError>{Ok(WitnessStatus::Unresolved)}
    fn check_chain_net(&self,n:ChainNet)->Result<(),WitnessResolverError>{
        if n==ChainNet::BitcoinTestnet4 {Ok(())}else{Err(WitnessResolverError::WrongChainNet)}
    }
}
fn main(){
    let mut args=env::args_os().skip(1);
    let input=PathBuf::from(args.next().expect("legacy <old-fixtures> <output>"));
    let output=PathBuf::from(args.next().expect("output"));fs::create_dir_all(&output).unwrap();
    let mut rows=Vec::new();
    for (name,rules,expected) in [("nia",NonInflatableAsset::schema_rules(),true),("cfa",CollectibleFungibleAsset::schema_rules(),true),("uda",UniqueDigitalAsset::schema_rules(),true),("ifa",InflatableFungibleAsset::schema_rules(),false)]{
        let raw=Raw::from_ascii_armored_str(&fs::read_to_string(input.join(format!("{name}-example.rgba"))).unwrap()).unwrap().0;
        let old=ContractV0::strict_read(StreamReader::new::<16777216>(raw.as_slice())).unwrap();
        assert_eq!(bytes(&old),raw);
        let id=old.contract_id();let schema=old.schema_id();
        let new=old.into_v1(None).unwrap();assert_eq!(new.contract_id(),id);assert_eq!(new.schema_id(),schema);
        let cfg=ValidationConfig{chain_net:ChainNet::BitcoinTestnet4,..Default::default()};
        let result=new.clone().validate(&rules,&NoWitness,&cfg);
        assert_eq!(result.is_ok(),expected,"legacy {name}: {result:?}");
        new.save_file(output.join(format!("{name}-converted.rgb"))).unwrap();
        rows.push(serde_json::json!({"name":name,"contractId":id.to_string(),"schemaId":schema.to_string(),"payloadHex":hex(&bytes(&new)),"validUnderRC2":result.is_ok(),"error":result.err().map(|e|format!("{e:?}"))}));
    }
    let raw=Raw::from_ascii_armored_str(&fs::read_to_string(input.join("nia-transfer.rgba")).unwrap()).unwrap().0;
    let old=TransferV0::strict_read(StreamReader::new::<16777216>(raw.as_slice())).unwrap();assert_eq!(bytes(&old),raw);
    let id=old.contract_id();let new=old.into_v1(None).unwrap();assert_eq!(new.contract_id(),id);
    new.save_file(output.join("nia-transfer-converted.rgb")).unwrap();
    fs::write(output.parent().unwrap().join("nia-transfer.rgba"), new.to_ascii_armored_string()).unwrap();
    rows.push(serde_json::json!({"name":"nia-transfer","contractId":id.to_string(),"payloadHex":hex(&bytes(&new)),"scope":"format conversion only; independent witness validation performed separately"}));
    fs::write(output.join("conversion.json"),serde_json::to_vec_pretty(&rows).unwrap()).unwrap();
}
