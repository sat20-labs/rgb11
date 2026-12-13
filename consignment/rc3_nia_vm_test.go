package consignment

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm/isa"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
	"github.com/sat20-labs/rgb11/operations"
	"github.com/sat20-labs/rgb11/schemas"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Test-only comparison with rgb-schemas 0.11.2-rc.3 src/nia.rs::nia_lib.
// This does not install an RGB ISA in the production VM or resolve witnesses.
func TestRC3NiaScript(t *testing.T) {
	fixture := func(path, digest string) []byte {
		t.Helper()
		raw, err := os.ReadFile("../testvectors/" + path)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
			t.Fatalf("unexpected fixture: %s", path)
		}
		return raw
	}
	def, err := schemas.DecodeDefinitionFile(fixture("rc3/NonInflatableAsset.rgb",
		"bd2c21d76ba225095b8f3e1ee8785a540a6d9cace77977439c7fbef00dee21e4"))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("NIA", func(t *testing.T) {
		c, err := DecodeFile(fixture("rc3/nia_transfer.rgb",
			"188e4f5b88fa1fb0a4b11da5de9a255f5f60585b748221a66ed838fa870f5792"))
		if err != nil {
			t.Fatal(err)
		}
		if c.SchemaID != def.SchemaID {
			t.Fatal("NIA transfer and official definition disagree")
		}
		rc3CheckNiaTransfer(t, c, def, 3, false)
	})
	t.Run("CFA", func(t *testing.T) {
		// Byte-identical to rgb-schemas rc.3 test/cfa-example.rgb. Extract
		// the strict payload, never treating the appended VCO status as proof.
		raw := fixture("rc2/upstream/cfa-example.rgb",
			"0563fe29f4b7ec633f22185a8b4f94aec3492ae7af096ac434820f349cefe18f")
		payload, ok := bytes.CutPrefix(raw, []byte("RGB\x00VCO"))
		strict, hasStatus := bytes.CutSuffix(payload, []byte(`{"warnings":[],"txOrdMap":{},"opsDag":null}`))
		if !ok || !hasStatus {
			t.Fatal("unexpected official VCO layout")
		}
		c, err := Decode(strict)
		if err != nil {
			t.Fatal(err)
		}
		if c.GenesisReport.Kind != schemas.CFA || !c.GenesisReport.ScriptValid {
			t.Fatal("expected CFA genesis")
		}
		transfer, err := DecodeFile(fixture("rc3/cfa_transfer.rgb", "046ff9161dc1b6fd9b239d0c9bd9d3d3984594ccc105d5b22e7e97fedbf12b02"))
		if err != nil {
			t.Fatal(err)
		}
		if transfer.ContractID != c.ContractID || transfer.SchemaID != c.SchemaID {
			t.Fatal("generated transfer does not spend the official CFA contract")
		}
		rc3CheckNiaTransfer(t, transfer, c.Definition, 1, false)
	})
	t.Run("CFA_zero_script_only", func(t *testing.T) {
		zero, err := DecodeFile(fixture("rc3/cfa_zero.rgb",
			"dcc8e17676b47193b788aa7bf919d83ca1b392e2dc8cad7f9c0f6fc970009abe"))
		if err != nil {
			t.Fatal(err)
		}
		if zero.GenesisReport.Kind != schemas.CFA {
			t.Fatal("expected CFA")
		}
		rc3CheckNiaTransfer(t, zero, zero.Definition, 1, true)
	})
}

func rc3CheckNiaTransfer(t *testing.T, c *Container, def *schemas.Definition, want int, zeroChange bool) {
	t.Helper()
	if !zeroChange {
		pending, err := c.ValidateDeterministic()
		if err != nil || len(pending.Witnesses()) == 0 || c.ConsensusValid {
			t.Fatalf("normal offline validation: %v", err)
		}
	}
	genesis, _ := c.Value.Field("genesis")
	rc3CheckNiaScript(t, def, genesis, nil, false)
	id, err := operations.CommitGenesis(genesis)
	if err != nil {
		t.Fatal(err)
	}
	states := make(map[schemas.InputRef]validatedOutput)
	if err := registerOutputs(states, id.OperationID, genesis, [32]byte{}, CarrierBinding{}); err != nil {
		t.Fatal(err)
	}
	bundles, _ := c.Value.Field("bundles")
	count := 0
	for _, witness := range bundles.Unwrap().Items {
		tx, _ := witness.Unwrap().Field("tx")
		msg, err := txFromStrictValue(tx)
		if err != nil {
			t.Fatal(err)
		}
		value, _ := witness.Unwrap().Field("bundle")
		bundle, err := operations.CommitBundle(value)
		if err != nil {
			t.Fatal(err)
		}
		for _, transition := range bundle.Transitions {
			inputs, err := transitionInputs(transition)
			if err != nil || len(inputs) == 0 {
				t.Fatalf("transfer inputs: %v", err)
			}
			var prev []uint64
			for _, ref := range inputs {
				state := states[ref].state
				if ref.AssignmentType != 4000 || state.Class != "fungible" {
					t.Fatalf("missing assetOwner input %v", ref)
				}
				prev = append(prev, state.Amount)
			}
			rc3CheckNiaScript(t, def, transition, prev, zeroChange)
			id, err := operations.CommitTransition(transition)
			if err != nil {
				t.Fatal(err)
			}
			for _, ref := range inputs {
				delete(states, ref)
			}
			if err := registerOutputs(states, id.OperationID, transition, msg.TxHash(), CarrierBinding{}); err != nil {
				t.Fatal(err)
			}
			count++
		}
	}
	if count != want {
		t.Fatalf("expected %d transitions, got %d", want, count)
	}
}

