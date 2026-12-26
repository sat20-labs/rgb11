package issuance_test

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/issuance"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/seals"
	"github.com/sat20-labs/rgb11/strict_types"
)

type existingOutputs struct{ network issuance.ChainNet }

func (r existingOutputs) CheckRGB11ChainNet(network strict_types.Value) error {
	if network.Unwrap().Tag != uint8(r.network) {
		return fmt.Errorf("test evidence network mismatch")
	}
	return nil
}

func (existingOutputs) ResolveRGB11Witness([32]byte) (consignment.WitnessEvidence, error) {
	return consignment.WitnessEvidence{}, nil
}

func (existingOutputs) ResolveRGB11Outpoint(consignment.Outpoint) (consignment.OutpointEvidence, error) {
	return consignment.OutpointEvidence{Known: true, Exists: true}, nil
}

func TestIssueFirstReleaseSchemas(t *testing.T) {
	txidA := bytes.Repeat([]byte{0x11}, 32)
	txidB := bytes.Repeat([]byte{0x22}, 32)
	txidC := bytes.Repeat([]byte{0x33}, 32)
	sealA, _ := seals.NewGraphBlindSeal(txidA, 0, 1)
	sealB, _ := seals.NewGraphBlindSeal(txidB, 1, 2)
	sealC, _ := seals.NewGraphBlindSeal(txidC, 2, 3)

	tests := []issuance.Spec{
		{
			Kind: schemas.NIA, Network: issuance.BitcoinTestnet4,
			Ticker: "SAT", Name: "SAT20 NIA", Details: "non-inflatable test asset", Precision: 8,
			Allocations: []issuance.Allocation{{Seal: sealB, Amount: 40}, {Seal: sealA, Amount: 60}}, Timestamp: 1_700_000_001,
		},
		{
			Kind: schemas.IFA, Network: issuance.BitcoinTestnet4,
			Ticker: "SIF", Name: "SAT20 IFA", Precision: 2,
			Allocations:     []issuance.Allocation{{Seal: sealA, Amount: 100}},
			InflationRights: []issuance.Allocation{{Seal: sealC, Amount: 900}},
			RejectListURL:   "https://example.com/reject.txt", Timestamp: 1_700_000_002,
		},
		{
			Kind: schemas.UDA, Network: issuance.BitcoinTestnet3,
			Ticker: "SUDA", Name: "SAT20 Unique", Details: "unique token", Precision: 0,
			Allocations: []issuance.Allocation{{Seal: sealA, Amount: 1}}, Timestamp: 1_700_000_004,
		},
		{
			Kind: schemas.NIA, Network: issuance.BitcoinRegtest,
			Ticker: "REG", Name: "SAT20 Regtest", Precision: 0,
			Allocations: []issuance.Allocation{{Seal: sealC, Amount: 21}}, Timestamp: 1_700_000_005,
		},
	}

	seen := make(map[string]struct{})
	for _, spec := range tests {
		t.Run(string(spec.Kind), func(t *testing.T) {
			issued, err := issuance.Issue(spec)
			if err != nil {
				t.Fatal(err)
			}
			if issued.ContractID == "" || issued.SchemaID == "" || issued.Container == nil || issued.Armor == "" {
				t.Fatalf("incomplete issuance result: %+v", issued)
			}
			version, _ := issued.Container.Value.Field("version")
			if version.Unwrap().Tag != 1 || issued.Container.Definition == nil {
				t.Fatal("issuance did not use rc2 external schema rules")
			}
			file, err := consignment.EncodeFile(issued.Container)
			if err != nil {
				t.Fatal(err)
			}
			reloaded, err := consignment.DecodeFile(file)
			if err != nil || reloaded.ContractID != issued.ContractID || reloaded.SchemaID != issued.SchemaID {
				t.Fatalf("issued file round-trip: %v", err)
			}
			if _, duplicate := seen[issued.ContractID]; duplicate {
				t.Fatalf("duplicate contract id %s", issued.ContractID)
			}
			seen[issued.ContractID] = struct{}{}
			report, err := issued.Container.Validate(existingOutputs{network: spec.Network})
			if err != nil {
				t.Fatal(err)
			}
			if !report.ConsensusValid || len(report.CurrentStates) != len(spec.Allocations)+len(spec.InflationRights) {
				t.Fatalf("unexpected validation report: %+v", report)
			}
			genesis, _ := issued.Container.Value.Field("genesis")
			chainNet, ok := genesis.Field("chainNet")
			chainNet = chainNet.Unwrap()
			if !ok || chainNet.Tag != uint8(spec.Network) {
				t.Fatalf("chain net=%+v, want tag %d", chainNet, spec.Network)
			}
		})
	}
}

