// Package schemas identifies every standard schema shipped by the frozen
// rgb-schemas 0.11.2-rc.1 release. Consensus validation code must still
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
	{BFA, "BridgedFungibleAsset", "Ryl5eQZ3IHrU05e3AWdQZJR4FB5GvxZPy96cwhJiApc#amazon-norway-harris", "src/bfa.rs", "d39c959543adae37399d9ac25ccccc19c87feb12bd3b6fd1080318fb25332f0b", true, true, false, "mint-right"},
	{NIA, "NonInflatableAsset", "RWhwUfTMpuP2Zfx1~j4nswCANGeJrYOqDcKelaMV4zU#remote-digital-pegasus", "src/nia.rs", "4b6886a63b948248aa7de7c9f41b3afeb3677f45a8bd2e5ca7d9b89c3dcfc397", true, false, false, "none"},
	{IFA, "InflatableFungibleAsset", "Y2a6SW4rY3gRwLE40OxILhwOyL2FR9ppte790oLbIe0#athena-paul-horizon", "src/ifa.rs", "4e6dc06e6caf9127e2ff84f486dd867d4c3e3110967fab615f57bc329914d86c", true, true, false, "none"},
	{PFA, "PermissionedFungibleAsset", "YvvvQ4UsHuPQDT3nIQ9mnpsqMbrs5lYZRbyymHVrkY8#famous-process-eagle", "src/pfa.rs", "de229db18f511ce9a72838d63f4b741e056e3832c2a8e0371a83a88279b9f566", true, true, true, "permissioned"},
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
