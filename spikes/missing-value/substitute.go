package keypath

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Outputs regroupe les valeurs publiées par les nœuds déjà exécutés : nœud, puis clé.
type Outputs map[string]map[string]Value

var (
	keyPath         = regexp.MustCompile(`\{\{\s*(trigger|node_[1-9][0-9]*)\.([a-z][a-z0-9_]*)\s*\}\}`)
	ErrMissingValue = errors.New("missing_value")
	errNotAKeyPath  = errors.New("le paramètre n'est pas un key path seul")
)

// lookup renvoie la valeur d'un key path, ou faux si elle manque.
func (o Outputs) lookup(node, key string) (Value, bool) {
	v, ok := o[node][key]
	if !ok || v.Missing {
		return Value{}, false
	}
	return v, true
}

// SubstituteText remplace chaque key path d'un paramètre texte par le texte de sa valeur. Une valeur manquante
// devient une chaîne vide, et son key path est renvoyé pour l'avertissement du run. Le modèle n'est parcouru qu'une
// fois : une valeur qui contient elle-même « {{ … }} » est recopiée telle quelle, jamais réinterprétée.
func SubstituteText(template string, out Outputs) (string, []string) {
	var missing []string
	result := keyPath.ReplaceAllStringFunc(template, func(match string) string {
		parts := keyPath.FindStringSubmatch(match)
		v, ok := out.lookup(parts[1], parts[2])
		if !ok {
			missing = append(missing, parts[1]+"."+parts[2])
			return ""
		}
		return Text(v)
	})
	return result, missing
}

// ResolveTyped lit un paramètre d'un autre type que le texte, qui ne contient qu'un key path. Une valeur manquante
// fait échouer le nœud : aucune valeur par défaut n'a de sens pour un nombre, une date ou un booléen.
func ResolveTyped(param string, out Outputs) (Value, error) {
	parts := keyPath.FindStringSubmatch(param)
	if parts == nil || strings.TrimSpace(param) != parts[0] {
		return Value{}, errNotAKeyPath
	}
	v, ok := out.lookup(parts[1], parts[2])
	if !ok {
		return Value{}, fmt.Errorf("%w : %s.%s", ErrMissingValue, parts[1], parts[2])
	}
	return v, nil
}
