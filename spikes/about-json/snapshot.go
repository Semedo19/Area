package catalog

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
)

// Encode renvoie le document sous la forme de l'instantané committé : indenté, dans un ordre stable, avec une fin de
// ligne finale.
func Encode(d Document) ([]byte, error) {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Load lit un instantané.
func Load(path string) (Document, error) {
	var d Document
	raw, err := os.ReadFile(path)
	if err != nil {
		return d, err
	}
	return d, json.Unmarshal(raw, &d)
}

// Undeclared compare le registre à une référence et renvoie ses ruptures. En CI, sur une PR, la référence est
// l'instantané de la branche cible : mettre à jour l'instantané dans la PR ne masque donc pas une rupture.
func Undeclared(reference string, cur Document) ([]Change, error) {
	old, err := Load(reference)
	if err != nil {
		return nil, err
	}
	return Breaking(Compare(old, cur)), nil
}

// UpdateSnapshot réécrit l'instantané avec le registre, seulement si le changement est compatible. Face à une
// rupture, il renvoie les ruptures et laisse l'instantané intact. Un instantané absent est créé.
func UpdateSnapshot(path string, cur Document) ([]Change, error) {
	breaks, err := Undeclared(path, cur)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if len(breaks) > 0 {
		return breaks, nil
	}
	data, err := Encode(cur)
	if err != nil {
		return nil, err
	}
	return nil, os.WriteFile(path, data, 0o644)
}
