use std::collections::BTreeMap;
use std::env;
use std::fs;
use std::path::PathBuf;

use rgbcore::stl::bp_core_stl;
use rgbstd::stl::{
    aluvm_stl, bitcoin_stl, commit_verify_stl, rgb_commit_stl, rgb_logic_stl, rgb_ops_stl,
    rgb_contract_stl, rgb_bridge_stl, rgb_burn_stl,
};
use strict_types::stl::{std_stl, strict_types_stl};
use strict_types::{TypeLib, LibBuilder};
use rgbstd::contract::IssuerWrapper;
use rgbstd::containers::{FileContent, ValidContract};
use schemata::{NonInflatableAsset, InflatableFungibleAsset, CollectibleFungibleAsset,
    UniqueDigitalAsset, PermissionedFungibleAsset, BridgedFungibleAsset};
use strict_encoding::{StrictEncode, StrictWriter, StrictDumb};
use armor::AsciiArmor;
use bitcoin::hashes::{sha256, Hash};

fn strict_bytes<T: StrictEncode>(value: &T) -> Vec<u8> {
    value.strict_encode(StrictWriter::in_memory::<16777216>()).unwrap().unbox().unconfine()
}

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

fn schema_out<S: IssuerWrapper>(name: &str, root: &PathBuf) {
    let def = S::schema_definition();
    let rules = def.verify().expect("official schema rules verify");
    let out = root.join("schemas");
    fs::create_dir_all(&out).unwrap();
    def.save_file(out.join(format!("{name}.rgb"))).unwrap();
    let scripts = rules.scripts().iter().map(|(id, script)| serde_json::json!({
        "id": id.to_string(), "strictHex": hex(&strict_bytes(script)), "value": script
    })).collect::<Vec<_>>();
    let value = serde_json::json!({
        "schemaId": def.schema_id().to_string(),
        "sd2Sha256": sha256::Hash::hash(&fs::read(out.join(format!("{name}.rgb"))).unwrap()).to_string(),
        "schemaHex": hex(&strict_bytes(rules.schema())),
        "typeSystemHex": hex(&strict_bytes(rules.types())),
        "scriptsHex": hex(&strict_bytes(rules.scripts())),
        "sd2Hex": hex(&strict_bytes(&def)),
        "schemaType": ["RGBCommit", "Schema"],
        "typeSystemType": ["StrictTypes", "TypeSystem"],
        "definitionType": null, // Not exported by the upstream RGBLogic type library.
        "schema": rules.schema(), "types": rules.types(), "scripts": scripts,
        "definition": def
    });
    fs::write(out.join(format!("{name}.json")), serde_json::to_vec_pretty(&value).unwrap()).unwrap();
    let input = root.join("upstream").join(format!("{name}-example.rgb"));
    if input.exists() {
        // Ignore the saved validation status; publish only the inner transport.
        let contract = ValidContract::load_file(input).unwrap().into_consignment();
        assert_eq!(contract.schema_id(), def.schema_id());
        contract.save_file(root.join(format!("{name}-example.rgb"))).unwrap();
        fs::write(root.join(format!("{name}-example.rgba")),contract.to_ascii_armored_string()).unwrap();
    }
}


fn export(lib: TypeLib, target: &PathBuf) {
    let named_sem_ids = lib
        .types
        .iter()
        .map(|(name, ty)| (name.to_string(), ty.sem_id_named(name)))
        .collect::<BTreeMap<_, _>>();
    let value = serde_json::json!({
        "id": lib.id(),
        "namedSemIds": named_sem_ids,
        "library": lib,
    });
    let path = target.join(format!("{}.json", value["library"]["name"].as_str().unwrap()));
    fs::write(path, serde_json::to_vec_pretty(&value).unwrap()).unwrap();
}

// Supplemental envelopes are generated from the pinned official Rust types.
// They are not the published library IDs and must not replace those libraries.
#[allow(deprecated)]
fn supplemental(target: &PathBuf) {
    let out = target.parent().unwrap().join("supplemental");
    fs::create_dir_all(&out).unwrap();
    let bitcoin = LibBuilder::with("Bitcoin".parse::<strict_encoding::LibName>().unwrap(), [])
        .transpile::<bitcoin::TxMerkleNode>()
        .transpile::<bitcoin::BlockHash>()
        .compile().unwrap();
    export(bitcoin, &out);
    let core = LibBuilder::new("BPCore".parse::<strict_encoding::LibName>().unwrap(), [
        bitcoin_stl().to_dependency(), commit_verify_stl().to_dependency(),
        rgb_logic_stl().to_dependency(),
    ])
        .transpile::<rgbcore::validation::SpvProof>()
        .compile().unwrap();
    export(core, &out);
    let anchors = out.join("anchor");
    fs::create_dir_all(&anchors).unwrap();
    let anchor = LibBuilder::with("BPCore".parse::<strict_encoding::LibName>().unwrap(), [
        bitcoin_stl().to_dependency_types(), commit_verify_stl().to_dependency_types(),
        rgb_logic_stl().to_dependency_types(),
    ])
        .transpile::<rgbcore::dbc::Anchor<rgbcore::validation::DbcProof>>()
        .compile();
    let diagnostic = match anchor {
        Ok(_) => panic!("expected pinned upstream Anchor dependency conflict changed"),
        Err(error) => format!("{error:?}"),
    };
    fs::write(anchors.join("diagnostic.json"), serde_json::to_vec_pretty(&serde_json::json!({
        "expectedConflict": diagnostic,
        "note": "No published library ID is replaced or declared equivalent"
    })).unwrap()).unwrap();
    let mut vector = rgbcore::dbc::Anchor::<rgbcore::validation::DbcProof>::strict_dumb();
    vector.dbc_proof = rgbcore::validation::DbcProof::Opret(rgbcore::dbc::opret::OpretProof::strict_dumb());
    let opret = hex(&strict_bytes(&vector));
    vector.dbc_proof = rgbcore::validation::DbcProof::Tapret(rgbcore::dbc::tapret::TapretProof::strict_dumb());
    let tapret = hex(&strict_bytes(&vector));
    fs::write(out.join("anchor-vectors.json"), serde_json::to_vec_pretty(&serde_json::json!({
        "purpose": "Strict encoding vectors only; not valid on-chain anchor proofs",
        "opretHex": opret, "tapretHex": tapret,
    })).unwrap()).unwrap();
}

fn main() {
    let target = env::args_os()
        .nth(1)
        .map(PathBuf::from)
        .expect("usage: export_types <output-directory>");
    fs::create_dir_all(&target).unwrap();
    for lib in [
        std_stl(),
        strict_types_stl(),
        bitcoin_stl(),
        commit_verify_stl(),
        bp_core_stl(),
        aluvm_stl(),
        rgb_commit_stl(),
        rgb_logic_stl(),
        rgb_ops_stl(),
        rgb_contract_stl(),
        #[cfg(feature = "rc4")]
        rgbstd::stl::rgb_unicode_ticker_stl(),
        rgb_bridge_stl(),
        rgb_burn_stl(),
    ] {
        export(lib, &target);
    }
    supplemental(&target);
    let root = target.parent().unwrap().to_path_buf();
    schema_out::<NonInflatableAsset>("nia", &root);
    schema_out::<InflatableFungibleAsset>("ifa", &root);
    schema_out::<CollectibleFungibleAsset>("cfa", &root);
    schema_out::<UniqueDigitalAsset>("uda", &root);
    schema_out::<PermissionedFungibleAsset>("pfa", &root);
    schema_out::<BridgedFungibleAsset>("bfa", &root);
}
