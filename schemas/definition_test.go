package schemas

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestRC2Definitions(t *testing.T) {
	for _, descriptor := range Standard {
		t.Run(string(descriptor.Kind), func(t *testing.T) {
			raw, err := os.ReadFile("../testvectors/rc4/schemas/" + strings.ToLower(string(descriptor.Kind)) + ".rgb")
			if err != nil {
				t.Fatal(err)
			}
			definition, err := DecodeDefinitionFile(raw)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := StandardDefinition(descriptor.SchemaID)
			if err != nil {
				t.Fatal(err)
			}
			if definition.SchemaID != expected.SchemaID {
				t.Fatal("schema identity changed")
			}
			id, err := ID(definition.Schema)
			if err != nil || id != definition.SchemaID {
				t.Fatalf("commitment mismatch: %v", err)
			}
			// Alter a real official definition, rather than inventing a schema ID.
			raw[len(raw)-1] ^= 1
			if _, err := DecodeDefinitionFile(raw); !errors.Is(err, ErrUnknownSchema) {
				t.Fatalf("modified SD2 accepted: %v", err)
			}
		})
	}
}
