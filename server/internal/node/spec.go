package node

import (
	"maps"
	"slices"
)

// Type is the type of a parameter or of a published key (ADR 0007).
type Type string

// The five value types. The Go type a value takes in Values is given for each.
const (
	TypeString     Type = "string"      // string
	TypeNumber     Type = "number"      // float64, finite
	TypeBoolean    Type = "boolean"     // bool
	TypeDatetime   Type = "datetime"    // time.Time, non-zero; RFC 3339 text in JSON
	TypeStringList Type = "string_list" // []string, never nil: [] in JSON, not null
)

var types = []Type{TypeString, TypeNumber, TypeBoolean, TypeDatetime, TypeStringList}

// Kind tells an Action from a REAction.
type Kind string

const (
	KindAction   Kind = "action"
	KindReaction Kind = "reaction"
)

// Subscription is how a user links a service (ADR 0012).
type Subscription string

const (
	SubscriptionOAuth2 Subscription = "oauth2"
	SubscriptionNone   Subscription = "none"
)

var subscriptions = []Subscription{SubscriptionOAuth2, SubscriptionNone}

// Languages lists the languages every Text must provide (ADR 0012).
func Languages() []string { return []string{"fr", "en"} }

// Text is a text shown by the clients, keyed by language.
type Text map[string]string

// ServiceSpec declares a third-party service.
type ServiceSpec struct {
	ID           string // lowercase, e.g. "github"; never renamed nor reused
	Name         Text
	Description  Text
	Subscription Subscription
}

// Spec declares an Action or a REAction type: what about.json shows, what
// ValidateParams checks and what Execute or Poll must publish.
type Spec struct {
	ID          string // "<service>.<name>", e.g. "github.issue_opened"; never renamed nor reused
	Name        Text
	Description Text
	Deprecated  bool // refused in new workflows, kept for existing ones (ADR 0012)
	Params      []Param
	Outputs     []Output
}

// Param declares a parameter. It has no default value: when a workflow is
// saved, an optional parameter that is empty is removed (ADR 0007). At run
// time a text can still be empty, when its key paths were missing (ADR 0009).
type Param struct {
	ID          string
	Type        Type
	Required    bool
	Name        Text
	Description Text // shown under the field; says the expected format, if any
}

// Output declares a published key. Only an optional key may be missing
// (ADR 0009).
type Output struct {
	ID       string
	Type     Type
	Optional bool
	Name     Text
}

func (s ServiceSpec) clone() ServiceSpec {
	s.Name, s.Description = maps.Clone(s.Name), maps.Clone(s.Description)
	return s
}

func (s Spec) clone() Spec {
	s.Name, s.Description = maps.Clone(s.Name), maps.Clone(s.Description)
	s.Params = slices.Clone(s.Params)
	for i := range s.Params {
		s.Params[i].Name = maps.Clone(s.Params[i].Name)
		s.Params[i].Description = maps.Clone(s.Params[i].Description)
	}
	s.Outputs = slices.Clone(s.Outputs)
	for i := range s.Outputs {
		s.Outputs[i].Name = maps.Clone(s.Outputs[i].Name)
	}
	return s
}
