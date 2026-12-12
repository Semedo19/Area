package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"area/server/internal/generated/connectorsapi"
)

// Encode returns doc as its snapshot holds it: indented, in a stable order,
// with a final newline. Two equal documents give the same bytes.
func Encode(doc connectorsapi.About) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(doc); err != nil {
		return nil, fmt.Errorf("encode the catalogue: %w", err)
	}
	return buf.Bytes(), nil
}

// Load reads a snapshot.
func Load(path string) (connectorsapi.About, error) {
	var doc connectorsapi.About
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return doc, fmt.Errorf("read the snapshot: %w", err)
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, fmt.Errorf("read the snapshot %s: %w", path, err)
	}
	return doc, nil
}

// Undeclared returns the breaking changes from the snapshot at reference to
// cur. In the CI, on a pull request, reference is the snapshot of the target
// branch: updating the snapshot in the pull request does not hide a break.
func Undeclared(reference string, cur connectorsapi.About) ([]Change, error) {
	old, err := Load(reference)
	if err != nil {
		return nil, err
	}
	return Breaking(Compare(old, cur)), nil
}

// UpdateSnapshot writes cur to the snapshot at path, unless a change from
// that snapshot breaks: then it returns the breaking changes and leaves the
// snapshot as it is. A missing snapshot is created.
func UpdateSnapshot(path string, cur connectorsapi.About) ([]Change, error) {
	breaks, err := Undeclared(path, cur)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	case len(breaks) > 0:
		return breaks, nil
	}
	data, err := Encode(cur)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, fmt.Errorf("write the snapshot: %w", err)
	}
	return nil, nil
}
