package consignment

import (
	"errors"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
	"testing"
)

func TestSideBranchBounds(t *testing.T) {
	genesis, first, last, other := [32]byte{1}, [32]byte{2}, [32]byte{3}, [32]byte{4}
	oldBundle, endBundle, otherBundle := [32]byte{11}, [32]byte{12}, [32]byte{13}
	for _, tc := range []struct {
		name                          string
		transfer, complete            bool
		multiTip, sameBundle, wantOld bool
	}{
		{name: "unique_tip", transfer: true, complete: true, wantOld: true},
		{name: "undisclosed_operation", transfer: true},
		{name: "multiple_tips", transfer: true, complete: true, multiTip: true},
		{name: "contract", complete: true},
		{name: "same_bundle", transfer: true, complete: true, sameBundle: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph := map[[32]byte]validatedOp{genesis: {}, first: {bundle: oldBundle, parents: [][32]byte{genesis}}, last: {bundle: endBundle, parents: [][32]byte{first}}}
			bundles := map[[32]byte][][32]byte{oldBundle: {first}, endBundle: {last}}
			if tc.multiTip {
				graph[other] = validatedOp{bundle: otherBundle, parents: [][32]byte{genesis}}
				bundles[otherBundle] = [][32]byte{other}
			}
			if tc.sameBundle {
				graph[first] = validatedOp{bundle: endBundle, parents: [][32]byte{genesis}}
				delete(bundles, oldBundle)
				bundles[endBundle] = [][32]byte{first, last}
			}
			transfer := "false"
			if tc.transfer {
				transfer = "true"
			}
			value := strict_types.Value{Kind: strict_types.ValueStruct, Fields: []strict_types.Field{
				{Name: "transfer", Value: strict_types.Value{Kind: strict_types.ValueEnum, Name: transfer}},
			}}
			spent := map[schemas.InputRef]struct{}{
				{OperationID: genesis}: {},
				{OperationID: first}:   {},
			}
			historical, err := historicalSideOps(value, graph, bundles, spent, tc.complete, nil)
			if err != nil || historical[first] != tc.wantOld {
				t.Fatalf("historical ancestor=%v want=%v error=%v", historical[first], tc.wantOld, err)
			}
			if historical[last] || historical[other] {
				t.Fatal("terminal or unrelated branch classified as historical ancestor")
			}
		})
	}
}

type sideResolver struct {
	vectorResolver
	evidence OutpointEvidence
	err      error
}

func (r sideResolver) ResolveRGB11Outpoint(Outpoint) (OutpointEvidence, error) {
	return r.evidence, r.err
}

func TestSideBranchEvidence(t *testing.T) {
	for _, tc := range []struct {
		name             string
		evidence         OutpointEvidence
		resolverErr      error
		historical, keep bool
		want             error
	}{
		{name: "spent_ancestor", evidence: OutpointEvidence{Known: true, Exists: true, Spent: true}, historical: true},
		{name: "unspent_ancestor", evidence: OutpointEvidence{Known: true, Exists: true}, historical: true, keep: true},
		{name: "spent_terminal", evidence: OutpointEvidence{Known: true, Exists: true, Spent: true}, want: ErrOutpointSpend},
		{name: "unknown_ancestor", evidence: OutpointEvidence{Exists: true, Spent: true}, historical: true, want: ErrOutpointUnknown},
		{name: "missing_ancestor", evidence: OutpointEvidence{Known: true, Spent: true}, historical: true, want: ErrOutpointUnknown},
		{name: "resolver_error", evidence: OutpointEvidence{Known: true, Exists: true, Spent: true}, resolverErr: errors.New("offline"), historical: true, want: ErrOutpointUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keep, err := verifyProjectedOutpoint(sideResolver{evidence: tc.evidence, err: tc.resolverErr}, Outpoint{}, tc.historical)
			if keep != tc.keep || !errors.Is(err, tc.want) {
				t.Fatalf("keep=%v error=%v; want keep=%v error=%v", keep, err, tc.keep, tc.want)
			}
		})
	}
}
