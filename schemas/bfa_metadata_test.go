package schemas_test

import (
	"errors"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/consignment"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

func TestRC4BfaMetadata(t *testing.T) {
	raw, err := os.ReadFile("../testvectors/rc4/bfa-example.rgb")
	if err != nil {
		t.Fatal(err)
	}
	container, err := consignment.DecodeFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	schema, types := container.SchemaValues()
	genesis, _ := container.Value.Field("genesis")
	location, err := schemas.BfaBridgeLocation(genesis)
	if err != nil || location.ChainID != 1 {
		t.Fatalf("bridge=%+v err=%v", location, err)
	}
	metadata, err := schemas.ExtractGenesisAssetMetadata(schema, types, genesis)
	if err != nil || metadata.RejectListURL == "" || metadata.RejectListEVM != nil {
		t.Fatalf("metadata=%+v err=%v", metadata, err)
	}

	// This is a metadata-parser negative case, not a valid modified contract.
	// Reuse the official bridge payload for an EVM-hosted reject list. Both
	// variants contain EvmContract; only their enum discriminants differ.
	altered := genesis.Clone()
	globals, _ := altered.Field("globals")
	globals = globals.Unwrap()
	var bridge []byte
	for _, entry := range globals.Entries {
		id, _ := testNumber(entry.Key)
		if id == 3008 {
			v := entry.Value.Unwrap()
			bridge, _ = v.Items[0].Bytes()
		}
	}
	if len(bridge) == 0 {
		t.Fatal("official bridge payload missing")
	}
	bridge[0] = 1
	for i := range globals.Entries {
		id, _ := testNumber(globals.Entries[i].Key)
		if id == 3010 {
			values := globals.Entries[i].Value.Unwrap()
			values.Items[0] = strict_types.Value{Kind: strict_types.ValueBytes, Raw: bridge}
		}
	}
	policy, err := schemas.BfaRejectList(altered)
	if err != nil || policy == nil || policy.EVM == nil || *policy.EVM != location {
		t.Fatalf("policy=%+v err=%v", policy, err)
	}
	metadata, err = schemas.ExtractGenesisAssetMetadata(schema, types, altered)
	if !errors.Is(err, schemas.ErrUnsupportedRejectList) || metadata.RejectListEVM == nil {
		t.Fatalf("EVM policy silently dropped: %+v %v", metadata, err)
	}
}
