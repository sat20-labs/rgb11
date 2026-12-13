// Package schemas identifies every standard schema shipped by the frozen
// rgb-schemas 0.11.2-rc.3 release. Consensus validation code must still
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
	bfaDescriptor,
	niaDescriptor,
	ifaDescriptor,
	pfaDescriptor,
	cfaDescriptor,
	udaDescriptor,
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
