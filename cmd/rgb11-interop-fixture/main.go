package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sat20-labs/rgb11/consensus"
	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/invoicing"
	"github.com/sat20-labs/rgb11/issuance"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/seals"
)

type output struct {
	IFAContracts      []string `json:"ifa_contracts,omitempty"`
	ID                string   `json:"id"`
	ContractID        string   `json:"contract_id"`
	SchemaID          string   `json:"schema_id"`
	PayloadSHA256     string   `json:"payload_sha256"`
	Invoice           string   `json:"invoice"`
	RegtestContractID string   `json:"regtest_contract_id"`
	RegtestSchemaID   string   `json:"regtest_schema_id"`
	RegtestInvoice    string   `json:"regtest_invoice"`
}

func main() {
	contractPath := flag.String("contract", "testvectors/rc11/nia-example.rgba", "base contract fixture")
	transferPath := flag.String("transfer", "testvectors/rc2/nia-transfer.rgba", "official transfer fixture providing the witness bundle")
	outputPath := flag.String("output", "", "Go-built transfer output path")
	regtestOutputPath := flag.String("regtest-output", "", "Go-built regtest contract output path")
	validationDir := flag.String("validation-dir", "", "full-validation differential artifacts directory")
	flag.Parse()
	if *outputPath == "" {
		fail(fmt.Errorf("output path is required"))
	}

	contractRaw, err := os.ReadFile(*contractPath)
	fail(err)
	base, err := consignment.DecodeArmor(string(contractRaw))
	fail(err)
	transferRaw, err := os.ReadFile(*transferPath)
	fail(err)
	official, err := consignment.DecodeArmor(string(transferRaw))
	fail(err)
	bundles, ok := official.Value.Field("bundles")
	if !ok || len(bundles.Unwrap().Items) == 0 {
		fail(fmt.Errorf("official transfer has no witness bundle"))
	}
	built, err := consignment.BuildTransfer(base, bundles.Unwrap().Items[0], nil)
	fail(err)
	armored, err := consignment.EncodeArmor(built.Value)
	fail(err)
	fail(os.WriteFile(*outputPath, []byte(armored), 0o600))
	if *validationDir != "" {
		fail(writeValidationCases(*validationDir))
	}
	parsed, err := consignment.DecodeArmor(armored)
	fail(err)
	payloadHash := sha256.Sum256(parsed.Armor.Data)

	const invoiceText = "rgb:eIbQx5Am-XRDjj01-RM~5eo7-rv2nluD-OnBJRAy-S9~Yfts/XvmU3d4_nQQ8S7oagbXi07x5vjMm7P~ERukQNX6SC4M/BF/bc:utxob:4vm1CX2Z-K8hMo59-e7dgGBS-Jka7mYn-Xe~yP85-yUiHHxr-aVlYa"
	invoice, err := invoicing.Parse(invoiceText)
	fail(err)
	regtestSeal, err := seals.NewGraphBlindSeal(bytes.Repeat([]byte{0x55}, 32), 0, 0x1122334455667788)
	fail(err)
	regtest, err := issuance.Issue(issuance.Spec{
		Kind: schemas.NIA, Network: issuance.BitcoinRegtest, Ticker: "REG",
		Name: "SAT20 Regtest Interop", Precision: 0, Timestamp: 1_700_000_100,
		Allocations: []issuance.Allocation{{Seal: regtestSeal, Amount: 21_000_000}},
	})
	fail(err)
	if *regtestOutputPath != "" {
		fail(os.WriteFile(*regtestOutputPath, []byte(regtest.Armor), 0o600))
	}
	regtestContractID, err := consensus.ParseContractID(regtest.ContractID)
	fail(err)
	regtestXOnly, err := hex.DecodeString("d6e24c0bb9db2e5bc6ddf95be427ac363d7364a8b09c67d8540f986a1c9e1350")
	fail(err)
	regtestScript := append([]byte{0x51, 0x20}, regtestXOnly...)
	regtestBeneficiary, err := invoicing.NewWitnessBeneficiary(invoicing.BitcoinRegtest, regtestScript, nil)
	fail(err)
	regtestAmount := invoicing.InvoiceState{Kind: invoicing.StateAmount, Amount: 1000}
	regtestInvoice := invoicing.Invoice{
		Contract: &regtestContractID, Assignment: &regtestAmount,
		Beneficiary: regtestBeneficiary,
	}
	result := output{
		ID: parsed.Armor.ID, ContractID: parsed.ContractID, SchemaID: parsed.SchemaID,
		PayloadSHA256: hex.EncodeToString(payloadHash[:]), Invoice: invoice.String(),
		RegtestContractID: regtest.ContractID, RegtestSchemaID: regtest.SchemaID,
		RegtestInvoice: regtestInvoice.String(),
	}
	if *validationDir != "" {
		for i, ticker := range []string{"", "₮EST", strings.Repeat("🦀", 16)} {
			issued, err := issuance.Issue(issuance.Spec{
				Kind: schemas.IFA, Network: issuance.BitcoinRegtest, Ticker: ticker,
				Name: "IFA Regtest", Details: "rc.4 interop", Precision: 8, Timestamp: 1700000100,
				Allocations: []issuance.Allocation{{Seal: regtestSeal, Amount: 100}},
			})
			fail(err)
			name := fmt.Sprintf("ifa-contract-%d.rgba", i)
			fail(os.WriteFile(filepath.Join(*validationDir, name), []byte(issued.Armor), 0600))
			result.IFAContracts = append(result.IFAContracts, issued.ContractID)
		}
	}
	encoded, err := json.Marshal(result)
	fail(err)
	fmt.Println(string(encoded))
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
