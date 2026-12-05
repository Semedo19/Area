// Package keypath met à l'épreuve les règles de l'ADR 0009 : valeur manquante à l'exécution d'un key path, et texte
// d'une valeur qui n'est pas du texte.
package keypath

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Kind est le type déclaré d'une clé publiée (ADR 0007).
type Kind string

const (
	String     Kind = "string"
	Number     Kind = "number"
	Boolean    Kind = "boolean"
	Datetime   Kind = "datetime"
	StringList Kind = "string_list"
)

// Value est une valeur publiée par un nœud. Missing vaut vrai quand une clé facultative n'a pas été renvoyée.
type Value struct {
	Kind    Kind
	Str     string
	Num     float64
	Bool    bool
	Time    time.Time
	List    []string
	Missing bool
}

// KeyDecl est la déclaration d'une clé publiée, telle que le catalogue la donne.
type KeyDecl struct {
	Name     string
	Kind     Kind
	Optional bool
}

var errNonConforming = errors.New("réponse du service non conforme")

// CheckOutputs contrôle la réponse d'un service avant de la publier. Une clé obligatoire absente, ou une valeur du
// mauvais type, fait échouer le nœud qui publie. Une clé facultative absente est publiée comme manquante.
func CheckOutputs(decls []KeyDecl, got map[string]Value) (map[string]Value, error) {
	published := make(map[string]Value, len(decls))
	for _, d := range decls {
		v, ok := got[d.Name]
		switch {
		case !ok && d.Optional:
			published[d.Name] = Value{Kind: d.Kind, Missing: true}
		case !ok:
			return nil, fmt.Errorf("%w : clé obligatoire %q absente", errNonConforming, d.Name)
		case v.Kind != d.Kind:
			return nil, fmt.Errorf("%w : %q est de type %s au lieu de %s", errNonConforming, d.Name, v.Kind, d.Kind)
		default:
			published[d.Name] = v
		}
	}
	return published, nil
}

// Text écrit une valeur dans un paramètre texte, avec un format fixe, le même pour tous les utilisateurs.
func Text(v Value) string {
	switch v.Kind {
	case Number:
		return strconv.FormatFloat(v.Num, 'f', -1, 64)
	case Boolean:
		return strconv.FormatBool(v.Bool)
	case Datetime:
		return v.Time.UTC().Format(time.RFC3339)
	case StringList:
		return strings.Join(v.List, ", ")
	default:
		return v.Str
	}
}
