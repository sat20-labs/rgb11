"""Capture only public Regtest transactions, inclusion proofs and headers."""
import json
import os
from pathlib import Path
import subprocess
import sys


project = os.environ.get("COMPOSE_PROJECT_NAME", "")
if not project.startswith("rgb-rc4-live-"):
    raise SystemExit("not the isolated RGB fixture")

out = Path(sys.argv[1])
rust = json.loads((out / "rust-facts.json").read_text())
go = json.loads((out / "go-origin-facts.json").read_text())


def cli(method, *args):
    return subprocess.check_output(
        ["docker", "compose", "-p", project, "-f", "tests/compose.yaml", "exec",
         "-T", "-u", "blits", "bitcoind_1", "bitcoin-cli", "-regtest",
         method, *map(str, args)],
        text=True, timeout=10,
    ).strip()


chain = json.loads(cli("getblockchaininfo"))
if chain["chain"] != "regtest":
    raise SystemExit("wrong chain")
(out / "chain-tip.json").write_text(json.dumps(chain, indent=2) + "\n")
for label, txid in (("rust-witness-1", rust["witness_1"]), ("rust-witness-2", rust["witness_2"]),
                    ("go-funding", go["funded_txid"]), ("go-witness", go["txid"])):
    tx = json.loads(cli("getrawtransaction", txid, "true"))
    block_hash = tx["blockhash"]
    header = json.loads(cli("getblockheader", block_hash, "true"))
    if tx["txid"] != txid or tx["confirmations"] <= 0 or header["confirmations"] <= 0:
        raise SystemExit(f"{label}: no active chain confirmation")
    proof = cli("gettxoutproof", json.dumps([txid]), block_hash)
    if json.loads(cli("verifytxoutproof", proof)) != [txid]:
        raise SystemExit(f"{label}: bad transaction inclusion proof")
    facts = {"txid": txid, "blockhash": block_hash, "confirmations": tx["confirmations"],
             "height": header["height"]}
    (out / f"{label}.confirmation.json").write_text(json.dumps(facts, indent=2) + "\n")
    (out / f"{label}.btc-header.hex").write_text(cli("getblockheader", block_hash, "false") + "\n")
    (out / f"{label}.btc-block.hex").write_text(cli("getblock", block_hash, 0) + "\n")
    (out / f"{label}.btc-txout-proof.hex").write_text(proof + "\n")