func TestIssueRejectsCFAInFirstRelease(t *testing.T) {
	txid := bytes.Repeat([]byte{0x44}, 32)
	seal, err := seals.NewGraphBlindSeal(txid, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = issuance.Issue(issuance.Spec{
		Kind: schemas.CFA, Network: issuance.BitcoinTestnet4,
		Name: "SAT20 CFA", Allocations: []issuance.Allocation{{Seal: seal, Amount: 1}},
	})
	if err != issuance.ErrUnsupportedSchema {
		t.Fatalf("CFA issuance error=%v, want %v", err, issuance.ErrUnsupportedSchema)
	}
}

func TestIssueRejectsBFA(t *testing.T) {
	_, err := issuance.Issue(issuance.Spec{Kind: schemas.BFA})
	if err != issuance.ErrUnsupportedSchema {
		t.Fatalf("BFA issuance unexpectedly enabled: %v", err)
	}
}

// rgb-ops 0.11.2-rc.3 Builder::ensure_not_null_seal rejects the exact
// explicit null outpoint, including for declarative or structured state.
func TestRC3NullSealIssuance(t *testing.T) {
	nullTxID := [32]byte{}
	nonzeroTxID := [32]byte{1}
	null := seals.GraphBlindSeal{TxID: &nullTxID, Vout: math.MaxUint32}
	for _, test := range []struct {
		name     string
		kind     schemas.Kind
		onRights bool
	}{
		{"nia", schemas.NIA, false},
		{"uda", schemas.UDA, false},
		{"ifa-rights", schemas.IFA, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			allocations := []issuance.Allocation{{Seal: null, Amount: 1}}
			var rights []issuance.Allocation
			if test.onRights {
				rights = []issuance.Allocation{{Seal: null, Amount: 1}}
				allocations[0].Seal = seals.GraphBlindSeal{TxID: &nonzeroTxID, Vout: 0}
			}
			result, err := issuance.Issue(issuance.Spec{
				Kind: test.kind, Network: issuance.BitcoinRegtest, Ticker: "NULL", Name: "Null seal",
				Allocations: allocations, InflationRights: rights, Timestamp: 1_700_000_001,
			})
			if result != nil || !errors.Is(err, issuance.ErrInvalidSpec) {
				t.Fatalf("explicit null seal: produced contract = %t, err = %v; want ErrInvalidSpec", result != nil, err)
			}
		})
	}
	// These are distinct outpoints in the builder. Whether they exist on a
	// blockchain is the responsibility of the separate chain validation.
	for _, test := range []struct {
		name string
		seal seals.GraphBlindSeal
	}{
		{"zero-txid-only", seals.GraphBlindSeal{TxID: &nullTxID, Vout: 0}},
		{"max-vout-only", seals.GraphBlindSeal{TxID: &nonzeroTxID, Vout: math.MaxUint32}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := issuance.Issue(issuance.Spec{
				Kind: schemas.NIA, Network: issuance.BitcoinRegtest, Ticker: "EDGE", Name: "Seal edge",
				Allocations: []issuance.Allocation{{Seal: test.seal, Amount: 1}}, Timestamp: 1_700_000_001,
			})
			if err != nil || result == nil || result.ContractID == "" {
				t.Fatalf("ordinary builder result = %t, err = %v; want a committed contract", result != nil, err)
			}
		})
	}
}

func TestRC4IFATicker(t *testing.T) {
	seal, err := seals.NewGraphBlindSeal(bytes.Repeat([]byte{0x12}, 32), 0, 42)
	if err != nil {
		t.Fatal(err)
	}
	spec := issuance.Spec{Kind: schemas.IFA, Network: issuance.BitcoinRegtest, Name: "Test asset", Precision: 8,
		Details: "optional details", Allocations: []issuance.Allocation{{Seal: seal, Amount: 71}}, Timestamp: 1700000001}
	for _, ticker := range []string{"", "₮EST", "中文", strings.Repeat("🦀", 16)} {
		spec.Ticker = ticker
		result, err := issuance.Issue(spec)
		if err != nil {
			t.Fatalf("issue %q: %v", ticker, err)
		}
		c, err := consignment.DecodeArmor(result.Armor)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.Validate(existingOutputs{spec.Network}); err != nil {
			t.Fatal(err)
		}
		schema, types := c.SchemaValues()
		genesis, _ := c.Value.Field("genesis")
		m, err := schemas.ExtractGenesisAssetMetadata(schema, types, genesis)
		if err != nil || m.Ticker != ticker || m.DisplayName != spec.Name || m.Precision != 8 || m.IssuedSupply != 71 {
			t.Fatalf("ticker %q: %+v, %v", ticker, m, err)
		}
	}
	for _, ticker := range []string{strings.Repeat("a", 17), string([]byte{0xff})} {
		spec.Ticker = ticker
		if _, err := issuance.Issue(spec); !errors.Is(err, issuance.ErrInvalidSpec) {
			t.Fatalf("ticker %q: %v", ticker, err)
		}
	}
}
