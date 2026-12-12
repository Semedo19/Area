// Package catalogue builds about.json from the registry of the node types,
// and keeps its content compatible from one version to the next (ADR 0012).
//
// # The document
//
// Build turns the registry into the document that the connectors give the
// API, and the API gives the clients: the services in the order of their
// registration, their Actions and REActions with their parameters and
// published keys, the operators of the condition, and every text in each
// language. Nothing else lists the catalogue: a node type added to the
// registry appears in it, and its shape does not change (ENG-EXT).
//
// # Its evolution
//
// The content only changes by additions. Compare classifies each difference
// between two documents, compatible or breaking. A snapshot of the document
// is committed, and is the reference of the tests of the connectors:
// UpdateSnapshot rewrites it only for a compatible change, and Undeclared
// lists the breaking changes against a reference, the snapshot of the target
// branch in the CI.
package catalogue

import (
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
)

// SchemaVersion is the version of the format of the document, major.minor,
// not of its content: adding a node type does not change it.
const SchemaVersion = "1.0"

// Build returns the catalogue of registry. Each call returns a new document:
// changing it changes nothing in registry.
func Build(registry *node.Registry) connectorsapi.About {
	services := registry.Catalog()
	out := connectorsapi.About{
		SchemaVersion:      SchemaVersion,
		Languages:          node.Languages(),
		Services:           make([]connectorsapi.AboutService, len(services)),
		ConditionOperators: operators(node.ConditionOperators()),
	}
	for i, s := range services {
		out.Services[i] = connectorsapi.AboutService{
			Id:           s.Spec.ID,
			Name:         connectorsapi.LocalizedText(s.Spec.Name),
			Description:  connectorsapi.LocalizedText(s.Spec.Description),
			Subscription: string(s.Spec.Subscription),
			Actions:      nodeTypes(s.Actions),
			Reactions:    nodeTypes(s.Reactions),
		}
	}
	return out
}

func nodeTypes(specs []node.Spec) []connectorsapi.AboutNodeType {
	out := make([]connectorsapi.AboutNodeType, len(specs))
	for i, s := range specs {
		out[i] = connectorsapi.AboutNodeType{
			Id:          s.ID,
			Name:        connectorsapi.LocalizedText(s.Name),
			Description: connectorsapi.LocalizedText(s.Description),
			Deprecated:  s.Deprecated,
			Params:      params(s.Params),
			Outputs:     outputs(s.Outputs),
		}
	}
	return out
}

func params(decls []node.Param) []connectorsapi.AboutParam {
	out := make([]connectorsapi.AboutParam, len(decls))
	for i, p := range decls {
		out[i] = connectorsapi.AboutParam{
			Id:          p.ID,
			Type:        string(p.Type),
			Required:    p.Required,
			Name:        connectorsapi.LocalizedText(p.Name),
			Description: connectorsapi.LocalizedText(p.Description),
		}
	}
	return out
}

func outputs(decls []node.Output) []connectorsapi.AboutOutput {
	out := make([]connectorsapi.AboutOutput, len(decls))
	for i, o := range decls {
		out[i] = connectorsapi.AboutOutput{
			Id:       o.ID,
			Type:     string(o.Type),
			Optional: o.Optional,
			Name:     connectorsapi.LocalizedText(o.Name),
		}
	}
	return out
}

func operators(byType map[node.Type][]node.Operator) map[string][]connectorsapi.ConditionOperator {
	out := make(map[string][]connectorsapi.ConditionOperator, len(byType))
	for typ, ops := range byType {
		list := make([]connectorsapi.ConditionOperator, len(ops))
		for i, op := range ops {
			list[i] = connectorsapi.ConditionOperator{
				Id:          op.ID,
				Operand:     op.Operand,
				Name:        connectorsapi.LocalizedText(op.Name),
				Description: connectorsapi.LocalizedText(op.Description),
			}
		}
		out[string(typ)] = list
	}
	return out
}
