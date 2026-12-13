package invoicing

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"

	"github.com/sat20-labs/rgb11/consensus"
	strict "github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.3
// Upstream-Commit: 47019e182d2203a9adde37a3632a744de8075d84
// Upstream-File: invoice/src/invoice.rs
// Translation-Revision: 2

type QueryParam struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Encryption is the recipient's consignment encryption preference. The zero
// value requires encryption, matching the absence of `enc` in an rc1 invoice.
type Encryption uint8

const (
	EncryptionRequired Encryption = iota
	EncryptionUnsupported
	EncryptionOptional
)

type Invoice struct {
	Transports     []Transport           `json:"transports"`
	Contract       *consensus.ContractID `json:"contract,omitempty"`
	Schema         *[32]byte             `json:"schema,omitempty"`
	AssignmentName string                `json:"assignment_name,omitempty"`
	Assignment     *InvoiceState         `json:"assignment,omitempty"`
	Beneficiary    Beneficiary           `json:"beneficiary"`
	Expiry         *int64                `json:"expiry,omitempty"`
	PublicKey      string                `json:"public_key,omitempty"`
	Encryption     Encryption            `json:"encryption"`
	UnknownQuery   []QueryParam          `json:"unknown_query,omitempty"`
}

func (i Invoice) Validate(now int64) error {
	if i.PublicKey != "" {
		key, err := hex.DecodeString(i.PublicKey)
		if err != nil || len(key) != 32 {
			return ErrInvalidInvoice
		}
	}
	if i.Encryption > EncryptionOptional {
		return ErrInvalidInvoice
	}
	if i.Beneficiary.String() == "" {
		return ErrInvalidBeneficiary
	}
	if i.Expiry != nil && now >= *i.Expiry {
		return errors.New("RGB11 invoice expired")
	}
	if i.AssignmentName != "" && !strict.ValidFieldName(i.AssignmentName) {
		return ErrInvalidInvoice
	}
	return nil
}

type ChainNet string

const (
	BitcoinMainnet      ChainNet = "bc"
	BitcoinTestnet3     ChainNet = "tb3"
	BitcoinTestnet4     ChainNet = "tb4"
	BitcoinSignet       ChainNet = "sb"
	BitcoinSignetCustom ChainNet = "sbc"
	BitcoinRegtest      ChainNet = "bcrt"
	LiquidMainnet       ChainNet = "lq"
	LiquidTestnet       ChainNet = "tl"
)

type TransportKind string

const (
	TransportJSONRPC    TransportKind = "rpc"
	TransportRESTHTTP   TransportKind = "http"
	TransportWebSockets TransportKind = "ws"
	TransportStorm      TransportKind = "storm"
)

type Transport struct {
	Kind TransportKind `json:"kind"`
	TLS  bool          `json:"tls"`
	Host string        `json:"host"`
}

type StateKind uint8

const (
	StateVoid StateKind = iota
	StateAmount
	StateAllocation
)

type InvoiceState struct {
	Kind       StateKind `json:"kind"`
	Amount     Amount    `json:"amount,omitempty"`
	Fraction   uint64    `json:"fraction,omitempty"`
	TokenIndex uint32    `json:"token_index,omitempty"`
}

type BeneficiaryKind uint8

const (
	BeneficiaryBlindedSeal BeneficiaryKind = iota + 1
	BeneficiaryWitnessVout
)

const (
	pay2VoutP2PKH  byte = 1
	pay2VoutP2SH   byte = 2
	pay2VoutP2WPKH byte = 3
	pay2VoutP2WSH  byte = 4
	pay2VoutP2TR   byte = 5
)

type Beneficiary struct {
	Network       ChainNet             `json:"network"`
	Kind          BeneficiaryKind      `json:"kind"`
	BlindedSeal   consensus.SecretSeal `json:"blinded_seal,omitempty"`
	WitnessVout   [33]byte             `json:"witness_vout,omitempty"`
	InternalXOnly *[32]byte            `json:"internal_x_only,omitempty"`
}

