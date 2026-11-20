// Package schemas identifies every standard schema shipped by the frozen
// rgb-schemas 0.11.2-rc.2 release. Consensus validation code must still
// validate the actual schema and operation data; this catalog is the stable
// capability/metadata layer.
package schemas

import (
	"errors"

	"github.com/sat20-labs/rgb11/baid64"
)

type Kind string

const (
	NIA Kind = "NIA"
	IFA Kind = "IFA"
	BFA Kind = "BFA"
	PFA Kind = "PFA"
	CFA Kind = "CFA"
	UDA Kind = "UDA"
)

type Descriptor struct {
	Kind               Kind
	Name               string
	SchemaID           string
	SourceFile         string
	SourceSHA256       string
	Fungible           bool
	Inflatable         bool
	Permissioned       bool
	DefaultControlMode string
}

var Standard = []Descriptor{
	{BFA, "BridgedFungibleAsset", "3I0xZVEQnQxYVk7vDnh5uNtQyUfsmThw6dX9n_Gvb5o#mama-swing-album", "src/bfa.rs", "3c9e30d32b82a3f73d53877e1b106528ae1c0718041020934a89ccfe551841da", true, true, false, "mint-right"},
	{NIA, "NonInflatableAsset", "RWhwUfTMpuP2Zfx1~j4nswCANGeJrYOqDcKelaMV4zU#remote-digital-pegasus", "src/nia.rs", "4b6886a63b948248aa7de7c9f41b3afeb3677f45a8bd2e5ca7d9b89c3dcfc397", true, false, false, "none"},
	{IFA, "InflatableFungibleAsset", "A2n9kPNWtXUqwQJyXfY8yGHKyEPZgvrNYYYPGhXawOk#graph-salute-retro", "src/ifa.rs", "ea66acda5d29077f83a33a808892c81ef2271cfc6794e235cb07108236d511d3", true, true, false, "none"},
	{PFA, "PermissionedFungibleAsset", "7eAd3G1EB7_TTvofBstReSW3csCs8RA4utQNGdjn8lU#segment-before-pony", "src/pfa.rs", "c2a518c78b28b2123a48c9be0d760814d2e2b25891b3af00868890a1290b2f0d", true, true, true, "permissioned"},
	{CFA, "CollectibleFungibleAsset", "JgqK5hJX9YBT4osCV7VcW_iLTcA5csUCnLzvaKTTrNY#mars-house-friend", "src/cfa.rs", "c7f91ed1193571a2ae0ed23ebb646af7d8a142aaadd44ca4c1268f5825605b2f", true, false, false, "none"},
	{UDA, "UniqueDigitalAsset", "~6rjymf3GTE840lb5JoXm2aFwE8eWCk3mCjOf_mUztE#spider-montana-fantasy", "src/uda.rs", "4fc806c4d2d360b7fba830cb6ebaaf8837629d5695d33fc3d552d8021f28538c", false, false, false, "none"},
}

var ErrUnknownSchema = errors.New("unknown RGB11 standard schema")

func ByID(schemaID string) (Descriptor, error) {
	want, err := baid64.Decode32(schemaID, baid64.SchemaIDOptions())
	if err != nil {
		return Descriptor{}, err
	}
	for _, descriptor := range Standard {
		id, err := baid64.Decode32(descriptor.SchemaID, baid64.SchemaIDOptions())
		if err == nil && id == want {
			return descriptor, nil
		}
	}
	return Descriptor{}, ErrUnknownSchema
}

func ByKind(kind Kind) (Descriptor, error) {
	for _, descriptor := range Standard {
		if descriptor.Kind == kind {
			return descriptor, nil
		}
	}
	return Descriptor{}, ErrUnknownSchema
}
