package strict_types

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestRC2NativeAnchorBytes(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc2/supplemental/anchor-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Opret  string `json:"opretHex"`
		Tapret string `json:"tapretHex"`
	}
	if err = json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	r, err := RC2Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{vectors.Opret, vectors.Tapret} {
		encoded, err := hex.DecodeString(v)
		if err != nil {
			t.Fatal(err)
		}
		value, err := r.Decode("BPCore", "AnchorDbcProof", encoded)
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Encode("BPCore", "AnchorDbcProof", value)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, encoded) {
			t.Fatal("native Rust anchor bytes differ")
		}
	}
}
