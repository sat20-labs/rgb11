package schemas

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/sat20-labs/rgb11/aluvm"
	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
)

// Both SD2 definitions select the same published bytecode, but each still
// binds its own schema identity. The standalone VM does not enable RGB ISA.
func TestNiaLibCanonicalSites(t *testing.T) {
	nia, err := scriptForNIA()
	if err != nil {
		t.Fatal(err)
	}
	cfa, err := scriptForCFA()
	if err != nil {
		t.Fatal(err)
	}
	if nia.schemaID == cfa.schemaID || nia.genesis.Lib.String() != niaLibID || cfa.genesis.Lib != nia.genesis.Lib ||
		nia.genesis != cfa.genesis || nia.transitions[stdTransferType] != cfa.transitions[stdTransferType] ||
		nia.genesis.Pos != niaGenesisOffset || nia.transitions[stdTransferType].Pos != transferOffset {
		t.Fatal("NIA and CFA canonical site bindings differ from the upstream definitions")
	}
	base := aluvm.NewVm()
	if base.Exec(nia.transitions[stdTransferType].LibSite, func(id library.LibId) *library.Lib {
		if id == nia.transitions[stdTransferType].Lib {
			return nia.libs[id]
		}
		return nil
	}) {
		t.Fatal("standalone VM unexpectedly accepted a contract opcode without context")
	}
	// It executed PUT and failed when it saw the unregistered SVS opcode.
	errno := base.Registers.GetN(reg.RegAFRA, uint8(reg.A8), 0)
	if base.Registers.Ca0() != 2 || len(errno) != 1 || errno[0] != 0 {
		t.Fatal("standalone VM did not stop at the first contract opcode")
	}
}

func TestNiaLibOfficialVerdicts(t *testing.T) {
	for _, kind := range []Kind{NIA, CFA} {
		t.Run(string(kind), func(t *testing.T) {
			load := scriptForNIA
			if kind == CFA {
				load = scriptForCFA
			}
			script, err := load()
			if err != nil {
				t.Fatal(err)
			}
			issued := map[uint64][]decodedGlobal{
				globalIssuedSupply: {{raw: binary.LittleEndian.AppendUint64(nil, 100000)}},
			}
			transitionType := uint64(stdTransferType)
			testCases := []struct {
				name       string
				transition *uint64
				inputs     []uint64
				outputs    []uint64
				wantErrno  string
			}{
				{"genesis", nil, nil, []uint64{60000, 40000}, ""},
				{"genesis mismatch", nil, nil, []uint64{60000, 39999}, "(errno 1)"},
				{"genesis explicit zero", nil, nil, []uint64{100000, 0}, "(errno 1)"},
				{"transfer multiple inputs", &transitionType, []uint64{70000, 30000}, []uint64{60000, 40000}, ""},
				{"transfer mismatch", &transitionType, []uint64{100000}, []uint64{60000, 39999}, "(errno 0)"},
				{"transfer explicit zero", &transitionType, []uint64{100000}, []uint64{100000, 0}, "(errno 0)"},
			}
			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					_, err := validateOfficialScript(load, script.schemaID, tc.transition, operationScriptState{
						globals: issued, inputAmounts: map[uint64][]uint64{ownedAsset: tc.inputs},
						outputs: map[uint64]decodedOwned{ownedAsset: {amounts: tc.outputs}},
					})
					if tc.wantErrno == "" && err != nil {
						t.Fatal(err)
					}
					if tc.wantErrno != "" && (!errors.Is(err, ErrSchemaScript) || !strings.Contains(err.Error(), tc.wantErrno)) {
						t.Fatalf("want script failure %s, got %v", tc.wantErrno, err)
					}
				})
			}
		})
	}
}

func TestUdaLibOfficialVerdicts(t *testing.T) {
	script, err := scriptForUDA()
	if err != nil {
		t.Fatal(err)
	}
	if script.genesis.Lib.String() != udaLibID || script.genesis.Pos != udaGenesisOffset || script.transitions[stdTransferType].Pos != transferOffset {
		t.Fatal("UDA canonical site bindings differ from the upstream definition")
	}
	token := []byte{2, 0, 0, 0}
	prev := []byte{2, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	transfer := uint64(stdTransferType)
	for _, tc := range []struct {
		name string
		ty   *uint64
		out  []byte
		code string
	}{
		{"genesis", nil, prev, ""},
		{"transfer", &transfer, prev, ""},
		{"wrong token", &transfer, []byte{3, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0}, "(errno 0)"},
		{"wrong fraction", &transfer, []byte{2, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0}, "(errno 10)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := operationScriptState{
				outputs: map[uint64]decodedOwned{ownedAsset: {raw: [][]byte{tc.out}}},
			}
			// Use only the sources available to this operation. In particular,
			// transfer must use LDP and cannot read the genesis token global.
			if tc.ty == nil {
				state.globals = map[uint64][]decodedGlobal{2102: {{raw: token}}}
			} else {
				state.inputData = map[uint64][][]byte{ownedAsset: {prev}}
			}
			_, err := validateOfficialScript(scriptForUDA, script.schemaID, tc.ty, state)
			if tc.code == "" && err != nil {
				t.Fatal(err)
			}
			if tc.code != "" && (!errors.Is(err, ErrSchemaScript) || !strings.Contains(err.Error(), tc.code)) {
				t.Fatalf("want script failure %s, got %v", tc.code, err)
			}
		})
	}
}

