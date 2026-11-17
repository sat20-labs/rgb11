package invoicing

import (
	"strings"
	"testing"
)

func TestRC1InvoicePreferences(t *testing.T) {
	const key = "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a"
	for _, tc := range []struct {
		query, canonical string
		enc              Encryption
	}{
		{"", "", EncryptionRequired},
		{"?pk=" + strings.ToUpper(key), "?pk=" + key, EncryptionRequired},
		{"?enc=0", "?enc=0", EncryptionUnsupported},
		{"?enc=1", "?enc=1", EncryptionOptional},
		{"?enc=1&pk=" + key, "?pk=" + key + "&enc=1", EncryptionOptional},
	} {
		got, err := Parse(niaInvoice + tc.query)
		if err != nil {
			t.Fatal(err)
		}
		if got.Encryption != tc.enc || got.String() != niaInvoice+tc.canonical {
			t.Fatalf("wrong canonical invoice: %+v %s", got, got.String())
		}
		if len(got.UnknownQuery) != 0 {
			t.Fatal("known encryption fields leaked into unknown query")
		}
	}
	for _, query := range []string{"?pk=bad", "?pk=", "?pk=" + key + "00", "?enc=", "?enc=2", "?enc=true"} {
		if _, err := Parse(niaInvoice + query); err == nil {
			t.Fatalf("accepted %s", query)
		}
	}
}
