package consignment

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/anchors"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

type bfaBurnMockResolver struct {
	*bfaOracleResolver
	survivor Outpoint
	reads    int
}

func (r *bfaBurnMockResolver) ResolveRGB11Outpoint(outpoint Outpoint) (OutpointEvidence, error) {
	r.reads++
	if outpoint != r.survivor || r.calls != 1 {
		return OutpointEvidence{}, errors.New("unexpected outpoint or projection before claim validation")
	}
	return OutpointEvidence{Known: true, Exists: true}, nil
}

func TestRC3BFABurn(t *testing.T) {
	read := func(t *testing.T, file, digest string) []byte {
		t.Helper()
		raw, err := os.ReadFile("../testvectors/rc3/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
			t.Fatalf("%s: SHA256 %s != %s", file, got, digest)
		}
		return raw
	}
	parseTxID := func(t *testing.T, id string) [32]byte {
		t.Helper()
		hash, err := chainhash.NewHashFromStr(id)
		if err != nil {
			t.Fatal(err)
		}
		return *hash
	}

	for _, tc := range []struct {
		name, digest string
		err          error
	}{
		{"bfa_burn_full", "a919e9c6d53945255524a3ec0f78858493ed1a49dde47f26c4b69338ebff60e3", nil},
		{"bfa_burn_partial_missing", "c8dfa422179dc319814b045925b0e7d52060c6868af91160883b37b2818ac226", schemas.ErrSchemaScript},
		{"bfa_burn_partial_change", "67e9ae7bcdd07fe26e90040aa901742e808e300e99165ffffdf7a82f133dadf5", schemas.ErrSchemaConformance},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := read(t, tc.name+".rgb", tc.digest)
			c, err := DecodeFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !c.StructuralValid || !c.GenesisValid || c.GenesisReport.Kind != schemas.BFA {
				t.Fatal("invalid BFA genesis")
			}
			if roundTrip, err := EncodeFile(c); err != nil || !bytes.Equal(roundTrip, raw) {
				t.Fatalf("binary round trip: %v", err)
			}
			pending, err := c.ValidateDeterministic()
			if c.ConsensusValid {
				t.Fatal("offline validation resolved BFA evidence")
			}
			if tc.err != nil {
				if pending != nil || !errors.Is(err, tc.err) {
					t.Fatalf("expected %v, got %v", tc.err, err)
				}
				return
			}
			if err != nil || pending == nil {
				t.Fatalf("expected pending validation, got %v", err)
			}
			base, oracle := loadBfaOracle(t, "bfa-history")
			if c.ContractID != base.ContractID {
				t.Fatal("burn does not spend the original BFA contract")
			}
			witness := parseTxID(t, "bea8f8140447764843a2020e2a28a9ccea1a282f8f422786c00ae7ad685a6b56")
			if txids := pending.Witnesses(); len(txids) != 3 || txids[0] != oracle.claim.WitnessTxID ||
				txids[1] != oracle.transfer || txids[2] != witness {
				t.Fatalf("unexpected pending witnesses: %x", txids)
			}
			if claims := pending.Claims(); len(claims) != 1 || claims[0] != oracle.claim || claims[0].LockID() != oracle.lockID {
				t.Fatalf("burn must retain exactly the original mint claim: %+v", claims)
			}

			// All chain facts come from the independent, simulated evidence
			// file, not from trusting transactions inside the consignment.
			var evidence struct {
				ChainNet  string `json:"chain_net"`
				Witnesses []struct {
					TxID, State string
					Raw         string `json:"raw_tx"`
					Height      uint32
				}
			}
			synthetic := read(t, "bfa_burn_full.evidence.json", "943bce7b9630f2aa7f783a9eb79faf8f471371aae0855bfa5e9eb5f73fb7cc57")
			if err := json.Unmarshal(synthetic, &evidence); err != nil || evidence.ChainNet != "tb4" || len(evidence.Witnesses) != 3 {
				t.Fatalf("invalid mock evidence: %v", err)
			}
			seen := make(map[[32]byte]bool)
			for _, row := range evidence.Witnesses {
				rawTx, err := hex.DecodeString(row.Raw)
				if err != nil {
					t.Fatal(err)
				}
				id := parseTxID(t, row.TxID)
				tx := new(wire.MsgTx)
				if err := tx.Deserialize(bytes.NewReader(rawTx)); err != nil ||
					tx.TxHash() != id || row.State != "mined" || row.Height != 100 || seen[id] {
					t.Fatalf("unexpected mock witness %s: %v", row.TxID, err)
				}
				seen[id] = true
				if previous, ok := oracle.txs[id]; ok && !bytes.Equal(previous, rawTx) {
					t.Fatal("burn evidence changed prior BFA history")
				}
				if _, ok := oracle.txs[id]; !ok && id != witness {
					t.Fatal("unexpected additional witness")
				}
				oracle.txs[id] = rawTx
			}

			survivor := Outpoint{TxID: parseTxID(t, "14295d5bb1a191cdb6286dc0944df938421e3dfcbf0811353ccac4100c2068c5"), Vout: 2}
			mock := &bfaBurnMockResolver{bfaOracleResolver: oracle, survivor: survivor}
			report, err := pending.Finalize(mock, mock)
			if err != nil || !report.ConsensusValid || report.MinedWitnesses != 3 || report.Transitions != 3 ||
				mock.calls != 1 || mock.reads != 1 || len(report.CurrentStates) != 1 {
				t.Fatalf("mock finalization: %+v, claims=%d, reads=%d: %v", report, mock.calls, mock.reads, err)
			}
			remaining := report.CurrentStates[0]
			if remaining.Outpoint != survivor || remaining.Reference.AssignmentType != 4013 || remaining.State.Class != "declarative" {
				t.Fatalf("expected only an unused genesis mint right and no BFA assets: %+v", remaining)
			}

			wrongClaim := *oracle
			wrongClaim.claim.Amount--
			wrongClaim.calls = 0
			mismatch := &bfaBurnMockResolver{bfaOracleResolver: &wrongClaim, survivor: survivor}
			rejected, err := pending.Finalize(mismatch, mismatch)
			if !errors.Is(err, ErrClaimUnconfirmed) || mismatch.calls != 1 || mismatch.reads != 0 ||
				rejected.ConsensusValid || len(rejected.CurrentStates) != 0 {
				t.Fatalf("wrong claim must fail before querying current UTXOs: %+v, reads=%d: %v", rejected, mismatch.reads, err)
			}

			oracle.calls = 0
			history, err := c.ValidateHistoryReport(oracle)
			if err != nil || history.Transitions != 3 || len(history.ValidatedConsumers) != 3 ||
				len(history.CurrentStates) != 0 || oracle.calls != 1 {
				t.Fatalf("mock history validation: %+v: %v", history, err)
			}
			checkRC3BFABurnProducer(t, base, c, oracle.transfer, witness)
		})
	}
}