func TestPfaLibOfficialVerdictsAndCosts(t *testing.T) {
	script, err := scriptForPFA()
	if err != nil {
		t.Fatal(err)
	}
	if script.genesis.Lib.String() != pfaGenesisLibID || script.transitions[stdTransferType].Lib.String() != pfaTransferLibID ||
		script.genesis.Pos != 0 || script.transitions[stdTransferType].Pos != transferOffset || len(script.libs) != 2 {
		t.Fatal("PFA canonical site bindings differ from the upstream definitions")
	}
	decode := func(s string) []byte {
		t.Helper()
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// Public test values from testvectors/rc4/pfa_signed.rgb.
	opID := [32]byte(decode("517140a899372afaff86537a0f35f5fd9cad18cda08ee11b0c0485c564cf4c01"))
	pubkey := decode("0324653eac434488002cc06bbfb7f10fe18991e35f9fe4302dbea6d2353dc0ab1c")
	sig := decode("9e6edd385fbc7cc800a108f7347ceb5c471b44a37d88c56e44cbf5e756557df52f6d7d8d8367b9fba3f9a97586c4db68511a4c0093b960f031f85a55b3d431b7")
	badSig := append([]byte(nil), sig...)
	badSig[0] ^= 1
	transfer := uint64(stdTransferType)
	for _, tc := range []struct {
		name   string
		output []uint64
		keys   [][]byte
		sig    []byte
		valid  bool
		errno  byte
		cost   uint64
	}{
		{"valid", []uint64{60000, 40000}, [][]byte{pubkey}, sig, true, 21, 554},
		{"zero assignment", []uint64{100000, 0}, [][]byte{pubkey}, sig, false, 0, 22},
		{"missing pubkey", []uint64{60000, 40000}, nil, sig, false, 20, 36},
		{"malformed pubkey", []uint64{60000, 40000}, [][]byte{make([]byte, 33)}, sig, false, 21, 550},
		{"missing signature", []uint64{60000, 40000}, [][]byte{pubkey}, nil, false, 21, 550},
		{"invalid signature", []uint64{60000, 40000}, [][]byte{pubkey}, badSig, false, 21, 550},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := execOfficialScript(script, script.transitions[stdTransferType].LibSite, &transfer, operationScriptState{
				inputAmounts: map[uint64][]uint64{ownedAsset: {100000}},
				outputs:      map[uint64]decodedOwned{ownedAsset: {amounts: tc.output}},
				issuerKeys:   tc.keys, opID: opID, signature: tc.sig,
			})
			errno := r.GetN(reg.RegAFRA, uint8(reg.A8), 0)
			if r.St0 != tc.valid || len(errno) != 1 || errno[0] != tc.errno || r.Ca0() != tc.cost {
				t.Fatalf("status/errno/cost = %v/%x/%d, want %v/%x/%d", r.St0, errno, r.Ca0(), tc.valid, tc.errno, tc.cost)
			}
		})
	}
}

func TestIFACanonicalNoScriptSites(t *testing.T) {
	script, err := scriptForIFA()
	if err != nil {
		t.Fatal(err)
	}
	if !script.genesis.present || len(script.libs) != 5 || len(script.transitions) != 6 {
		t.Fatal("unexpected IFA script plan")
	}
	for ty, expected := range map[uint64]string{
		stdTransferType: ifaTransferLibID, 8000: ifaInflateLibID, 8010: ifaBurnLibID, 8015: ifaTransferInflID,
	} {
		s, ok := script.transitions[ty]
		if !ok || !s.present || s.Pos != 0 || s.Lib.String() != expected {
			t.Fatalf("unexpected IFA script site for transition %d: %+v", ty, s)
		}
	}
	for _, ty := range []uint64{8012, 8016} {
		if s, ok := script.transitions[ty]; !ok || s.present {
			t.Fatalf("expected canonical validator None for %d", ty)
		}
		if _, err := validateOfficialScript(scriptForIFA, script.schemaID, &ty, operationScriptState{}); err != nil {
			t.Fatalf("explicit None should not call the VM for %d: %v", ty, err)
		}
	}
	ty := uint64(42)
	if _, err := validateOfficialScript(scriptForIFA, script.schemaID, &ty, operationScriptState{}); !errors.Is(err, ErrSchemaScript) {
		t.Fatalf("unrecognized validator is not a no-op: %v", err)
	}
}
