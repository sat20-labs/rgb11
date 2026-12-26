package invoicing

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/sat20-labs/rgb11/baid64"
	"github.com/sat20-labs/rgb11/consensus"
	strict "github.com/sat20-labs/rgb11/strict_types"
)

// Upstream-Repository: rgb-protocol/rgb-ops
// Upstream-Version: 0.11.2-rc.4
// Upstream-Commit: 58d4e74fb4383c9f926b0e86796e07dbbee7d5b9
// Upstream-File: invoice/src/parse.rs
// Translation-Revision: 2

const omitted = "~"

func Parse(value string) (*Invoice, error) {
	if !strings.HasPrefix(value, "rgb:") {
		return nil, ErrInvalidInvoice
	}
	remainder := strings.TrimPrefix(value, "rgb:")
	if strings.HasPrefix(remainder, "//") || strings.HasPrefix(remainder, "/") || strings.Contains(remainder, "#") {
		return nil, ErrInvalidInvoice
	}
	path, query, hasQuery := strings.Cut(remainder, "?")
	parts := strings.Split(path, "/")
	if len(parts) != 4 {
		return nil, ErrInvalidInvoice
	}
	invoice := &Invoice{}
	if parts[0] != omitted {
		id, err := consensus.ParseContractID(parts[0])
		if err != nil {
			return nil, fmt.Errorf("%w: contract: %v", ErrInvalidInvoice, err)
		}
		invoice.Contract = &id
	}
	if parts[1] != omitted {
		schema, err := baid64.Decode32(parts[1], baid64.SchemaIDOptions())
		if err != nil {
			return nil, fmt.Errorf("%w: schema: %v", ErrInvalidInvoice, err)
		}
		invoice.Schema = &schema
	}
	if parts[2] != omitted {
		state, err := ParseInvoiceState(parts[2])
		if err != nil {
			return nil, err
		}
		invoice.Assignment = &state
	}
	beneficiary, err := ParseBeneficiary(parts[3])
	if err != nil {
		return nil, err
	}
	invoice.Beneficiary = beneficiary

	params, err := parseQuery(query, hasQuery)
	if err != nil {
		return nil, err
	}
	for _, param := range params {
		switch param.Key {
		case "assignment_name":
			if !strict.ValidFieldName(param.Value) {
				return nil, fmt.Errorf("%w: assignment name %q", ErrInvalidInvoice, param.Value)
			}
			invoice.AssignmentName = param.Value
		case "expiry":
			expiry, err := strconv.ParseInt(param.Value, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("%w: expiry %q", ErrInvalidInvoice, param.Value)
			}
			invoice.Expiry = &expiry
		case "pk":
			key, err := hex.DecodeString(param.Value)
			if err != nil || len(key) != 32 {
				return nil, fmt.Errorf("%w: public key %q", ErrInvalidInvoice, param.Value)
			}
			invoice.PublicKey = hex.EncodeToString(key)
		case "enc":
			switch param.Value {
			case "0":
				invoice.Encryption = EncryptionUnsupported
			case "1":
				invoice.Encryption = EncryptionOptional
			default:
				return nil, fmt.Errorf("%w: encryption %q", ErrInvalidInvoice, param.Value)
			}
		case "endpoints":
			if param.Value == "" {
				return nil, ErrInvalidTransport
			}
			for _, raw := range strings.Split(param.Value, ",") {
				transport, err := ParseTransport(raw)
				if err != nil {
					return nil, err
				}
				invoice.Transports = append(invoice.Transports, transport)
			}
		default:
			invoice.UnknownQuery = upsertParam(invoice.UnknownQuery, param)
		}
	}
	return invoice, nil
}

