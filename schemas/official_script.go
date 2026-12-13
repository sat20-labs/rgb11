package schemas

import (
	"encoding/binary"
	"fmt"
	"sync"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/aluvm/reg"
	"github.com/sat20-labs/rgb11/internal/aluvmexec"
	"github.com/sat20-labs/rgb11/internal/rgbvm"
	"github.com/sat20-labs/rgb11/strict_types"
)

// rgb-schemas 0.11.2-rc.3, src/{bfa,cfa,ifa,nia,pfa,uda}.rs.
// These identities and entry offsets pin the official SD2 definitions,
// which are unchanged since rc.2.
const (
	niaLibID          = "alu:q~CZ0ovt-UN9eBlc-VMn86mz-Kfd3ywu-f7~9jTB-k6A8tiY#japan-nylon-center"
	niaGenesisOffset  = 9
	udaLibID          = "alu:NhZxdclE-0421s28-MHR~kz~-SadRGjv-iUElfKp-6DiE1KU#metal-coral-charter"
	udaGenesisOffset  = 11
	pfaGenesisLibID   = "alu:PhKH0gGv-2qzTq19-qB1FoMX-Ri6tAnB-PEmb7aj-n8gDPqY#hilton-user-credit"
	pfaTransferLibID  = "alu:xVZdYngf-pg79DLg-91z~zKl-FuI5dA2-oik7qGw-aYq09MM#numeric-student-gyro"
	pfaIssuerKey      = 3006
	ifaGenesisLibID   = "alu:8ZoK~3mI-2va6GiE-0QWivgD-lYSMUpA-TiLV7Bu-bd5r5c4#profile-satire-address"
	ifaTransferLibID  = "alu:jotmCWgy-_LVBNaf-7EN2ojd-6fBfSsp-LhbsJVG-n~P~isc#kiwi-maze-parade"
	ifaTransferInflID = "alu:Gf9kL7iT-o7kL_hC-ggh9LE2-QLGI1h_-hodd6kp-2AOEEyM#finance-cargo-dilemma"
	ifaInflateLibID   = "alu:8jt~afZ~-w2xzAGe-cerJDDO-giCINh4-UhzjoK4-91qx3Ko#motor-ricardo-chief"
	ifaBurnLibID      = "alu:uNTD5U2U-rbc3n_4-diMk8GP-9iVshKp-S22y3ll-Nhi_1Ik#capitan-option-halt"
	bfaTransferLibID  = "alu:Q6d_Yx4G-KcYDHUi-cva6326-u~Y190j-tKbdtW9-Cz5I6S4#easy-square-open"
	bfaMintLibID      = "alu:J7VIDol0-~Ajyj93-H_GVx5y-RGUYpuS-hd1K4G8-wBg~usQ#solar-soviet-exodus"
	bfaBurnLibID      = "alu:W9Hi9zhA-gUjLYzF-NhR4Yfj-tNdewvr-ID9ub3O-L22NOiM#torso-friend-morgan"
	transferOffset    = 0
	stdTransferType   = 10000
)

type scriptSitePin struct {
	id     string // empty only for a validator explicitly declared None
	offset uint16
}

type officialSite struct {
	library.LibSite
	present bool
}

type officialScript struct {
	schemaID    string
	libs        map[library.LibId]*library.Lib
	genesis     officialSite
	transitions map[uint64]officialSite
}

func singleTransferPin(id string) map[uint64]scriptSitePin {
	return map[uint64]scriptSitePin{stdTransferType: {id, transferOffset}}
}

var (
	scriptForNIA = sync.OnceValues(func() (officialScript, error) {
		return loadOfficialScript(NIA, scriptSitePin{niaLibID, niaGenesisOffset}, singleTransferPin(niaLibID))
	})
	scriptForCFA = sync.OnceValues(func() (officialScript, error) {
		return loadOfficialScript(CFA, scriptSitePin{niaLibID, niaGenesisOffset}, singleTransferPin(niaLibID))
	})
	scriptForUDA = sync.OnceValues(func() (officialScript, error) {
		return loadOfficialScript(UDA, scriptSitePin{udaLibID, udaGenesisOffset}, singleTransferPin(udaLibID))
	})
	scriptForPFA = sync.OnceValues(func() (officialScript, error) {
		return loadOfficialScript(PFA, scriptSitePin{pfaGenesisLibID, 0}, singleTransferPin(pfaTransferLibID))
	})
	scriptForBFA = sync.OnceValues(func() (officialScript, error) {
		return loadOfficialScript(BFA, scriptSitePin{}, map[uint64]scriptSitePin{
			stdTransferType: {bfaTransferLibID, transferOffset},
			8010:            {bfaBurnLibID, 0},
			8012:            {}, // link: validator None
			8013:            {bfaMintLibID, 0},
			8014:            {}, // propagate: validator None
			8016:            {}, // transferLink: validator None
		})
	})
	scriptForIFA = sync.OnceValues(func() (officialScript, error) {
		return loadOfficialScript(IFA, scriptSitePin{ifaGenesisLibID, 0}, map[uint64]scriptSitePin{
			stdTransferType: {ifaTransferLibID, transferOffset},
			8000:            {ifaInflateLibID, 0},
			8010:            {ifaBurnLibID, 0},
			8012:            {}, // link: validator None
			8015:            {ifaTransferInflID, 0},
			8016:            {}, // transferLink: validator None
		})
	})
)

