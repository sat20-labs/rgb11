package consignment

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Replay recorded Regtest evidence and synthetic claim answers only.
// None of these tests communicate with Bitcoin or the bridge.
type rc3SequenceReplay struct {
	headers       map[uint32]*wire.BlockHeader
	txmap         map[[32]byte]WitnessEvidence
	spent         map[Outpoint][32]byte
	outputs       map[Outpoint]bool
	archiveSecond bool
	events        []string
}

func rc3SequenceEvidence(t *testing.T, name, digest string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "reference", "live-regtest", "evidence", name))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
		t.Fatalf("%s SHA256=%s want=%s", name, got, digest)
	}
	return raw
}

func rc3SequenceReadBlock(t *testing.T, name, digest, expectedHash, headerDigest string) *wire.MsgBlock {
	t.Helper()
	rawHex := rc3SequenceEvidence(t, name+".btc-block.hex", digest)
	raw, err := hex.DecodeString(string(bytes.TrimSpace(rawHex)))
	if err != nil {
		t.Fatal(err)
	}
	block := new(wire.MsgBlock)
	reader := bytes.NewReader(raw)
	if err := block.Deserialize(reader); err != nil || reader.Len() != 0 {
		t.Fatalf("recorded block %s decode: remaining=%d err=%v", name, reader.Len(), err)
	}
	if got := block.BlockHash().String(); got != expectedHash {
		t.Fatalf("%s block hash=%s want=%s", name, got, expectedHash)
	}
	headerHex := rc3SequenceEvidence(t, name+".btc-header.hex", headerDigest)
	headerRaw, err := hex.DecodeString(string(bytes.TrimSpace(headerHex)))
	if err != nil {
		t.Fatal(err)
	}
	var encodedHeader bytes.Buffer
	if err := block.Header.Serialize(&encodedHeader); err != nil || !bytes.Equal(headerRaw, encodedHeader.Bytes()) {
		t.Fatalf("%s header does not match recorded block: %v", name, err)
	}
	hashes := make([]chainhash.Hash, 0, len(block.Transactions))
	for _, tx := range block.Transactions {
		hashes = append(hashes, tx.TxHash())
	}
	if len(hashes) == 0 {
		t.Fatalf("no transactions in recorded %s", name)
	}
	for len(hashes) > 1 {
		if len(hashes)%2 == 1 {
			hashes = append(hashes, hashes[len(hashes)-1])
		}
		for i := 0; i < len(hashes); i += 2 {
			var data [64]byte
			copy(data[:32], hashes[i][:])
			copy(data[32:], hashes[i+1][:])
			hashes[i/2] = chainhash.DoubleHashH(data[:])
		}
		hashes = hashes[:len(hashes)/2]
	}
	if hashes[0] != block.Header.MerkleRoot {
		t.Fatalf("%s Merkle root mismatch", name)
	}
	return block
}

const (
	rc3SequenceRustFirst  = "8f447495205d58c6c6df2b79e540681afce999be97b420f96759f48f5da3337f"
	rc3SequenceRustSecond = "4452855796336f512249e35d021b1af380a80ed31eb67140226d8581cdcb3db9"
)

