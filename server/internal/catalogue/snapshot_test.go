package catalogue_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"area/server/internal/catalogue"
	"area/server/internal/generated/connectorsapi"
)

// writeSnapshot writes doc as a snapshot in a new directory, and returns its
// path.
func writeSnapshot(t *testing.T, doc connectorsapi.About) string {
	t.Helper()
	data, err := catalogue.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "about.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// withNumberAsText changes the type of a published key: a break.
func withNumberAsText() connectorsapi.About {
	doc := base()
	issueOpened(&doc).Outputs[2].Type = "string"
	return doc
}

func TestEncodeThenLoadGivesTheSameDocument(t *testing.T) {
	first, err := catalogue.Encode(base())
	if err != nil {
		t.Fatal(err)
	}
	second, _ := catalogue.Encode(base())

	if !bytes.Equal(first, second) || !bytes.HasSuffix(first, []byte("}\n")) {
		t.Fatalf("Encode is not stable, or does not end with a newline:\n%s", first)
	}
	loaded, err := catalogue.Load(writeSnapshot(t, base()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, base()) {
		t.Fatalf("Load(Encode(doc)) = %+v, want doc", loaded)
	}
}

func TestUpdateSnapshotWritesACompatibleChange(t *testing.T) {
	path := writeSnapshot(t, base())
	cur := base()
	issueOpened(&cur).Outputs = append(issueOpened(&cur).Outputs, connectorsapi.AboutOutput{Id: "author", Type: "string", Name: text("Author")})

	breaks, err := catalogue.UpdateSnapshot(path, cur)

	want, _ := catalogue.Encode(cur)
	if err != nil || breaks != nil || !bytes.Equal(readFile(t, path), want) {
		t.Fatalf("UpdateSnapshot = %v, %v, want the snapshot rewritten", breaks, err)
	}
}

func TestUpdateSnapshotRefusesABreak(t *testing.T) {
	path := writeSnapshot(t, base())
	before := readFile(t, path)

	breaks, err := catalogue.UpdateSnapshot(path, withNumberAsText())

	if err != nil || len(breaks) != 1 || breaks[0].Path != "github.issue_opened.outputs.number" {
		t.Fatalf("UpdateSnapshot = %v, %v, want the break of outputs.number", breaks, err)
	}
	if !bytes.Equal(readFile(t, path), before) {
		t.Fatal("the snapshot was rewritten despite the break")
	}
}

func TestUpdateSnapshotCreatesAMissingSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "about.json")

	breaks, err := catalogue.UpdateSnapshot(path, base())

	want, _ := catalogue.Encode(base())
	if err != nil || breaks != nil || !bytes.Equal(readFile(t, path), want) {
		t.Fatalf("UpdateSnapshot = %v, %v, want the snapshot created", breaks, err)
	}
}

// A pull request changes the type of a key and updates its snapshot by hand:
// against that snapshot, no break; against the one of main, which the CI
// passes as the reference, the break.
func TestUndeclaredComparesWithTheReference(t *testing.T) {
	ofMain := writeSnapshot(t, base())
	ofPullRequest := writeSnapshot(t, withNumberAsText())

	own, err := catalogue.Undeclared(ofPullRequest, withNumberAsText())
	if err != nil || own != nil {
		t.Fatalf("against its own snapshot: %v, %v, want no break", own, err)
	}
	breaks, err := catalogue.Undeclared(ofMain, withNumberAsText())
	if err != nil || len(breaks) != 1 || breaks[0].Path != "github.issue_opened.outputs.number" {
		t.Fatalf("against main: %v, %v, want the break of outputs.number", breaks, err)
	}
}

// A reference that cannot be read fails: a wrong ABOUT_BASELINE in the CI
// must not let a break through.
func TestUndeclaredFailsWithoutItsReference(t *testing.T) {
	if _, err := catalogue.Undeclared(filepath.Join(t.TempDir(), "missing.json"), base()); err == nil {
		t.Fatal("Undeclared on a missing reference: no error")
	}
}