func usesFungibleScript(kind Kind) bool {
	return kind != UDA
}

func officialScriptLoader(kind Kind) func() (officialScript, error) {
	switch kind {
	case NIA:
		return scriptForNIA
	case CFA:
		return scriptForCFA
	case UDA:
		return scriptForUDA
	case PFA:
		return scriptForPFA
	case IFA:
		return scriptForIFA
	case BFA:
		return scriptForBFA
	default:
		return nil
	}
}

func loadOfficialScript(kind Kind, genesisPin scriptSitePin, transitionPins map[uint64]scriptSitePin) (officialScript, error) {
	descriptor, err := ByKind(kind)
	if err != nil {
		return officialScript{}, err
	}
	def, err := StandardDefinition(descriptor.SchemaID)
	if err != nil {
		return officialScript{}, err
	}
	genesis, ok := def.Schema.Field("genesis")
	if !ok {
		return officialScript{}, fmt.Errorf("missing genesis schema")
	}
	genesisSite, err := pinnedScriptSite(genesis, genesisPin)
	if err != nil {
		return officialScript{}, err
	}
	sites := make(map[uint64]officialSite, len(transitionPins))
	ids := make(map[library.LibId]struct{})
	if genesisSite.present {
		ids[genesisSite.Lib] = struct{}{}
	}
	transitions, err := mapByNumberField(def.Schema, "transitions")
	if err != nil {
		return officialScript{}, err
	}
	if len(transitions) != len(transitionPins) {
		return officialScript{}, fmt.Errorf("unexpected official transition count")
	}
	for ty, pin := range transitionPins {
		schema, ok := transitions[ty].Field("transitionSchema")
		if !ok {
			return officialScript{}, fmt.Errorf("missing transition schema %d", ty)
		}
		site, err := pinnedScriptSite(schema, pin)
		if err != nil {
			return officialScript{}, err
		}
		sites[ty] = site
		if site.present {
			ids[site.Lib] = struct{}{}
		}
	}

	scripts, ok := entries(def.Scripts)
	if !ok || len(scripts) != len(ids) {
		return officialScript{}, fmt.Errorf("unexpected official script count")
	}
	libs := make(map[library.LibId]*library.Lib, len(scripts))
	for _, script := range scripts {
		key, keyOK := script.Key.Bytes()
		if !keyOK || len(key) != len(library.LibId{}) {
			return officialScript{}, fmt.Errorf("pinned official script key")
		}
		id := library.LibId(key)
		lib, ok := script.Value.AluVMLib()
		_, expected := ids[id]
		if !ok || lib.ID() != id || !expected || libs[id] != nil {
			return officialScript{}, fmt.Errorf("pinned official script identity mismatch")
		}
		libs[id] = &lib
	}
	return officialScript{schemaID: def.SchemaID, libs: libs, genesis: genesisSite, transitions: sites}, nil
}

func pinnedScriptSite(schema strict_types.Value, pin scriptSitePin) (officialSite, error) {
	validator, ok := schema.Field("validator")
	validator = validator.Unwrap()
	if !ok || validator.Kind != strict_types.ValueUnion {
		return officialSite{}, fmt.Errorf("missing official script validator")
	}
	if pin.id == "" {
		if validator.Name != "none" {
			return officialSite{}, fmt.Errorf("unexpected official script for validator declared None")
		}
		return officialSite{}, nil
	}
	if validator.Name != "some" || validator.Inner == nil {
		return officialSite{}, fmt.Errorf("missing official script site")
	}
	id, err := library.ParseLibId(pin.id)
	if err != nil {
		return officialSite{}, err
	}
	value := validator.Inner.Unwrap()
	pos, posOK := value.Field("pos")
	ref, refOK := value.Field("lib")
	position, numberOK := number(pos)
	raw, bytesOK := ref.Bytes()
	if !posOK || !refOK || !numberOK || !bytesOK || position != uint64(pin.offset) ||
		len(raw) != len(id) || library.LibId(raw) != id {
		return officialSite{}, fmt.Errorf("pinned official script site mismatch")
	}
	return officialSite{LibSite: library.LibSiteWith(pin.offset, id), present: true}, nil
}

