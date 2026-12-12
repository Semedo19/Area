package connectors_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// The API returns the catalogue of the connectors to its clients as it is
// (ADR 0012): the internal About must accept exactly what the public one
// does. Only the texts of the schemas may differ.
func TestAboutHasTheShapeOfThePublicOne(t *testing.T) {
	internal := schemaShape(t, internalContract, "About")
	public := schemaShape(t, publicContract, "About")

	for _, difference := range differences("About", internal, public) {
		t.Error(difference)
	}
}

// schemaShape returns a schema of a contract as JSON data, every $ref
// replaced by the schema it names, without the texts that explain it.
func schemaShape(t *testing.T, file, name string) any {
	t.Helper()
	contract, err := openapi3.NewLoader().LoadFromFile(file)
	if err != nil {
		t.Fatalf("load %s: %v", file, err)
	}
	ref, ok := contract.Components.Schemas[name]
	if !ok {
		t.Fatalf("%s has no schema %s", file, name)
	}
	encoded, err := json.Marshal(withoutTexts(ref.Value))
	if err != nil {
		t.Fatalf("encode %s of %s: %v", name, file, err)
	}
	var shape any
	if err := json.Unmarshal(encoded, &shape); err != nil {
		t.Fatalf("decode %s of %s: %v", name, file, err)
	}
	return shape
}

// withoutTexts returns a copy of s, and of the schemas it uses, inlined,
// without title, description nor example. s is left as it is.
func withoutTexts(s *openapi3.Schema) *openapi3.Schema {
	c := *s
	c.Title, c.Description, c.Example = "", "", nil
	if s.Properties != nil {
		c.Properties = openapi3.Schemas{}
		for name, property := range s.Properties {
			c.Properties[name] = inline(property)
		}
	}
	if s.Items != nil {
		c.Items = inline(s.Items)
	}
	if s.AdditionalProperties.Schema != nil {
		c.AdditionalProperties.Schema = inline(s.AdditionalProperties.Schema)
	}
	return &c
}

// inline returns ref as a schema written in place, without its texts.
func inline(ref *openapi3.SchemaRef) *openapi3.SchemaRef {
	return &openapi3.SchemaRef{Value: withoutTexts(ref.Value)}
}

// differences lists the places where two JSON values differ, from path.
func differences(path string, internal, public any) []string {
	internalObject, isObject := internal.(map[string]any)
	publicObject, bothObjects := public.(map[string]any)
	if !isObject || !bothObjects {
		if reflect.DeepEqual(internal, public) {
			return nil
		}
		return []string{fmt.Sprintf("%s: internal contract %v, public contract %v", path, internal, public)}
	}
	union := maps.Clone(internalObject)
	maps.Copy(union, publicObject)
	keys := slices.Sorted(maps.Keys(union))
	var out []string
	for _, key := range keys {
		out = append(out, differences(path+"."+key, internalObject[key], publicObject[key])...)
	}
	return out
}