func rc3CheckNiaScript(t *testing.T, def *schemas.Definition, op strict_types.Value, prev []uint64, zeroChange bool) {
	t.Helper()
	schema, _ := def.Schema.Field("genesis")
	wantPos, errno, cost := uint16(9), byte(1), uint64(43)
	if prev != nil {
		ty, _ := op.Field("transitionType")
		if n, ok := unsignedNumber(ty); !ok || n != 10000 {
			t.Fatal("not a transfer")
		}
		transitions, _ := def.Schema.Field("transitions")
		schema = strict_types.Value{}
		for _, entry := range transitions.Unwrap().Entries {
			if n, ok := unsignedNumber(entry.Key); ok && n == 10000 {
				schema, _ = entry.Value.Field("transitionSchema")
			}
		}
		wantPos, errno, cost = 0, 0, 26
	}
	validator, _ := schema.Field("validator")
	validator = validator.Unwrap()
	if validator.Name != "some" || validator.Inner == nil || len(def.Scripts.Entries) != 1 {
		t.Fatal("expected a validator and one script")
	}
	pos, _ := validator.Inner.Unwrap().Field("pos")
	libID, _ := validator.Inner.Unwrap().Field("lib")
	offset, posOK := unsignedNumber(pos)
	id, _ := libID.Bytes()
	entry := def.Scripts.Entries[0]
	key, _ := entry.Key.Bytes()
	lib, ok := entry.Value.AluVMLib()
	if !ok || !posOK || offset != uint64(wantPos) || len(id) != 32 || !bytes.Equal(id, key) ||
		lib.ID() != library.LibId(id) || lib.ID().String() != "alu:q~CZ0ovt-UN9eBlc-VMn86mz-Kfd3ywu-f7~9jTB-k6A8tiY#japan-nylon-center" {
		t.Fatalf("wrong nia_lib binding: %s @%d", lib.ID(), offset)
	}
	site := library.LibSiteWith(uint16(offset), library.LibId(id))
	globals, err := contractGlobals(op)
	if err != nil {
		t.Fatal(err)
	}
	// Sum all states, including those with a concealed seal. The projection
	// in schemas.RevealedOutputs intentionally omits those assignments.
	var outputs []uint64
	assignments, _ := op.Field("assignments")
	for _, assignment := range assignments.Unwrap().Entries {
		ty, _ := unsignedNumber(assignment.Key)
		typed := assignment.Value.Unwrap()
		if ty != 4000 || typed.Name != "fungible" || typed.Inner == nil {
			t.Fatal("not a fungible assetOwner")
		}
		for _, item := range typed.Inner.Unwrap().Items {
			_, _, state, err := operations.AssignmentParts(item)
			amount, ok := unsignedNumber(state)
			if err != nil || !ok || (amount == 0 && !zeroChange) {
				t.Fatalf("unexpected assetOwner in fixture: %v", err)
			}
			outputs = append(outputs, amount)
		}
	}
	if len(outputs) == 0 {
		t.Fatal("missing outputs")
	}
	check := func(want bool, expectedCost uint64) {
		t.Helper()
		regs := rc3RunNiaScript(t, lib, site, globals, prev, outputs)
		code := regs.GetN(reg.RegAFRA, uint8(reg.A8), 0)
		if regs.St0 != want || !bytes.Equal(code, []byte{errno}) || regs.Ca0() != expectedCost {
			t.Fatalf("pos=%d st0=%v code=%x cost=%d", site.Pos, regs.St0, code, regs.Ca0())
		}
	}
	if zeroChange {
		if len(prev) != 1 || prev[0] != 100000 || len(outputs) != 2 ||
			!(outputs[0] == 0 && outputs[1] == prev[0] || outputs[1] == 0 && outputs[0] == prev[0]) {
			t.Fatal("expected 100000 → 100000 + 0")
		}
		check(false, cost-4)
		t.Log("test-only SVS rejected zero allocation, matching Rust ScriptFailure(0)")
		return
	}
	check(true, cost)
	original := outputs[0] // change only the test VM context, never the fixture
	outputs[0] = original - 1
	if original == 1 {
		outputs[0] = 2
	}
	check(false, cost-4) // failure stops before TEST and RET
	outputs[0] = original
	outputs = append(outputs, 0) // total still matches, but zero is forbidden
	check(false, cost-4)
	t.Logf("nia_lib @%d: %d inputs, %d outputs; PASS, amount mismatch and zero rejected (errno %d)", site.Pos, len(prev), len(outputs)-1, errno)
}