func checkRC3BFABurnProducer(t *testing.T, base, rust *Container, transferTx, burnTx [32]byte) {
	t.Helper()
	transitionAt := func(container *Container, index int) strict_types.Value {
		bundles, _ := container.Value.Field("bundles")
		v, _ := bundles.Unwrap().Items[index].Unwrap().Field("bundle")
		b, err := operations.CommitBundle(v)
		if err != nil || len(b.Transitions) != 1 {
			t.Fatalf("expected one transition in bundle %d: %v", index, err)
		}
		return b.Transitions[0]
	}
	genesis, _ := base.Value.Field("genesis")
	gc, err := operations.CommitGenesis(genesis)
	if err != nil {
		t.Fatal(err)
	}
	prev, err := operations.CommitTransition(transitionAt(base, 1))
	if err != nil {
		t.Fatal(err)
	}
	inputs := []operations.TransitionInput{{OperationID: prev.OperationID, AssignmentType: 4000}}
	transition, id, err := operations.BuildTransition(operations.TransitionSpec{
		ContractID: gc.OperationID, Nonce: 43, TransitionType: 8010, Inputs: inputs,
		Globals: map[uint16][][]byte{2015: {binary.LittleEndian.AppendUint64(nil, 100)}},
	})
	if err != nil || fmt.Sprintf("%x", id.OperationID) != "a052b0bab452f54b5a76339df5d92bd70fd100d328c924c7246b51bfe047fac0" ||
		!bytes.Equal(transition.Encoded, transitionAt(rust, 2).Encoded) {
		t.Fatalf("Go burn transition differs from Rust: %v", err)
	}
	bundle, bc, err := operations.BuildBundle(inputs, transition)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := anchors.NewMPCTreeWithEntropy(map[[32]byte][32]byte{gc.OperationID: bc.BundleID}, 3, 42, 65536)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := tree.Proof(gc.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	tx := wire.NewMsgTx(2)
	input := wire.NewTxIn(&wire.OutPoint{Hash: transferTx, Index: 1}, nil, nil)
	input.Sequence = 0xfffffffd // Match the fixture producer's RBF sequence.
	tx.AddTxIn(input)
	tx.AddTxOut(wire.NewTxOut(0, anchors.OpretScript(tree.Commitment())))
	tx.AddTxOut(wire.NewTxOut(546, nil)) // Bitcoin change, not an RGB allocation.
	if tx.TxHash() != burnTx {
		t.Fatalf("unexpected Go burn witness %s", tx.TxHash())
	}
	witness, err := operations.BuildOpretWitnessBundleWithTx(tx, bundle, proof)
	if err != nil {
		t.Fatal(err)
	}
	built, err := BuildTransfer(base, witness, nil) // A full burn has no beneficiary.
	if err != nil || !bytes.Equal(built.Value.Encoded, rust.Value.Encoded) {
		t.Fatalf("Go-produced full burn history differs from Rust: %v", err)
	}
}
