// Package catalog met à l'épreuve le schéma d'about.json et sa politique de version (ADR 0012).
package catalog

// SchemaVersion est la version du format du document, pas celle de son contenu : ajouter une Action ne la change pas.
const SchemaVersion = "1.0"

// Text porte un texte affiché par les clients, dans chaque langue de Document.Languages.
type Text map[string]string

// Document est la réponse de GET /about.json : publique, identique pour tous les utilisateurs.
type Document struct {
	SchemaVersion      string                `json:"schema_version"`
	Languages          []string              `json:"languages"`
	Services           []Service             `json:"services"`
	ConditionOperators map[string][]Operator `json:"condition_operators"`
}

type Service struct {
	ID           string `json:"id"`
	Name         Text   `json:"name"`
	Description  Text   `json:"description"`
	Subscription string `json:"subscription"` // "oauth2" ou "none"
	Actions      []Node `json:"actions"`
	Reactions    []Node `json:"reactions"`
}

// Node décrit une Action ou une REAction. Son identifiant ne change jamais de sens et n'est jamais réutilisé.
type Node struct {
	ID          string   `json:"id"`
	Name        Text     `json:"name"`
	Description Text     `json:"description"`
	Deprecated  bool     `json:"deprecated"`
	Params      []Param  `json:"params"`
	Outputs     []Output `json:"outputs"`
}

// Param est un paramètre de nœud. Il n'a pas de valeur par défaut : un paramètre facultatif absent ou vide vaut
// absent (ADR 0007).
type Param struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Name        Text   `json:"name"`
	Description Text   `json:"description"`
}

// Output est une clé publiée (ADR 0007), obligatoire ou facultative (ADR 0009).
type Output struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Optional bool   `json:"optional"`
	Name     Text   `json:"name"`
}

// Operator est un opérateur du nœud condition. Operand dit s'il attend une valeur à droite. Description dit aussi
// son résultat sur une valeur manquante (ADR 0009), que le builder affiche sans le coder en dur.
type Operator struct {
	ID          string `json:"id"`
	Operand     bool   `json:"operand"`
	Name        Text   `json:"name"`
	Description Text   `json:"description"`
}