type operationScriptState struct {
	globals      map[uint64][]decodedGlobal
	inputAmounts map[uint64][]uint64
	inputData    map[uint64][][]byte
	outputs      map[uint64]decodedOwned
	metadata     map[uint64][]byte
	issuerKeys   [][]byte
	opID         [32]byte
	witnessTxID  [32]byte
	signature    []byte
}

func validateOfficialScript(load func() (officialScript, error), schemaID string, transitionType *uint64, state operationScriptState) ([]LockClaim, error) {
	script, err := load()
	if err != nil {
		return nil, fmt.Errorf("%w: pinned official script: %v", ErrSchemaScript, err)
	}
	if script.schemaID != schemaID {
		return nil, fmt.Errorf("%w: pinned official script schema identity mismatch", ErrSchemaScript)
	}
	site := script.genesis
	if transitionType != nil {
		var ok bool
		site, ok = script.transitions[*transitionType]
		if !ok {
			return nil, fmt.Errorf("%w: official script transition %d", ErrSchemaScript, *transitionType)
		}
	}
	if !site.present {
		return nil, nil // canonical validator None; structural checks already passed
	}
	regs, claims := execOfficialScript(script, site.LibSite, transitionType, state)
	if !regs.St0 {
		if errno := regs.GetN(reg.RegAFRA, uint8(reg.A8), 0); len(errno) == 1 {
			return nil, fmt.Errorf("%w: AluVM validator (errno %d)", ErrSchemaScript, errno[0])
		}
		return nil, fmt.Errorf("%w: AluVM validator", ErrSchemaScript)
	}
	return claims, nil
}

func execOfficialScript(script officialScript, entry library.LibSite, transitionType *uint64, state operationScriptState) (*reg.CoreRegs, []LockClaim) {
	var claims []LockClaim
	regs := reg.NewCoreRegs()
	if transitionType != nil {
		var raw [2]byte
		binary.LittleEndian.PutUint16(raw[:], uint16(*transitionType))
		regs.SetN(reg.RegAFRA, uint8(reg.A16), 0, raw[:])
	}
	ctx := rgbvm.OpContext{
		Global: func(ty uint16, index uint8) ([]byte, bool) {
			values := state.globals[uint64(ty)]
			if int(index) >= len(values) {
				return nil, false
			}
			return values[index].raw, true
		},
		GlobalCount: func(ty uint16) int { return len(state.globals[uint64(ty)]) },
		Metadata: func(ty uint16) ([]byte, bool) {
			value, ok := state.metadata[uint64(ty)]
			return value, ok
		},
		PrevState:       func(ty uint16) []uint64 { return state.inputAmounts[uint64(ty)] },
		OwnedState:      func(ty uint16) []uint64 { return state.outputs[uint64(ty)].amounts },
		PrevStructured:  func(ty uint16) [][]byte { return state.inputData[uint64(ty)] },
		OwnedStructured: func(ty uint16) [][]byte { return state.outputs[uint64(ty)].raw },
		ContractGlobal: func(ty uint16, depth uint32) ([]byte, bool) {
			// PFA permits one immutable issuer key in its genesis. Keep
			// rejecting missing/ambiguous state from direct Go callers.
			if ty != pfaIssuerKey || depth != 0 || len(state.issuerKeys) != 1 {
				return nil, false
			}
			return state.issuerKeys[0], true
		},
		IsTransition: transitionType != nil,
		OperationID:  state.opID,
		WitnessTxID:  state.witnessTxID,
		Signature:    state.signature,
		PushLockClaim: func(claim rgbvm.LockClaim) {
			claims = append(claims, LockClaim(claim))
		},
	}
	if !aluvmexec.Exec(regs, entry, func(id library.LibId) *library.Lib { return script.libs[id] }, ctx.Step) {
		return regs, nil
	}
	return regs, claims
}