func (i Invoice) String() string {
	contract := omitted
	if i.Contract != nil {
		contract = strings.TrimPrefix(i.Contract.String(), "rgb:")
	}
	schema := omitted
	if i.Schema != nil {
		opts := baid64.SchemaIDOptions()
		opts.Prefix, opts.Chunking, opts.Mnemonic = false, false, false
		schema, _ = baid64.Encode32(*i.Schema, opts)
	}
	assignment := omitted
	if i.Assignment != nil {
		assignment = i.Assignment.String()
	}
	var b strings.Builder
	b.WriteString("rgb:")
	b.WriteString(contract)
	b.WriteByte('/')
	b.WriteString(schema)
	b.WriteByte('/')
	b.WriteString(assignment)
	b.WriteByte('/')
	b.WriteString(i.Beneficiary.String())
	params := make([]QueryParam, 0, 3+len(i.UnknownQuery))
	if i.AssignmentName != "" {
		params = append(params, QueryParam{Key: "assignment_name", Value: i.AssignmentName})
	}
	if i.Expiry != nil {
		params = append(params, QueryParam{Key: "expiry", Value: strconv.FormatInt(*i.Expiry, 10)})
	}
	if i.PublicKey != "" {
		params = append(params, QueryParam{Key: "pk", Value: i.PublicKey})
	}
	switch i.Encryption {
	case EncryptionUnsupported:
		params = append(params, QueryParam{Key: "enc", Value: "0"})
	case EncryptionOptional:
		params = append(params, QueryParam{Key: "enc", Value: "1"})
	}
	if len(i.Transports) > 0 {
		values := make([]string, 0, len(i.Transports))
		for _, transport := range i.Transports {
			values = append(values, transport.String())
		}
		params = append(params, QueryParam{Key: "endpoints", Value: strings.Join(values, ",")})
	}
	params = append(params, i.UnknownQuery...)
	for index, param := range params {
		if index == 0 {
			b.WriteByte('?')
		} else {
			b.WriteByte('&')
		}
		b.WriteString(percentEncode(param.Key))
		b.WriteByte('=')
		b.WriteString(percentEncode(param.Value))
	}
	return b.String()
}

func parseQuery(query string, present bool) ([]QueryParam, error) {
	if !present {
		return nil, nil
	}
	if query == "" {
		return nil, nil
	}
	params := make([]QueryParam, 0)
	for _, raw := range strings.Split(query, "&") {
		keyRaw, valueRaw, ok := strings.Cut(raw, "=")
		if !ok {
			return nil, fmt.Errorf("%w: query %q", ErrInvalidInvoice, raw)
		}
		key, err := url.PathUnescape(keyRaw)
		if err != nil {
			return nil, ErrInvalidInvoice
		}
		value, err := url.PathUnescape(valueRaw)
		if err != nil {
			return nil, ErrInvalidInvoice
		}
		params = upsertParam(params, QueryParam{Key: key, Value: value})
	}
	return params, nil
}

func upsertParam(params []QueryParam, next QueryParam) []QueryParam {
	for index := range params {
		if params[index].Key == next.Key {
			params[index].Value = next.Value
			return params
		}
	}
	return append(params, next)
}

func percentEncode(value string) string {
	const hexChars = "0123456789ABCDEF"
	var b strings.Builder
	for _, char := range []byte(value) {
		if char < 0x20 || char == 0x7f || char >= 0x80 || strings.ContainsRune(" \"#<>[]&=", rune(char)) {
			b.WriteByte('%')
			b.WriteByte(hexChars[char>>4])
			b.WriteByte(hexChars[char&15])
		} else {
			b.WriteByte(char)
		}
	}
	return b.String()
}

func ParseChainNet(value string) (ChainNet, error) {
	network := ChainNet(value)
	switch network {
	case BitcoinMainnet, BitcoinTestnet3, BitcoinTestnet4, BitcoinSignet,
		BitcoinSignetCustom, BitcoinRegtest, LiquidMainnet, LiquidTestnet:
		return network, nil
	default:
		return "", fmt.Errorf("%w: network %q", ErrInvalidBeneficiary, value)
	}
}

func ParseTransport(value string) (Transport, error) {
	kind, host, ok := strings.Cut(value, "://")
	if !ok || host == "" {
		return Transport{}, fmt.Errorf("%w: %q", ErrInvalidTransport, value)
	}
	switch kind {
	case "rpc":
		return Transport{Kind: TransportJSONRPC, Host: host}, nil
	case "rpcs":
		return Transport{Kind: TransportJSONRPC, TLS: true, Host: host}, nil
	case "http":
		return Transport{Kind: TransportRESTHTTP, Host: host}, nil
	case "https":
		return Transport{Kind: TransportRESTHTTP, TLS: true, Host: host}, nil
	case "ws":
		return Transport{Kind: TransportWebSockets, Host: host}, nil
	case "wss":
		return Transport{Kind: TransportWebSockets, TLS: true, Host: host}, nil
	case "storm":
		return Transport{Kind: TransportStorm, Host: host}, nil
	default:
		return Transport{}, fmt.Errorf("%w: %q", ErrInvalidTransport, value)
	}
}

