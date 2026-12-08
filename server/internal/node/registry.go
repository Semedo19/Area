package node

import (
	"errors"
	"fmt"
	"slices"
)

// Registry holds the node types listed at start-up. It is never modified
// after NewRegistry, so it is safe for concurrent use. Catalog and Lookup
// return copies of the declarations.
type Registry struct {
	services []ServiceCatalog // in registration order
	entries  map[string]entry // by node type id
}

type entry struct {
	kind     Kind
	spec     Spec
	action   Action   // set for KindAction
	reaction Reaction // set for KindReaction
}

// ServiceCatalog is the declaration of one service and its node types, from
// which about.json is built.
type ServiceCatalog struct {
	Spec      ServiceSpec
	Actions   []Spec
	Reactions []Spec
}

// NewRegistry checks every declaration and returns the registry, or every
// error found: a badly declared node type stops the start-up instead of
// reaching the clients half-declared (ADR 0012).
func NewRegistry(services ...Service) (*Registry, error) {
	b := builder{entries: map[string]entry{}, serviceIDs: map[string]bool{}}
	for _, svc := range services {
		b.addService(svc)
	}
	if err := errors.Join(b.errs...); err != nil {
		return nil, fmt.Errorf("invalid node catalogue: %w", err)
	}
	return &Registry{services: b.services, entries: b.entries}, nil
}

// Catalog returns every service with its node types, in registration order.
func (r *Registry) Catalog() []ServiceCatalog {
	out := make([]ServiceCatalog, len(r.services))
	for i, s := range r.services {
		out[i] = s.clone()
	}
	return out
}

// Lookup returns the declaration of a node type of the given kind.
func (r *Registry) Lookup(kind Kind, typeID string) (Spec, bool) {
	e, ok := r.find(kind, typeID)
	if !ok {
		return Spec{}, false
	}
	return e.spec.clone(), true
}

func (r *Registry) find(kind Kind, typeID string) (entry, bool) {
	e, ok := r.entries[typeID]
	if !ok || e.kind != kind {
		return entry{}, false
	}
	return e, true
}

func (s ServiceCatalog) clone() ServiceCatalog {
	return ServiceCatalog{Spec: s.Spec.clone(), Actions: cloneSpecs(s.Actions), Reactions: cloneSpecs(s.Reactions)}
}

func cloneSpecs(specs []Spec) []Spec {
	out := make([]Spec, len(specs))
	for i, s := range specs {
		out[i] = s.clone()
	}
	return out
}

// builder collects the entries and every declaration error.
type builder struct {
	services   []ServiceCatalog
	entries    map[string]entry
	serviceIDs map[string]bool
	errs       []error
}

func (b *builder) fail(format string, args ...any) {
	b.errs = append(b.errs, fmt.Errorf(format, args...))
}

func (b *builder) addService(svc Service) {
	spec := svc.Spec.clone()
	b.checkService(spec)
	if len(svc.Actions)+len(svc.Reactions) == 0 {
		b.fail("service %q: no action nor reaction", spec.ID)
	}
	catalog := ServiceCatalog{Spec: spec, Actions: []Spec{}, Reactions: []Spec{}}
	for i, action := range svc.Actions {
		if action == nil {
			b.fail("service %q: nil action at index %d", spec.ID, i)
			continue
		}
		nodeSpec := b.addNode(spec.ID, action)
		b.entries[nodeSpec.ID] = entry{kind: KindAction, spec: nodeSpec, action: action}
		catalog.Actions = append(catalog.Actions, nodeSpec)
	}
	for i, reaction := range svc.Reactions {
		if reaction == nil {
			b.fail("service %q: nil reaction at index %d", spec.ID, i)
			continue
		}
		nodeSpec := b.addNode(spec.ID, reaction)
		b.entries[nodeSpec.ID] = entry{kind: KindReaction, spec: nodeSpec, reaction: reaction}
		catalog.Reactions = append(catalog.Reactions, nodeSpec)
	}
	b.services = append(b.services, catalog)
}

// addNode reads the declaration once, keeps a copy that the node can no
// longer change, and checks it before it joins the entries.
func (b *builder) addNode(serviceID string, n Node) Spec {
	spec := n.Spec().clone()
	b.checkNode(serviceID, spec)
	return spec
}

func (b *builder) checkService(s ServiceSpec) {
	if !idPattern.MatchString(s.ID) {
		b.fail("service %q: malformed id, want lowercase letters, digits and _", s.ID)
	} else if b.serviceIDs[s.ID] {
		b.fail("service %q: duplicate id", s.ID)
	}
	b.serviceIDs[s.ID] = true
	if !slices.Contains(subscriptions, s.Subscription) {
		b.fail("service %q: unknown subscription %q", s.ID, s.Subscription)
	}
	b.checkText(s.ID+".name", s.Name)
	b.checkText(s.ID+".description", s.Description)
}
