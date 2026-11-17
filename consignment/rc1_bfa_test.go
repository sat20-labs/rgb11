package consignment

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// These fixtures are built by pinned official rc1 Rust. Evidence is simulated,
// independent of the decoded consignment; this is not a live USDT/EVM test.
type bfaOracleResolver struct {
	txs      map[[32]byte][]byte
	location schemas.BridgeLocation
	anchor   schemas.ExternalAnchor
	chain    uint64
	calls    int
}

func (r *bfaOracleResolver) CheckRGB11ChainNet(v strict_types.Value) error {
	v = v.Unwrap()
	if v.Kind != strict_types.ValueEnum || v.Tag != 2 {
		return ErrChainNetUnverified
	}
	return nil
}
func (r *bfaOracleResolver) ResolveRGB11Witness(id [32]byte) (WitnessEvidence, error) {
	raw, ok := r.txs[id]
	if !ok {
		return WitnessEvidence{}, ErrWitnessUnresolved
	}
	return WitnessEvidence{RawTx: raw, State: WitnessMined, BlockHeight: 100}, nil
}
func (r *bfaOracleResolver) ResolveRGB11Outpoint(Outpoint) (OutpointEvidence, error) {
	return OutpointEvidence{}, errors.New("history must not project wallet ownership")
}
func (r *bfaOracleResolver) RGB11EVMChainID() (uint64, error) { return r.chain, nil }
func (r *bfaOracleResolver) ConfirmRGB11Anchor(l schemas.BridgeLocation, a schemas.ExternalAnchor) (bool, error) {
	r.calls++
	return l == r.location && a == r.anchor, nil
}
func loadBfaOracle(t *testing.T, name string) (*Container, *bfaOracleResolver) {
	t.Helper()
	read := func(name string) []byte {
		b, e := os.ReadFile("../testvectors/rc1/" + name)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	var meta struct {
		MintOpIdHex, BridgeLocationHex string
		AnchorAmount, AfterBlock       uint64
	}
	if e := json.Unmarshal(read("bfa-history.json"), &meta); e != nil {
		t.Fatal(e)
	}
	decode := func(s string, n int) []byte {
		b, e := hex.DecodeString(s)
		if e != nil || len(b) != n {
			t.Fatalf("invalid oracle field length: %d / %d: %v", len(b), n, e)
		}
		return b
	}
	r := &bfaOracleResolver{txs: make(map[[32]byte][]byte), chain: 1}
	copy(r.anchor.OperationID[:], decode(meta.MintOpIdHex, 32))
	r.anchor.Amount = meta.AnchorAmount
	r.anchor.AfterBlock = meta.AfterBlock
	loc := decode(meta.BridgeLocationHex, 29)
	if loc[0] != 0 {
		t.Fatal("unsupported official bridge variant")
	}
	r.location.ChainID = binary.LittleEndian.Uint64(loc[1:9])
	copy(r.location.Address[:], loc[9:])
	var evidence struct {
		ChainNet  string `json:"chain_net"`
		Witnesses []struct {
			Raw    string `json:"raw_tx"`
			State  string
			Height uint32
		}
	}
	if e := json.Unmarshal(read(name+".evidence.json"), &evidence); e != nil {
		t.Fatal(e)
	}
	if evidence.ChainNet != "tb4" || len(evidence.Witnesses) != 2 {
		t.Fatal("unexpected oracle evidence")
	}
	for _, w := range evidence.Witnesses {
		raw, e := hex.DecodeString(w.Raw)
		if e != nil {
			t.Fatal(e)
		}
		tx := new(wire.MsgTx)
		if e = tx.Deserialize(bytes.NewReader(raw)); e != nil {
			t.Fatal(e)
		}
		if w.State != "mined" || w.Height != 100 {
			t.Fatal("unexpected witness status")
		}
		r.txs[hashArray(tx.TxHash())] = raw
	}
	c, e := DecodeFile(read(name + ".rgb"))
	if e != nil {
		t.Fatal(e)
	}
	return c, r
}
func TestRC1OfficialBFAHistory(t *testing.T) {
	c, r := loadBfaOracle(t, "bfa-history")
	pending, e := c.ValidateDeterministic()
	if e != nil {
		t.Fatal(e)
	}
	a := pending.ExternalAnchors()
	if len(a) != 1 || a[0] != r.anchor || len(pending.Witnesses()) != 2 || c.ConsensusValid {
		t.Fatal("incorrect pending obligations")
	}
	report, e := c.ValidateHistoryReport(r)
	if e != nil {
		t.Fatal(e)
	}
	if r.calls != 1 || report.Transitions != 2 || c.ConsensusValid || len(report.CurrentStates) != 0 {
		t.Fatalf("incorrect history-only result: %+v, calls=%d", report.Validation, r.calls)
	}
	for _, name := range []string{"amount", "after", "chain", "bridge", "operation"} {
		t.Run(name, func(t *testing.T) {
			c, r := loadBfaOracle(t, "bfa-history")
			want := ErrAnchorUnconfirmed
			switch name {
			case "amount":
				r.anchor.Amount--
			case "after":
				r.anchor.AfterBlock++
			case "chain":
				r.chain = 2
				want = ErrAnchorChain
			case "bridge":
				r.location.Address[0] ^= 1
			case "operation":
				r.anchor.OperationID[0] ^= 1
			}
			report, e := c.ValidateHistoryReport(r)
			if !errors.Is(e, want) {
				t.Fatalf("want %v, got %v", want, e)
			}
			if c.ConsensusValid || len(report.HistoricalStates) != 0 || len(report.ValidatedConsumers) != 0 {
				t.Fatal("failed external evidence leaked validated material")
			}
		})
	}
	for _, name := range []string{"mint_supply_mismatch", "missing_mint_right"} {
		t.Run(name, func(t *testing.T) {
			c, r := loadBfaOracle(t, name)
			if _, e := c.ValidateDeterministic(); e == nil {
				t.Fatal("official deterministic negative accepted")
			}
			report, e := c.ValidateHistoryReport(r)
			if e == nil || r.calls != 0 || len(report.HistoricalStates) != 0 || c.ConsensusValid {
				t.Fatalf("deterministic negative escaped gate: %v", e)
			}
		})
	}
}
