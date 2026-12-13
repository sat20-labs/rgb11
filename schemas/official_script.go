package schemas

import (
	"fmt"

	"github.com/sat20-labs/rgb11/aluvm/library"
	"github.com/sat20-labs/rgb11/strict_types"
)

// Shared identifiers used by the frozen standard schema definitions.
const (
	transferOffset  = 0
	stdTransferType = 10000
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