// NewWitnessBeneficiary converts a standard Bitcoin output script into the
// Pay2Vout representation used by RGB v0.11 invoices.
func NewWitnessBeneficiary(network ChainNet, pkScript []byte, internalXOnly *[32]byte) (Beneficiary, error) {
	if _, err := ParseChainNet(string(network)); err != nil {
		return Beneficiary{}, err
	}
	var witness [33]byte
	switch {
	case len(pkScript) == 25 && pkScript[0] == 0x76 && pkScript[1] == 0xa9 && pkScript[2] == 0x14 && pkScript[23] == 0x88 && pkScript[24] == 0xac:
		witness[0] = pay2VoutP2PKH
		copy(witness[1:21], pkScript[3:23])
	case len(pkScript) == 23 && pkScript[0] == 0xa9 && pkScript[1] == 0x14 && pkScript[22] == 0x87:
		witness[0] = pay2VoutP2SH
		copy(witness[1:21], pkScript[2:22])
	case len(pkScript) == 22 && pkScript[0] == 0x00 && pkScript[1] == 0x14:
		witness[0] = pay2VoutP2WPKH
		copy(witness[1:21], pkScript[2:22])
	case len(pkScript) == 34 && pkScript[0] == 0x00 && pkScript[1] == 0x20:
		witness[0] = pay2VoutP2WSH
		copy(witness[1:], pkScript[2:])
	case len(pkScript) == 34 && pkScript[0] == 0x51 && pkScript[1] == 0x20 && validXOnly(pkScript[2:]):
		witness[0] = pay2VoutP2TR
		copy(witness[1:], pkScript[2:])
	default:
		return Beneficiary{}, fmt.Errorf("%w: unsupported witness script", ErrInvalidBeneficiary)
	}
	if internalXOnly != nil && !validXOnly(internalXOnly[:]) {
		return Beneficiary{}, fmt.Errorf("%w: invalid internal key", ErrInvalidBeneficiary)
	}
	return Beneficiary{
		Network:       network,
		Kind:          BeneficiaryWitnessVout,
		WitnessVout:   witness,
		InternalXOnly: internalXOnly,
	}, nil
}

// WitnessScript reconstructs the Bitcoin output script requested by a witness
// invoice. It rejects non-witness beneficiaries and non-canonical padding.
func (b Beneficiary) WitnessScript() ([]byte, error) {
	if b.Kind != BeneficiaryWitnessVout {
		return nil, ErrInvalidBeneficiary
	}
	payload := b.WitnessVout[1:]
	switch b.WitnessVout[0] {
	case pay2VoutP2PKH:
		if !allZero(payload[20:]) {
			return nil, ErrInvalidBeneficiary
		}
		return append(append([]byte{0x76, 0xa9, 0x14}, payload[:20]...), 0x88, 0xac), nil
	case pay2VoutP2SH:
		if !allZero(payload[20:]) {
			return nil, ErrInvalidBeneficiary
		}
		return append(append([]byte{0xa9, 0x14}, payload[:20]...), 0x87), nil
	case pay2VoutP2WPKH:
		if !allZero(payload[20:]) {
			return nil, ErrInvalidBeneficiary
		}
		return append([]byte{0x00, 0x14}, payload[:20]...), nil
	case pay2VoutP2WSH:
		return append([]byte{0x00, 0x20}, payload...), nil
	case pay2VoutP2TR:
		if !validXOnly(payload) {
			return nil, ErrInvalidBeneficiary
		}
		return append([]byte{0x51, 0x20}, payload...), nil
	default:
		return nil, ErrInvalidBeneficiary
	}
}

func allZero(value []byte) bool {
	for _, item := range value {
		if item != 0 {
			return false
		}
	}
	return true
}

var secpP = func() *big.Int {
	p, _ := new(big.Int).SetString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEFFFFFC2F", 16)
	return p
}()

// validXOnly checks that an x coordinate lifts to a secp256k1 point.
func validXOnly(value []byte) bool {
	if len(value) != 32 {
		return false
	}
	x := new(big.Int).SetBytes(value)
	if x.Cmp(secpP) >= 0 {
		return false
	}
	y2 := new(big.Int).Exp(x, big.NewInt(3), secpP)
	y2.Add(y2, big.NewInt(7)).Mod(y2, secpP)
	exponent := new(big.Int).Add(secpP, big.NewInt(1))
	exponent.Rsh(exponent, 2)
	y := new(big.Int).Exp(y2, exponent, secpP)
	check := new(big.Int).Mul(y, y)
	check.Mod(check, secpP)
	return check.Cmp(y2) == 0
}

var (
	ErrInvalidInvoice     = errors.New("invalid RGB11 invoice")
	ErrInvalidTransport   = errors.New("invalid RGB11 invoice transport")
	ErrInvalidBeneficiary = errors.New("invalid RGB11 invoice beneficiary")
	ErrInvalidState       = errors.New("invalid RGB11 invoice assignment state")
)