// Replays published captured blocks from the prior isolated live run. Current
// outputs are checked against outputs/spends in these four recorded blocks,
// not against decoded RGB state. This is not a new/live best-chain lookup.
func rc3SequenceReplayResolver(t *testing.T) *rc3SequenceReplay {
	t.Helper()
	result := &rc3SequenceReplay{
		headers: make(map[uint32]*wire.BlockHeader), txmap: make(map[[32]byte]WitnessEvidence),
		spent: make(map[Outpoint][32]byte), outputs: make(map[Outpoint]bool),
	}
	type row struct{ name, digest, header, hash, expectedTx string }
	rows := []row{
		{"rust-witness-1", "db4dc1daffb0732df2f62a9b9430d8a86c62d4b108fa71454d58db49fa635846", "81ac8b4ccba8044d7108390f94c646393da096c29ff4e9b6523c60ac81d93934", "662a955ae1f8c920ca953ea2298e2344b1e6cc5fb71878e69f687936691fe53b", rc3SequenceRustFirst},
		{"rust-witness-2", "29bbbcdea25cde3bd6629194d198d050e2ec7ec54d47760caa68ec28968a190a", "2c4f4e699ed23c230c5f0e9813b158cc33e45a9a3fec23793461494db0cef6c0", "74f76e51c9800a9cf36f36ad5f92525e3afa02c8e421a6aebad20aa8d5e9f1c8", rc3SequenceRustSecond},
		{"go-funding", "4ee5b28af0c186623052705ed42c9849eda4260bdab4afdb44630bfd7c1d9a8b", "67d8ccf53ac3bc4087f51c84c6b2e0227d7e224f94b9bcc0c0f468b541664c85", "1675fd5f8b2cc648d56b1dd60b89d18326ec319643279969a691678c23132204", "c504690a452e2cdf98f8be61f51c6bbe8f16d1f7edfcc4a785e687dcdbebb17e"},
		{"go-witness", "395f319de3163cd2388bf9db86e59ed1a63594314106fc0aaf4b886aef1e0102", "f82f0c2b35fb6f689b64fd70c88d68467210991032606ab4bec1304775e93655", "2fc029c60e50636f27ece11b25d0121890f1fc8ce5b0995a688074fa17cde71f", "26133e0dcba1a35b406daedac149e3587f6da6360c016fab62a5fc24f14db57c"},
	}
	var prev chainhash.Hash
	for i, x := range rows {
		height := uint32(106 + i)
		block := rc3SequenceReadBlock(t, x.name, x.digest, x.hash, x.header)
		if i > 0 && block.Header.PrevBlock != prev {
			t.Fatalf("captured chain not consecutive at height %d", height)
		}
		prev = block.BlockHash()
		result.headers[height] = &block.Header
		found := false
		for _, tx := range block.Transactions {
			txid := tx.TxHash()
			if txid.String() == x.expectedTx {
				var raw bytes.Buffer
				if err := tx.Serialize(&raw); err != nil {
					t.Fatal(err)
				}
				result.txmap[txid] = WitnessEvidence{RawTx: raw.Bytes(), State: WitnessMined, BlockHeight: height, BlockHash: prev.String()}
				found = true
			}
			for v := range tx.TxOut {
				result.outputs[Outpoint{TxID: txid, Vout: uint32(v)}] = true
			}
			for _, in := range tx.TxIn {
				p := Outpoint{TxID: in.PreviousOutPoint.Hash, Vout: in.PreviousOutPoint.Index}
				result.spent[p] = txid
			}
		}
		if !found {
			t.Fatalf("no expected tx in height %d: %s", height, x.expectedTx)
		}
	}
	return result
}

func (r *rc3SequenceReplay) CheckRGB11ChainNet(v strict_types.Value) error {
	r.events = append(r.events, "net")
	if v.Unwrap().Tag != 4 {
		return ErrChainNetUnverified
	}
	return nil
}
func (r *rc3SequenceReplay) GetBlockHeader(height uint32) (*wire.BlockHeader, error) {
	r.events = append(r.events, fmt.Sprintf("header:%d", height))
	h, ok := r.headers[height]
	if !ok {
		return nil, ErrWitnessUnresolved
	}
	return h, nil
}
func (r *rc3SequenceReplay) ResolveRGB11Witness(id [32]byte) (WitnessEvidence, error) {
	hash := chainhash.Hash(id).String()
	r.events = append(r.events, "witness:"+hash)
	if hash == rc3SequenceRustFirst {
		return WitnessEvidence{}, errors.New("SPV-only witness was queried via full tx")
	}
	e, ok := r.txmap[id]
	if !ok {
		return WitnessEvidence{}, ErrWitnessUnresolved
	}
	if r.archiveSecond && hash == rc3SequenceRustSecond {
		e.State = WitnessArchived
	}
	return e, nil
}
func rc3SequenceOutpoint(p Outpoint) string {
	return fmt.Sprintf("outpoint:%s:%d", chainhash.Hash(p.TxID), p.Vout)
}
func (r *rc3SequenceReplay) ResolveRGB11Outpoint(p Outpoint) (OutpointEvidence, error) {
	r.events = append(r.events, rc3SequenceOutpoint(p))
	if !r.outputs[p] {
		return OutpointEvidence{}, ErrOutpointUnknown
	}
	e := OutpointEvidence{Known: true, Exists: true}
	if id, ok := r.spent[p]; ok {
		e.Spent, e.SpendingTxID = true, &id
	}
	return e, nil
}

