package connectors_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"area/server/internal/catalogue"
	"area/server/internal/connectors"
	"area/server/internal/generated/connectorsapi"
)

// snapshot is the catalogue of the registry of the connectors service, as
// the last pull request merged left it (ADR 0012).
const snapshot = "testdata/about.json"

// update rewrites the snapshot when the catalogue changed without breaking:
//
//	go test ./internal/connectors -run TestAboutMatchesTheSnapshot -update
var update = flag.Bool("update", false, "rewrite "+snapshot+" with the catalogue, unless a change breaks")

func TestGetAboutServesTheCatalogueOfTheRegistry(t *testing.T) {
	rec := call(t, about.method, about.path, "Bearer "+apiToken, "")

	var got connectorsapi.About
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("got %d %s, want 200 with the catalogue", rec.Code, rec.Body)
	}
	if want := catalogue.Build(testRegistry()); !reflect.DeepEqual(got, want) {
		t.Fatalf("catalogue =\n%+v\nwant the one of the registry\n%+v", got, want)
	}
}

// The catalogue of the registry is the committed snapshot. A pull request
// that changes it updates the snapshot, with -update, and the reviewer reads
// the diff.
func TestAboutMatchesTheSnapshot(t *testing.T) {
	current := catalogueOfTheService(t)
	if *update {
		breaks, err := catalogue.UpdateSnapshot(snapshot, current)
		if err != nil {
			t.Fatalf("update the snapshot: %v", err)
		}
		if len(breaks) > 0 {
			t.Fatalf("%s not rewritten: these changes break saved workflows; deprecate the node type and add a new one instead (ADR 0012):\n%s",
				snapshot, list(breaks))
		}
		return
	}
	want, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatalf("read the snapshot: %v", err)
	}
	got, err := catalogue.Encode(current)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("the catalogue is not %s. If the change is wanted, run\n"+
			"\tgo test ./internal/connectors -run TestAboutMatchesTheSnapshot -update\n"+
			"and commit the snapshot.", snapshot)
	}
}

// No change of the catalogue breaks a saved workflow (ADR 0012). The
// reference is the snapshot named by ABOUT_BASELINE, which the CI reads from
// the target branch of a pull request, or else the committed snapshot.
func TestAboutHasNoUndeclaredBreak(t *testing.T) {
	reference := os.Getenv("ABOUT_BASELINE")
	if reference == "" {
		reference = snapshot
	}

	breaks, err := catalogue.Undeclared(reference, catalogueOfTheService(t))

	if err != nil {
		t.Fatalf("compare with %s: %v", reference, err)
	}
	if len(breaks) > 0 {
		t.Fatalf("changes that break saved workflows, compared with %s; deprecate the node type and add a new one instead (ADR 0012):\n%s",
			reference, list(breaks))
	}
}

// catalogueOfTheService is the catalogue that the connectors service serves.
func catalogueOfTheService(t *testing.T) connectorsapi.About {
	t.Helper()
	registry, err := connectors.NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return catalogue.Build(registry)
}

func list(changes []catalogue.Change) string {
	lines := make([]string, len(changes))
	for i, c := range changes {
		lines[i] = "\t" + c.String()
	}
	return strings.Join(lines, "\n")
}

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
