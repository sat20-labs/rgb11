package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/anchors"
	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/issuance"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/seals"
	"github.com/sat20-labs/rgb11/strict_types"
)

type resolver struct {
	deny  chainhash.Hash
	hdrs  map[uint32]string
	calls map[string]int
}
type rawtx struct {
	Hex           string
	BlockHash     string
	Confirmations int
}
type txout struct {
	Confirmations int
	ScriptPubKey  struct{ Hex string }
	Value         json.Number
}

// Only invoke bitcoin-cli inside our isolated official fixture's Core container.
func rpc(method string, out any, args ...any) error {
	return rpcWallet("", method, out, args...)
}
func rpcWallet(wallet string, method string, out any, args ...any) error {
	project := os.Getenv("COMPOSE_PROJECT_NAME")
	if !strings.HasPrefix(project, "rgb-rc4-live-") || len(project) <= len("rgb-rc4-live-") {
		return errors.New("run only through the dedicated rgb-rc4-live-* Compose fixture")
	}
	if wallet != "" && wallet != "miner" {
		return errors.New("only the generated fixture miner wallet is allowed")
	}
	argv := []string{"compose", "-p", project, "-f", "tests/compose.yaml", "exec", "-T",
		"-u", "blits", "bitcoind_1", "bitcoin-cli", "-regtest"}
	if wallet != "" {
		argv = append(argv, "-rpcwallet="+wallet)
	}
	argv = append(argv, method)
	for _, arg := range args {
		argv = append(argv, fmt.Sprint(arg))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "docker", argv...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("fixture bitcoin-cli %s: %w: %s", method, err, bytes.TrimSpace(exit.Stderr))
		}
		return fmt.Errorf("fixture bitcoin-cli %s: %w", method, err)
	}
	// Bitcoin Core prints a top-level string as plain text, and null as empty.
	raw = bytes.TrimSpace(raw)
	if dst, ok := out.(*string); ok {
		if len(raw) == 0 {
			return fmt.Errorf("fixture bitcoin-cli %s returned no string", method)
		}
		*dst = string(raw)
		return nil
	}
	if len(raw) == 0 {
		raw = []byte("null")
	}
	return json.Unmarshal(raw, out)
}
func (r *resolver) GetBlockHeader(height uint32) (*wire.BlockHeader, error) {
	var hash, raw string
	if err := rpc("getblockhash", &hash, height); err != nil {
		return nil, err
	}
	if err := rpc("getblockheader", &raw, hash, false); err != nil {
		return nil, err
	}
	data, err := hex.DecodeString(raw)
	if err != nil {
		return nil, err
	}
	header := new(wire.BlockHeader)
	if err = header.Deserialize(bytes.NewReader(data)); err != nil {
		return nil, err
	}
	if header.BlockHash().String() != hash {
		return nil, errors.New("block hash mismatch")
	}
	r.hdrs[height] = raw
	return header, nil
}
func (r *resolver) ResolveRGB11Witness(txid [32]byte) (consignment.WitnessEvidence, error) {
	id := chainhash.Hash(txid)
	r.calls[id.String()]++
	if id == r.deny {
		return consignment.WitnessEvidence{}, fmt.Errorf("full transaction resolution blocked for SPV-only %s", id)
	}
	var tx rawtx
	if err := rpc("getrawtransaction", &tx, id.String(), true); err != nil {
		return consignment.WitnessEvidence{}, err
	}
	raw, err := hex.DecodeString(tx.Hex)
	if err != nil {
		return consignment.WitnessEvidence{}, err
	}
	if tx.Confirmations <= 0 || tx.BlockHash == "" {
		return consignment.WitnessEvidence{State: consignment.WitnessTentative, RawTx: raw}, nil
	}
	var header struct {
		Height        uint32
		Confirmations int
	}
	if err := rpc("getblockheader", &header, tx.BlockHash, true); err != nil {
		return consignment.WitnessEvidence{}, err
	}
	if header.Confirmations <= 0 {
		return consignment.WitnessEvidence{}, errors.New("block not active")
	}
	return consignment.WitnessEvidence{State: consignment.WitnessMined, RawTx: raw, BlockHeight: header.Height, BlockHash: tx.BlockHash}, nil
}
func (r *resolver) ResolveRGB11Outpoint(x consignment.Outpoint) (consignment.OutpointEvidence, error) {
	id := chainhash.Hash(x.TxID).String()
	var u *txout
	if err := rpc("gettxout", &u, id, x.Vout, true); err != nil {
		return consignment.OutpointEvidence{}, err
	}
	if u != nil {
		return consignment.OutpointEvidence{Known: true, Exists: true}, nil
	}
	if chainhash.Hash(x.TxID) == r.deny {
		return consignment.OutpointEvidence{}, fmt.Errorf("refusing alternate raw-transaction lookup for SPV-only %s", id)
	}
	var tx rawtx
	if err := rpc("getrawtransaction", &tx, id, true); err != nil {
		return consignment.OutpointEvidence{}, err
	}
	raw, err := hex.DecodeString(tx.Hex)
	if err != nil {
		return consignment.OutpointEvidence{}, err
	}
	msg := new(wire.MsgTx)
	if err = msg.Deserialize(bytes.NewReader(raw)); err != nil {
		return consignment.OutpointEvidence{}, err
	}
	if msg.TxHash().String() != id {
		return consignment.OutpointEvidence{}, errors.New("outpoint transaction mismatch")
	}
	return consignment.OutpointEvidence{Known: true, Exists: int(x.Vout) < len(msg.TxOut), Spent: true}, nil
}
func (r *resolver) CheckRGB11ChainNet(chain strict_types.Value) error {
	var info struct{ Chain string }
	if err := rpc("getblockchaininfo", &info); err != nil {
		return err
	}
	var genesis string
	if err := rpc("getblockhash", &genesis, 0); err != nil {
		return err
	}
	if chain.Unwrap().Tag != 4 || info.Chain != "regtest" || genesis != chaincfg.RegressionNetParams.GenesisHash.String() {
		return fmt.Errorf("not pinned Regtest, tag=%d network=%s genesis=%s", chain.Unwrap().Tag, info.Chain, genesis)
	}
	return nil
}
func require(cond bool, msg string) {
	if !cond {
		panic(msg)
	}
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func check(v consignment.Validation, recipient [32]byte) {
	require(v.ConsensusValid && v.Bundles == 2 && v.MinedWitnesses == 2 && v.PendingWitnesses == 0 && v.PreparedWitnesses == 0 && len(v.InvalidSpvProofs) == 0, fmt.Sprintf("not both mined and valid: %+v", v))
	var matches int
	var total uint64
	for _, s := range v.CurrentStates {
		if s.Outpoint.TxID == recipient && s.State.Class == "fungible" && s.State.Amount == 200 {
			matches++
			total += s.State.Amount
		}
	}
	require(matches >= 1, fmt.Sprintf("terminal recipient allocation 200 not found: %+v", v.CurrentStates))
	fmt.Printf("Terminal allocations matching amount 200 and second carrier: %d (%d combined; sender and recipient may have equal change)\n", matches, total)
}
func main() {
	if len(os.Args) > 3 && os.Args[2] == "go-origin" {
		goOrigin(os.Args[1], os.Args[3])
		return
	}
	dir := os.Args[1]
	input, err := os.ReadFile(filepath.Join(dir, "rust-to-go-transfer.rgb"))
	must(err)
	var m struct {
		Witness1   string `json:"witness_1"`
		Witness2   string `json:"witness_2"`
		SPVHeight  uint32 `json:"spv_height"`
		ContractID string `json:"contract_id"`
		SchemaID   string `json:"schema_id"`
	}
	b, err := os.ReadFile(filepath.Join(dir, "rust-facts.json"))
	must(err)
	must(json.Unmarshal(b, &m))
	one, err := chainhash.NewHashFromStr(m.Witness1)
	must(err)
	two, err := chainhash.NewHashFromStr(m.Witness2)
	must(err)
	r := &resolver{deny: *one, hdrs: make(map[uint32]string), calls: make(map[string]int)}
	c, err := consignment.DecodeFile(input)
	must(err)
	require(c.SchemaID == m.SchemaID && c.ContractID == m.ContractID, "identity mismatch")
	deterministic, err := c.ValidateDeterministic()
	must(err)
	require(len(deterministic.Witnesses()) == 2, "phase-one obligations not retained")
	validation, err := deterministic.Finalize(r, nil)
	must(err)
	check(validation, [32]byte(*two))
	direct, err := c.Validate(r)
	must(err)
	check(direct, [32]byte(*two))
	require(r.calls[m.Witness1] == 0 && r.calls[m.Witness2] == 2 && len(r.hdrs) == 1 && len(r.hdrs[m.SPVHeight]) == 160, fmt.Sprintf("wrong SPV resolution trace: %v %v", r.calls, r.hdrs))
	var blockHash string
	must(rpc("getblockhash", &blockHash, m.SPVHeight))
	raw, err := consignment.EncodeFile(c)
	must(err)
	require(bytes.Equal(input, raw), "round-trip changed strict bytes")
	must(os.WriteFile(filepath.Join(dir, "go-reencoded-rust-transfer.rgb"), raw, 0600))
	ev := map[string]any{"raw_sha256": fmt.Sprintf("%x", sha256.Sum256(input)), "contract_id": c.ContractID, "witness_1": m.Witness1, "witness_2": m.Witness2, "trusted_headers_hex": r.hdrs, "spv_block_hash": blockHash, "full_witness_requests": r.calls, "direct_mined_witnesses": direct.MinedWitnesses, "phased_mined_witnesses": validation.MinedWitnesses}
	for n, id := range []string{m.Witness1, m.Witness2} {
		var t rawtx
		must(rpc("getrawtransaction", &t, id, true))
		require(t.Confirmations > 0, "carrier not yet mined")
		must(os.WriteFile(filepath.Join(dir, "btc-witness-"+strconv.Itoa(n+1)+".hex"), []byte(t.Hex+"\n"), 0600))
		ev["chain_carrier_"+strconv.Itoa(n+1)] = map[string]any{"id": id, "blockhash": t.BlockHash, "confirmations": t.Confirmations}
	}
	b, err = json.MarshalIndent(ev, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(dir, "go-facts.json"), b, 0600))
	fmt.Println(string(b))
}
func goOrigin(dir, recipientAddress string) {
	r := &resolver{hdrs: make(map[uint32]string), calls: make(map[string]int)}
	must(r.CheckRGB11ChainNet(strict_types.Value{Tag: 4}))
	const miner = "miner"
	addrScript := func(addr string, isMine bool) []byte {
		var info struct {
			ScriptPubKey string
			IsMine       bool
		}
		must(rpcWallet(miner, "getaddressinfo", &info, addr))
		require(info.IsMine == isMine, "unexpected address owner")
		script, err := hex.DecodeString(info.ScriptPubKey)
		must(err)
		require(len(script) == 22 && script[0] == 0 && script[1] == 20, "expected fixture WPKH")
		return script
	}
	toScript := addrScript(recipientAddress, false)
	var sourceAddress string
	must(rpcWallet(miner, "getnewaddress", &sourceAddress, "", "bech32"))
	srcScript := addrScript(sourceAddress, true)
	var sourceTxID string
	must(rpcWallet(miner, "sendtoaddress", &sourceTxID, sourceAddress, 0.01))
	var blocks []string
	must(rpc("generatetoaddress", &blocks, 1, sourceAddress))
	var funded rawtx
	must(rpc("getrawtransaction", &funded, sourceTxID, true))
	require(funded.Confirmations > 0, "origin funding was not mined")
	raw, err := hex.DecodeString(funded.Hex)
	must(err)
	funding := new(wire.MsgTx)
	must(funding.Deserialize(bytes.NewReader(raw)))
	var sourceVout uint32
	found := false
	for n, out := range funding.TxOut {
		if out.Value == 1_000_000 && bytes.Equal(srcScript, out.PkScript) {
			require(!found, "ambiguous funding")
			found = true
			sourceVout = uint32(n)
		}
	}
	require(found, "missing Go issuance outpoint")
	h := funding.TxHash()
	seal, err := seals.NewGraphBlindSeal(h[:], sourceVout, 0x6514337255490151)
	must(err)
	base, err := issuance.Issue(issuance.Spec{
		Kind: schemas.NIA, Network: issuance.BitcoinRegtest, Ticker: "LUNAN", Name: "Independently Go authored", Precision: 0,
		Timestamp: time.Now().Unix(), Allocations: []issuance.Allocation{{Seal: seal, Amount: 1234}},
	})
	must(err)
	initial, err := base.Container.Validate(r)
	must(err)
	require(initial.ConsensusValid && len(initial.CurrentStates) == 1 && initial.CurrentStates[0].State.Amount == 1234, "Go issuer amount mismatch")
	g, _ := base.Container.Value.Field("genesis")
	gc, err := operations.CommitGenesis(g)
	must(err)
	recipientSeal := seals.NewWitnessBlindSeal(1, 0x7b6575c7464f0efd)
	changeSeal := seals.NewWitnessBlindSeal(2, 0x64d5b1dd0b597166)
	inputs := []operations.TransitionInput{{OperationID: gc.OperationID, AssignmentType: 4000, Index: 0}}
	transition, tc, err := operations.BuildTransition(operations.TransitionSpec{
		ContractID: gc.OperationID, Nonce: 42, TransitionType: 10000, Inputs: inputs,
		Outputs: []operations.TransitionOutput{
			{AssignmentType: 4000, Class: "fungible", Amount: 321, RevealedSeal: &recipientSeal},
			{AssignmentType: 4000, Class: "fungible", Amount: 913, RevealedSeal: &changeSeal},
		},
	})
	must(err)
	bundle, bc, err := operations.BuildBundle(inputs, transition)
	must(err)
	proof, err := anchors.NewMPCProof(gc.OperationID, 3)
	must(err)
	commitment, err := anchors.ConvolveMPC(proof, gc.OperationID, bc.BundleID)
	must(err)
	tx := wire.NewMsgTx(2)
	point := wire.NewOutPoint(&h, sourceVout)
	tx.AddTxIn(wire.NewTxIn(point, nil, nil))
	tx.AddTxOut(wire.NewTxOut(0, anchors.OpretScript(commitment)))
	tx.AddTxOut(wire.NewTxOut(10_000, toScript))
	tx.AddTxOut(wire.NewTxOut(988_000, srcScript))
	var unsigned bytes.Buffer
	must(tx.Serialize(&unsigned))
	var signed struct {
		Hex      string
		Complete bool
	}
	must(rpcWallet(miner, "signrawtransactionwithwallet", &signed, hex.EncodeToString(unsigned.Bytes())))
	require(signed.Complete, "Core fixture could not sign Go-constructed wire transaction")
	signedRaw, err := hex.DecodeString(signed.Hex)
	must(err)
	witness := new(wire.MsgTx)
	must(witness.Deserialize(bytes.NewReader(signedRaw)))
	require(witness.TxHash() == tx.TxHash() && len(witness.TxIn[0].Witness) > 0, "unexpected signed Bitcoin tx")
	wb, err := operations.BuildOpretWitnessBundleWithTx(witness, bundle, proof)
	must(err)
	secret, err := recipientSeal.Conceal()
	must(err)
	built, err := consignment.BuildTransfer(base.Container, wb, [][32]byte{[32]byte(secret)})
	must(err)
	armor, err := consignment.EncodeArmor(built.Value)
	must(err)
	decoded, err := consignment.DecodeArmor(armor)
	must(err)
	prepared, err := decoded.ValidatePrepared(r)
	must(err)
	require(prepared.PreparedValid && prepared.PreparedWitnesses == 1, "expected prepared before broadcast")
	var txid string
	must(rpc("sendrawtransaction", &txid, signed.Hex))
	require(txid == witness.TxHash().String(), "txid mismatch on broadcast")
	must(rpc("generatetoaddress", &blocks, 1, sourceAddress))
	require(len(blocks) == 1, "witness not mined")
	report, err := decoded.Validate(r)
	must(err)
	require(report.MinedWitnesses == 1 && report.ConsensusValid && len(report.CurrentStates) == 2, "Go post-confirmation validation unsuccessful")
	verifiedAmounts := map[uint32]uint64{}
	for _, s := range report.CurrentStates {
		require(s.Outpoint.TxID == [32]byte(witness.TxHash()), "wrong terminal witness")
		verifiedAmounts[s.Outpoint.Vout] = s.State.Amount
	}
	require(verifiedAmounts[1] == 321 && verifiedAmounts[2] == 913, "post-confirmation terminal amounts incorrect")
	var confirmed rawtx
	must(rpc("getrawtransaction", &confirmed, txid, true))
	require(confirmed.Confirmations > 0 && confirmed.BlockHash == blocks[0], "wrong confirmed block")
	var unspent *txout
	must(rpc("gettxout", &unspent, txid, 1, true))
	require(unspent != nil && unspent.ScriptPubKey.Hex == hex.EncodeToString(toScript), "not official Rust receiver output")
	file, err := consignment.EncodeFile(decoded)
	must(err)
	must(os.WriteFile(filepath.Join(dir, "go-origin-transfer.rgb"), file, 0600))
	must(os.WriteFile(filepath.Join(dir, "go-origin-transaction.hex"), []byte(signed.Hex+"\n"), 0600))
	must(os.WriteFile(filepath.Join(dir, "go-origin-contract.rgba"), []byte(base.Armor), 0600))
	meta, err := json.MarshalIndent(map[string]any{"contract_id": base.ContractID, "schema_id": base.SchemaID, "raw_sha256": fmt.Sprintf("%x", sha256.Sum256(file)),
		"txid": txid, "funded_txid": sourceTxID, "funded_vout": sourceVout, "confirmations": confirmed.Confirmations, "block_hash": confirmed.BlockHash,
		"recipient_address": recipientAddress, "recipient_vout": 1, "go_projected_amount": 321, "go_change": 913, "go_op_id": fmt.Sprintf("%x", tc.OperationID), "issuance": 1234}, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(dir, "go-origin-facts.json"), meta, 0600))
	fmt.Println(string(meta))
}