func rc3SequenceSortedOutpoints(e []string, prefix []string) []string {
	if len(e) < len(prefix) || !slices.Equal(e[:len(prefix)], prefix) {
		return nil
	}
	tail := append([]string(nil), e[len(prefix):]...)
	for _, event := range tail {
		if !strings.HasPrefix(event, "outpoint:") {
			return nil
		}
	}
	sort.Strings(tail)
	return append(append([]string(nil), prefix...), tail...)
}

func rc3SequenceCheckReport(t *testing.T, v Validation, witnesses, transitions int, amounts []uint64) {
	t.Helper()
	if !v.ConsensusValid || v.PreparedValid || v.MinedWitnesses != witnesses || v.Bundles != witnesses ||
		v.Anchors != witnesses || v.Transitions != transitions || v.PendingWitnesses != 0 || v.PreparedWitnesses != 0 ||
		len(v.Claims) != 0 || len(v.InvalidSpvProofs) != 0 {
		t.Fatalf("unexpected NIA report: %+v", v)
	}
	var got []uint64
	for _, st := range v.CurrentStates {
		if st.State.Class != "fungible" {
			t.Fatalf("unexpected NIA state class: %+v", st.State)
		}
		got = append(got, st.State.Amount)
	}
	slices.Sort(got)
	if !slices.Equal(got, amounts) {
		t.Fatalf("NIA projected amounts %v want %v", got, amounts)
	}
}

func rc3SequenceComparable(v Validation) Validation {
	v.CurrentStates = append([]ValidatedState(nil), v.CurrentStates...)
	sort.Slice(v.CurrentStates, func(i, j int) bool {
		return rc3SequenceOutpoint(v.CurrentStates[i].Outpoint) < rc3SequenceOutpoint(v.CurrentStates[j].Outpoint)
	})
	return v
}

func TestRC3OrdinaryValidateRecordedNIAReplay(t *testing.T) {
	for _, x := range []struct {
		name, digest string
		events       []string
		amounts      []uint64
	}{
		{
			"rust-to-go-transfer", "0703a561f4d121fc89086c334b7c4d969514df080e407252d6b21c5a6cdabe5f",
			[]string{"net", "header:106", "witness:" + rc3SequenceRustSecond},
			[]uint64{200, 200, 200},
		},
		{
			"go-origin-transfer", "52ccb27b5a9e6d241ef3843d4d3ce9f29ecf3837a92b0c2b20c543abbc0244a3",
			[]string{"net", "witness:26133e0dcba1a35b406daedac149e3587f6da6360c016fab62a5fc24f14db57c"},
			[]uint64{321, 913},
		},
	} {
		t.Run(x.name, func(t *testing.T) {
			raw := rc3SequenceEvidence(t, x.name+".rgb", x.digest)
			c, err := DecodeFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			r := rc3SequenceReplayResolver(t)
			direct, err := c.Validate(r)
			if err != nil || !c.ConsensusValid {
				t.Fatalf("ordinary validation: consensus=%t calls=%v error=%v", c.ConsensusValid, r.events, err)
			}
			rc3SequenceCheckReport(t, direct, len(x.events)-1, len(x.events)-1, x.amounts)
			directEvents := rc3SequenceSortedOutpoints(r.events, x.events)
			if directEvents == nil || len(directEvents) != len(x.events)+len(direct.CurrentStates) {
				t.Fatalf("unexpected direct resolver trace: %v", r.events)
			}
			r.events = nil
			p, err := c.ValidateDeterministic()
			if err != nil || p == nil || c.ConsensusValid || len(r.events) != 0 {
				t.Fatalf("phase one produced errors, stale validity or requests: pending=%t valid=%t calls=%v err=%v", p != nil, c.ConsensusValid, r.events, err)
			}
			phased, err := p.Finalize(r, nil)
			if err != nil || c.ConsensusValid {
				t.Fatalf("pending finalization: consensus=%t calls=%v err=%v", c.ConsensusValid, r.events, err)
			}
			if got := rc3SequenceSortedOutpoints(r.events, x.events); !slices.Equal(got, directEvents) {
				t.Fatalf("direct vs phased resolver calls: %v != %v", directEvents, got)
			}
			if !reflect.DeepEqual(rc3SequenceComparable(direct), rc3SequenceComparable(phased)) {
				t.Fatalf("direct vs phased report: %+v != %+v", direct, phased)
			}
			t.Logf("recorded direct/phased both %d mined witnesses, %d transitions, current amounts %v, requests %v", direct.MinedWitnesses, direct.Transitions, x.amounts, directEvents)
			if x.name == "rust-to-go-transfer" {
				r.events = nil
				_, err = c.Validate(r)
				if err != nil || !c.ConsensusValid {
					t.Fatalf("reset test could not establish valid original: %v", err)
				}
				r.events = nil
				r.archiveSecond = true
				fail, err := c.Validate(r)
				if !errors.Is(err, ErrWitnessArchived) || c.ConsensusValid || fail.ConsensusValid ||
					len(fail.CurrentStates) != 0 || !slices.Equal(r.events, x.events) || fail.Transitions != 1 || fail.MinedWitnesses != 1 {
					t.Fatalf("stale flag/report or flow changed after archived witness: consensus=%t, %v, calls=%v err=%v", c.ConsensusValid, fail, r.events, err)
				}
			}
		})
	}
}

