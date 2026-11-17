package consignment

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

func rc1TestValue(transfer bool) strict_types.Value {
	tag := uint8(0)
	if transfer {
		tag = 1
	}
	return strict_types.Value{Kind: strict_types.ValueStruct, Fields: []strict_types.Field{
		{Name: "version", Value: strict_types.Value{Kind: strict_types.ValueEnum, Tag: 1}},
		{Name: "transfer", Value: strict_types.Value{Kind: strict_types.ValueEnum, Tag: tag}},
		{Name: "genesis", Value: strict_types.Value{Kind: strict_types.ValueStruct, Fields: []strict_types.Field{
			{Name: "chainNet", Value: strict_types.Value{Kind: strict_types.ValueBytes, Raw: []byte{0, 1}}},
		}}},
		{Name: "bundles", Value: strict_types.Value{Kind: strict_types.ValueList}},
		{Name: "terminals", Value: strict_types.Value{Kind: strict_types.ValueMap}},
	}}
}

type rc1NetworkResolver struct {
	vectorResolver
	network []byte
}

func (r rc1NetworkResolver) CheckRGB11ChainNet(value strict_types.Value) error {
	raw, ok := value.Bytes()
	if !ok || !bytes.Equal(raw, r.network) {
		return errors.New("node network differs")
	}
	return nil
}

func TestRC1NetworkBinding(t *testing.T) {
	value := rc1TestValue(true)
	if !errors.Is(checkChainNet(value, vectorResolver{}), ErrChainNetUnverified) {
		t.Fatal("unchecked resolver accepted")
	}
	if err := checkChainNet(value, rc1NetworkResolver{network: []byte{0, 1}}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(checkChainNet(value, rc1NetworkResolver{network: []byte{0, 2}}), ErrChainNetUnverified) {
		t.Fatal("wrong network accepted")
	}
}
func TestRC1MissingAnchorsFailClosed(t *testing.T) {
	obligation := schemas.ExternalAnchor{OperationID: [32]byte{1}, Amount: 7, AfterBlock: 8}
	if err := confirmAnchors(strict_types.Value{}, nil, nil); err != nil {
		t.Fatal("ordinary asset acquired external dependency", err)
	}
	if !errors.Is(confirmAnchors(strict_types.Value{}, []schemas.ExternalAnchor{obligation}, nil), ErrExternalAnchorsPending) {
		t.Fatal("missing anchor resolver accepted")
	}
	p := &PendingValidation{anchors: []schemas.ExternalAnchor{obligation}, witnesses: [][32]byte{{1}}}
	a, w := p.ExternalAnchors(), p.Witnesses()
	a[0].Amount = 0
	w[0][0] = 0
	if p.anchors[0].Amount != 7 || p.witnesses[0][0] != 1 {
		t.Fatal("pending obligations exposed mutable storage")
	}
}
func TestRC1TerminalMissingBundle(t *testing.T) {
	v := rc1TestValue(true)
	for i := range v.Fields {
		if v.Fields[i].Name == "terminals" {
			v.Fields[i].Value.Entries = []strict_types.Entry{{Key: strict_types.Value{Kind: strict_types.ValueBytes, Raw: make([]byte, 32)}, Value: strict_types.Value{Kind: strict_types.ValueSet}}}
		}
	}
	if !errors.Is(validateTerminals(v, nil), ErrTerminalMismatch) {
		t.Fatal("absent terminal bundle accepted")
	}
}
func TestRC1RevalidationResets(t *testing.T) {
	c := &Container{ConsensusValid: true}
	if _, err := c.Validate(nil); err == nil || c.ConsensusValid {
		t.Fatal("stale successful validation survived failure")
	}
	c.ConsensusValid = true
	if _, err := c.ValidateWithAnchors(nil, nil); err == nil || c.ConsensusValid {
		t.Fatal("stale successful validation survived missing resolver")
	}
}
