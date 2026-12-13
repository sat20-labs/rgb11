package consignment

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

func rc2TestValue(transfer bool) strict_types.Value {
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
	}}
}

type rc2NetworkResolver struct {
	vectorResolver
	network []byte
}

func (r rc2NetworkResolver) CheckRGB11ChainNet(value strict_types.Value) error {
	raw, ok := value.Bytes()
	if !ok || !bytes.Equal(raw, r.network) {
		return errors.New("node network differs")
	}
	return nil
}

func TestRC2NetworkBinding(t *testing.T) {
	value := rc2TestValue(true)
	if !errors.Is(checkChainNet(value, vectorResolver{}), ErrChainNetUnverified) {
		t.Fatal("unchecked resolver accepted")
	}
	if err := checkChainNet(value, rc2NetworkResolver{network: []byte{0, 1}}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(checkChainNet(value, rc2NetworkResolver{network: []byte{0, 2}}), ErrChainNetUnverified) {
		t.Fatal("wrong network accepted")
	}
}
func TestRC2MissingClaimsFailClosed(t *testing.T) {
	obligation := schemas.LockClaim{OperationID: [32]byte{1}, Amount: 7, BeforeBlock: 8}
	if err := confirmClaims(strict_types.Value{}, nil, nil); err != nil {
		t.Fatal("ordinary asset acquired external dependency", err)
	}
	if !errors.Is(confirmClaims(strict_types.Value{}, []schemas.LockClaim{obligation}, nil), ErrClaimsPending) {
		t.Fatal("missing claim resolver accepted")
	}
	p := &PendingValidation{consignment: pendingConsignment{pending: pendingValidation{
		claims: []schemas.LockClaim{obligation}, witnesses: [][32]byte{{1}},
	}}}
	a, w := p.Claims(), p.Witnesses()
	a[0].Amount = 0
	w[0][0] = 0
	if p.consignment.pending.claims[0].Amount != 7 || p.consignment.pending.witnesses[0][0] != 1 {
		t.Fatal("pending obligations exposed mutable storage")
	}
}
func TestRC2RevalidationResets(t *testing.T) {
	c := &Container{ConsensusValid: true}
	if _, err := c.Validate(nil); err == nil || c.ConsensusValid {
		t.Fatal("stale successful validation survived failure")
	}
	c.ConsensusValid = true
	if _, err := c.ValidateWithClaims(nil, nil); err == nil || c.ConsensusValid {
		t.Fatal("stale successful validation survived missing resolver")
	}
}