type rc3SequenceBFA struct {
	*bfaFinalResolver
	events []string
}

func (r *rc3SequenceBFA) CheckRGB11ChainNet(v strict_types.Value) error {
	r.events = append(r.events, "net")
	return r.bfaFinalResolver.CheckRGB11ChainNet(v)
}
func (r *rc3SequenceBFA) ResolveRGB11Witness(id [32]byte) (WitnessEvidence, error) {
	r.events = append(r.events, "witness:"+chainhash.Hash(id).String())
	return r.bfaFinalResolver.ResolveRGB11Witness(id)
}
func (r *rc3SequenceBFA) RGB11EVMChainID() (uint64, error) {
	r.events = append(r.events, "claim-chain")
	return r.bfaFinalResolver.RGB11EVMChainID()
}
func (r *rc3SequenceBFA) ConfirmRGB11Claim(l schemas.BridgeLocation, c schemas.LockClaim) (bool, error) {
	r.events = append(r.events, "claim:"+fmt.Sprintf("%x", c.LockID()))
	return r.bfaFinalResolver.ConfirmRGB11Claim(l, c)
}
func (r *rc3SequenceBFA) ResolveRGB11Outpoint(p Outpoint) (OutpointEvidence, error) {
	r.events = append(r.events, rc3SequenceOutpoint(p))
	return r.bfaFinalResolver.ResolveRGB11Outpoint(p)
}

func TestRC3OrdinaryValidateMockClaimReplay(t *testing.T) {
	c, base, _ := loadBfaFinal(t)
	r := &rc3SequenceBFA{bfaFinalResolver: base}
	prefix := []string{"net", "witness:" + chainhash.Hash(base.claim.WitnessTxID).String(), "witness:" + chainhash.Hash(base.transfer).String(), "claim-chain", "claim:" + fmt.Sprintf("%x", base.claim.LockID())}
	direct, err := c.ValidateWithClaims(r, r)
	if err != nil || !c.ConsensusValid || !direct.ConsensusValid || len(direct.Claims) != 1 || len(direct.CurrentStates) != 2 {
		t.Fatalf("ordinary mock claim evidence: events=%v report=%+v err=%v", r.events, direct, err)
	}
	events := rc3SequenceSortedOutpoints(r.events, prefix)
	if len(events) != len(prefix)+2 {
		t.Fatalf("expected chain→witnesses→claim→current, got %v", r.events)
	}
	r.events = nil
	p, err := c.ValidateDeterministic()
	if err != nil || p == nil || c.ConsensusValid || len(r.events) != 0 {
		t.Fatalf("phase one produced errors, stale validity or requests: pending=%t valid=%t calls=%v err=%v", p != nil, c.ConsensusValid, r.events, err)
	}
	phased, err := p.Finalize(r, r)
	if err != nil || c.ConsensusValid || !reflect.DeepEqual(rc3SequenceComparable(direct), rc3SequenceComparable(phased)) ||
		!slices.Equal(rc3SequenceSortedOutpoints(r.events, prefix), events) {
		t.Fatalf("phased vs direct mock claim evidence: %v, %+v, %v", r.events, phased, err)
	}
	t.Logf("synthetic BFA claim evidence (no live call): %v", events)
	r.events = nil
	base.claim.Amount--
	c.ConsensusValid = true
	bad, err := c.ValidateWithClaims(r, r)
	if !errors.Is(err, ErrClaimUnconfirmed) || c.ConsensusValid || bad.ConsensusValid ||
		!slices.Equal(r.events, prefix) || len(bad.CurrentStates) != 0 {
		t.Fatalf("bad claim must fail before querying current state: %+v events=%v valid=%t err=%v", bad, r.events, c.ConsensusValid, err)
	}
}