// Only the straight-line routines in the pinned nia_lib are exercised.
// LDG, SVS and SAS follow rgb-consensus src/vm/op_contract.rs; all other
// instructions use the Go AluVM decoder and register operations directly.
func rc3RunNiaScript(t *testing.T, lib library.Lib, site library.LibSite, globals map[uint64][][]byte, prev, outputs []uint64) *reg.CoreRegs {
	t.Helper()
	cursor, err := library.CursorWith(lib.Code, lib.Data, lib.Libs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cursor.SeekCode(site.Pos); err != nil {
		t.Fatal(err)
	}
	regs := reg.NewCoreRegs()
	if prev != nil {
		regs.SetN(reg.RegAFRA, uint8(reg.A16), 0, binary.LittleEndian.AppendUint16(nil, 10000))
	}
	sum := func(values []uint64, output bool) (uint64, bool) {
		var total uint64
		for _, v := range values {
			if output && v == 0 || math.MaxUint64-total < v {
				return 0, false
			}
			total += v
		}
		return total, true
	}
	const ldg, svs, sas = 0xc8, 0xd0, 0xd1
	for !cursor.IsEof() {
		pc := library.LibSiteWith(cursor.Pos(), site.Lib)
		op, err := cursor.PeekU8()
		if err != nil {
			t.Fatal(err)
		}
		step, cost := isa.ExecStep{Kind: isa.ExecStepNext}, uint64(2)
		switch op {
		case isa.INSTR_PUTA:
			i, err := isa.DecodePutOp(cursor)
			if err != nil {
				t.Fatal(err)
			}
			step = i.Exec(regs)
		case isa.INSTR_EXTR:
			i, err := isa.DecodeBytesOp(cursor)
			if err != nil {
				t.Fatal(err)
			}
			step, cost = i.Exec(regs), 5
		case isa.INSTR_TEST, isa.INSTR_RET:
			i, err := isa.DecodeControlFlowOp(cursor)
			if err != nil {
				t.Fatal(err)
			}
			step = i.Exec(regs, pc)
		case ldg:
			_, _ = cursor.ReadU8()
			ty, typeErr := cursor.ReadU16()
			src, srcErr := cursor.ReadBits(4)
			dst, dstErr := cursor.ReadBits(4)
			index := regs.GetN(reg.RegAFRA, uint8(reg.A8), uint8(src))
			values := globals[uint64(ty)]
			if typeErr != nil || srcErr != nil || dstErr != nil || len(index) != 1 || int(index[0]) >= len(values) {
				t.Fatal("missing LDG operand or operation global")
			}
			regs.SetS(uint8(dst), values[index[0]])
			cost = 8
		case svs, sas:
			_, _ = cursor.ReadU8()
			ty, err := cursor.ReadU16()
			if err != nil || ty != 4000 {
				t.Fatal("expected OS_ASSET")
			}
			want, ok := sum(prev, false)
			if op == sas {
				raw := regs.GetN(reg.RegAFRA, uint8(reg.A64), 0)
				if len(raw) != 8 {
					t.Fatal("missing SAS comparison value")
				}
				want = binary.LittleEndian.Uint64(raw)
			}
			if got, valid := sum(outputs, true); !valid || !ok || got != want {
				regs.St0, step.Kind = false, isa.ExecStepStop
			}
			cost = 20
		default:
			t.Fatalf("unexpected nia_lib opcode %02x", op)
		}
		regs.AccComplexity(cost)
		switch step.Kind {
		case isa.ExecStepNext:
		case isa.ExecStepStop:
			return regs
		default:
			t.Fatalf("unexpected control flow %v", step)
		}
	}
	t.Fatal("nia_lib missing RET")
	return nil
}