func (t Transport) String() string {
	switch t.Kind {
	case TransportJSONRPC:
		if t.TLS {
			return "rpcs://" + t.Host
		}
		return "rpc://" + t.Host
	case TransportRESTHTTP:
		if t.TLS {
			return "https://" + t.Host
		}
		return "http://" + t.Host
	case TransportWebSockets:
		if t.TLS {
			return "wss://" + t.Host
		}
		return "ws://" + t.Host
	case TransportStorm:
		return "storm://_/"
	default:
		return ""
	}
}

func ParseInvoiceState(value string) (InvoiceState, error) {
	if value == "" {
		return InvoiceState{Kind: StateVoid}, nil
	}
	if amount, err := ParseAmount(value); err == nil {
		return InvoiceState{Kind: StateAmount, Amount: amount}, nil
	}
	fraction, token, ok := strings.Cut(value, "@")
	if !ok {
		return InvoiceState{}, fmt.Errorf("%w: %q", ErrInvalidState, value)
	}
	f, err := strconv.ParseUint(fraction, 10, 64)
	if err != nil {
		return InvoiceState{}, fmt.Errorf("%w: fraction %q", ErrInvalidState, fraction)
	}
	i, err := strconv.ParseUint(token, 10, 32)
	if err != nil {
		return InvoiceState{}, fmt.Errorf("%w: token index %q", ErrInvalidState, token)
	}
	return InvoiceState{Kind: StateAllocation, Fraction: f, TokenIndex: uint32(i)}, nil
}

func (s InvoiceState) String() string {
	switch s.Kind {
	case StateVoid:
		return ""
	case StateAmount:
		return s.Amount.String()
	case StateAllocation:
		return strconv.FormatUint(s.Fraction, 10) + "@" + strconv.FormatUint(uint64(s.TokenIndex), 10)
	default:
		return ""
	}
}

func ParseBeneficiary(value string) (Beneficiary, error) {
	netText, payload, ok := strings.Cut(value, ":")
	if !ok || payload == "" {
		return Beneficiary{}, ErrInvalidBeneficiary
	}
	network, err := ParseChainNet(netText)
	if err != nil {
		return Beneficiary{}, err
	}
	if seal, err := consensus.ParseSecretSeal(payload); err == nil {
		return Beneficiary{Network: network, Kind: BeneficiaryBlindedSeal, BlindedSeal: seal}, nil
	}
	witnessText, internalText, hasInternal := strings.Cut(payload, "+")
	witness, err := baid64.Decode(witnessText, 33, baid64.WitnessVoutOptions())
	if err != nil {
		return Beneficiary{}, fmt.Errorf("%w: %v", ErrInvalidBeneficiary, err)
	}
	if witness[0] < 1 || witness[0] > 5 {
		return Beneficiary{}, fmt.Errorf("%w: witness type %d", ErrInvalidBeneficiary, witness[0])
	}
	// A P2WSH payload is an arbitrary 32-byte script hash. Only P2TR stores an
	// x-only public key and therefore needs to lift to a secp256k1 point.
	if witness[0] == pay2VoutP2TR && !validXOnly(witness[1:]) {
		return Beneficiary{}, fmt.Errorf("%w: invalid witness key/hash", ErrInvalidBeneficiary)
	}
	var witnessArray [33]byte
	copy(witnessArray[:], witness)
	beneficiary := Beneficiary{Network: network, Kind: BeneficiaryWitnessVout, WitnessVout: witnessArray}
	if hasInternal {
		decoded, err := hex.DecodeString(internalText)
		if err != nil || !validXOnly(decoded) {
			return Beneficiary{}, fmt.Errorf("%w: invalid internal key", ErrInvalidBeneficiary)
		}
		var internal [32]byte
		copy(internal[:], decoded)
		beneficiary.InternalXOnly = &internal
	}
	return beneficiary, nil
}

func (b Beneficiary) String() string {
	prefix := string(b.Network) + ":"
	switch b.Kind {
	case BeneficiaryBlindedSeal:
		return prefix + b.BlindedSeal.String()
	case BeneficiaryWitnessVout:
		encoded, err := baid64.Encode(b.WitnessVout[:], baid64.WitnessVoutOptions())
		if err != nil {
			return ""
		}
		if b.InternalXOnly != nil {
			encoded += "+" + hex.EncodeToString(b.InternalXOnly[:])
		}
		return prefix + encoded
	default:
		return ""
	}
}