type rc3SequenceUnexpectedClaims struct{ events *[]string }

func (r rc3SequenceUnexpectedClaims) RGB11EVMChainID() (uint64, error) {
	*r.events = append(*r.events, "unexpected-claim-chain")
	return 0, errors.New("unexpected claim chain")
}
func (r rc3SequenceUnexpectedClaims) ConfirmRGB11Claim(schemas.BridgeLocation, schemas.LockClaim) (bool, error) {
	*r.events = append(*r.events, "unexpected-claim")
	return false, errors.New("unexpected claim")
}

func TestRC3OrdinaryValidateIntrinsicScriptBeforeResolver(t *testing.T) {
	for _, name := range []string{"ordinary", "with_claims"} {
		t.Run(name, func(t *testing.T) {
			c := rc3LoadCFAValidationFixture(t, "rc3/cfa_zero.rgb", "dcc8e17676b47193b788aa7bf919d83ca1b392e2dc8cad7f9c0f6fc970009abe")
			r := rc3NewNIAValidationResolver(t, c, false)
			c.ConsensusValid = true // an old success flag must be reset on entry
			var report Validation
			var err error
			switch name {
			case "ordinary":
				report, err = c.Validate(r)
			case "with_claims":
				report, err = c.ValidateWithClaims(r, rc3SequenceUnexpectedClaims{&r.events})
			}
			if !errors.Is(err, schemas.ErrSchemaScript) || report.ConsensusValid || c.ConsensusValid || len(report.CurrentStates) != 0 {
				t.Fatalf("expected intrinsic script failure: err=%v report=%+v original valid=%t", err, report, c.ConsensusValid)
			}
			if len(r.events) != 0 {
				t.Fatalf("intrinsic script failure must not consult resolver, got %v", r.events)
			}
			t.Logf("script error=%v calls=%v", err, r.events)
		})
	}
}

type rc3SequenceBfaArchived struct{ *rc3SequenceBFA }

func (r *rc3SequenceBfaArchived) ResolveRGB11Witness(id [32]byte) (WitnessEvidence, error) {
	if id == r.transfer {
		r.events = append(r.events, "witness:"+chainhash.Hash(id).String())
		return WitnessEvidence{State: WitnessArchived}, nil
	}
	return r.rc3SequenceBFA.ResolveRGB11Witness(id)
}

func TestRC3OrdinaryBFAArchivedRetainsPartialClaims(t *testing.T) {
	c, base, _ := loadBfaFinal(t)
	c.ConsensusValid = true
	r := &rc3SequenceBfaArchived{&rc3SequenceBFA{bfaFinalResolver: base}}
	report, err := c.ValidateWithClaims(r, r)
	prefix := []string{"net", "witness:" + chainhash.Hash(base.claim.WitnessTxID).String(), "witness:" + chainhash.Hash(base.transfer).String()}
	if !errors.Is(err, ErrWitnessArchived) || c.ConsensusValid || report.ConsensusValid || report.Transitions != 1 ||
		report.MinedWitnesses != 1 || len(report.CurrentStates) != 0 || len(report.Claims) != 1 ||
		report.Claims[0] != base.claim || !slices.Equal(r.events, prefix) {
		t.Fatalf("archived second witness report: %+v events=%v old-valid=%t (%v)", report, r.events, c.ConsensusValid, err)
	}
}

