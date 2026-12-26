package consignment

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// The original rgb-tests scenarios use mined transactions at height 106
// and a simulated bridge. No chain evidence is read from the transfer.
type fixtureResolver struct {
	txs    map[string]string
	claims int
}

func (r *fixtureResolver) CheckRGB11ChainNet(v strict_types.Value) error {
	if v.Unwrap().Tag != 4 {
		return ErrChainNetUnverified
	}
	return nil
}

func (r *fixtureResolver) ResolveRGB11Witness(id [32]byte) (WitnessEvidence, error) {
	raw, ok := r.txs[chainhash.Hash(id).String()]
	if !ok {
		return WitnessEvidence{}, ErrWitnessUnresolved
	}
	tx, err := hex.DecodeString(raw)
	return WitnessEvidence{RawTx: tx, State: WitnessMined, BlockHeight: 106}, err
}

func (*fixtureResolver) ResolveRGB11Outpoint(Outpoint) (OutpointEvidence, error) {
	return OutpointEvidence{}, ErrWitnessUnresolved
}
func (*fixtureResolver) RGB11EVMChainID() (uint64, error) { return 1, nil }
func (r *fixtureResolver) ConfirmRGB11Claim(l schemas.BridgeLocation, c schemas.LockClaim) (bool, error) {
	r.claims++
	return l == (schemas.BridgeLocation{ChainID: 1}) && c.Amount == 1000 && c.BeforeBlock == 20000000, nil
}

func TestRC4OfficialTransfers(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		kind                         schemas.Kind
		bundles, transitions, claims int
	}{
		{"A", schemas.NIA, 3, 3, 0}, {"B", schemas.NIA, 3, 3, 0},
		{"C", schemas.IFA, 4, 7, 0}, {"D", schemas.NIA, 2, 2, 0}, {"E", schemas.BFA, 2, 3, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := "../testvectors/rc4/consignment_" + tc.name
			raw, err := os.ReadFile(prefix + ".rgb")
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(prefix + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var evidence struct {
				ID, Contract string
				Txs          map[string]string
			}
			if err = json.Unmarshal(data, &evidence); err != nil {
				t.Fatal(err)
			}
			c, err := Decode(raw)
			if err != nil {
				t.Fatal(err)
			}
			if c.ContractID != evidence.Contract || c.GenesisReport.Kind != tc.kind || len(evidence.Txs) != tc.bundles {
				t.Fatal("unexpected contract or witness count")
			}
			if err = verifyID(evidence.ID, c.Value); err != nil {
				t.Fatal(err)
			}
			if file, err := EncodeFile(c); err != nil || len(file) < 7 || !bytes.Equal(file[7:], raw) {
				t.Fatalf("transfer round trip: %v", err)
			}
			r := &fixtureResolver{txs: evidence.Txs}
			report, err := c.ValidateHistoryReport(r)
			if err != nil {
				t.Fatal(err)
			}
			if report.Transitions != tc.transitions || report.MinedWitnesses != tc.bundles || r.claims != tc.claims || len(report.CurrentStates) != 0 {
				t.Fatalf("transitions=%d mined=%d claims=%d", report.Transitions, report.MinedWitnesses, r.claims)
			}
		})
	}
}
