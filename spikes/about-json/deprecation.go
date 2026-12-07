package catalog

import (
	"cmp"
	"slices"
)

// ValidationError reprend le format des refus de l'ADR 0007 : un code stable, le chemin du nœud et ses arguments.
type ValidationError struct {
	Code string            `json:"code"`
	Path string            `json:"path"`
	Args map[string]string `json:"args"`
}

// DeprecatedUses applique la règle de dépréciation à l'enregistrement d'un workflow. nodes associe le chemin de chaque
// nœud (« trigger », « node_2 ») à son type. previous liste les types de la version enregistrée du workflow, vide pour
// un nouveau workflow. Un type déprécié n'est accepté que si cette version l'utilisait déjà. La revalidation à
// l'activation n'applique pas cette règle : un workflow désactivé pour être modifié doit pouvoir être réactivé.
func DeprecatedUses(d Document, nodes map[string]string, previous []string) []ValidationError {
	var errs []ValidationError
	catalog := index(d)
	for path, typ := range nodes {
		if n, known := catalog[typ]; known && n.node.Deprecated && !slices.Contains(previous, typ) {
			errs = append(errs, ValidationError{Code: "deprecated_node_type", Path: path, Args: map[string]string{"type": typ}})
		}
	}
	slices.SortFunc(errs, func(a, b ValidationError) int { return cmp.Compare(a.Path, b.Path) })
	return errs
}