func TestRC3OrdinaryNilSentinelsAndPendingOwnership(t *testing.T) {
	c := rc3LoadCFAValidationFixture(t, "rc3/cfa_transfer.rgb", "046ff9161dc1b6fd9b239d0c9bd9d3d3984594ccc105d5b22e7e97fedbf12b02")
	c.ConsensusValid = true
	if report, err := c.Validate(nil); !errors.Is(err, ErrChainNetUnverified) || report.ConsensusValid || c.ConsensusValid {
		t.Fatalf("ordinary Validate(nil) sentinel or old flag changed: %+v (%v)", report, err)
	}
	c.ConsensusValid = true
	if report, err := c.ValidateWithClaims(nil, nil); !errors.Is(err, ErrWitnessUnresolved) || report.ConsensusValid || c.ConsensusValid {
		t.Fatalf("ValidateWithClaims(nil) sentinel or old flag changed: %+v (%v)", report, err)
	}
	borrowed, err := c.buildPendingValidation()
	if err != nil || borrowed.consignment.container != c {
		t.Fatal("private plan no longer borrows the synchronous caller")
	}
	p, err := c.ValidateDeterministic()
	if err != nil || p.consignment.container == c {
		t.Fatal("public pending no longer owns the snapshot")
	}
	if _, err := p.Finalize(nil, nil); !errors.Is(err, ErrWitnessUnresolved) {
		t.Fatalf("explicit Finalize(nil) sentinel changed: %v", err)
	}
}

type rc3SequenceWitnessOnly struct {
	BitcoinResolver
	ChainNetResolver
}

func TestRC3PendingPinsBridgeAndDefersBridgeErrors(t *testing.T) {
	c, base, _ := loadBfaFinal(t)
	p, err := c.buildPendingValidation()
	if err != nil {
		t.Fatal(err)
	}
	// Replace the local test value after building the borrowed plan. The
	// resolution stage must use the bridge identified by that plan.
	c.Value = c.Value.Clone()
	g, _ := c.Value.Field("genesis")
	globals, _ := g.Field("globals")
	for _, entry := range globals.Unwrap().Entries {
		ty, _ := unsignedNumber(entry.Key)
		if ty == 3008 {
			entry.Value.Unwrap().Items[0] = strict_types.Value{Kind: strict_types.ValueBytes, Raw: []byte{99}}
		}
	}
	r := &rc3SequenceBFA{bfaFinalResolver: base}
	if report, err := p.Finalize(r, nil); err != nil || !report.ConsensusValid || len(report.Claims) != 1 {
		t.Fatalf("resolved plan did not keep its original bridge: %+v (%v)", report, err)
	}
	// A corrupt genesis would fail its commitment checks in phase one.
	// Inject the bridge lookup error at the phase boundary so that the
	// witness and claim resolver error ordering can be tested independently.
	bad := *p
	bad.consignment.pending.bridgeErr = fmt.Errorf("%w: fixture bridge lookup failure", schemas.ErrStateType)
	r.events = nil
	if _, err := bad.Finalize(rc3SequenceWitnessOnly{r, r}, nil); !errors.Is(err, ErrClaimsPending) {
		t.Fatalf("missing claim resolver must take precedence over bridge errors: %v", err)
	}
	r.events = nil
	if _, err := bad.Finalize(&rc3SequenceBfaArchived{r}, nil); !errors.Is(err, ErrWitnessArchived) {
		t.Fatalf("failed witness must stop before bridge errors: %v", err)
	}
	r.events = nil
	prefix := []string{"net", "witness:" + chainhash.Hash(base.claim.WitnessTxID).String(), "witness:" + chainhash.Hash(base.transfer).String()}
	if _, err := bad.Finalize(r, nil); !errors.Is(err, schemas.ErrStateType) || !slices.Equal(r.events, prefix) {
		t.Fatalf("expected malformed bridge after Bitcoin evidence and before claim/projection: events=%v (%v)", r.events, err)
	}
}
