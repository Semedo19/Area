package connectors

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"area/server/internal/generated/connectorsapi"
	"area/server/internal/keypath"
	"area/server/internal/node"
)

// ValidateWorkflow checks, for the API, the rules of a workflow that depend
// on the catalogue (ADR 0023): the type and the parameters of each node, the
// condition, and every key path against the nodes visible from where it
// stands. It answers every problem found, in the order of the nodes, and the
// service of each node that needs a Subscription. It never relies on a valid
// structure: a node is checked under the id it was sent with, whatever that
// id.
func (s *Server) ValidateWorkflow(_ context.Context, request connectorsapi.ValidateWorkflowRequestObject) (connectorsapi.ValidateWorkflowResponseObject, error) {
	w := request.Body
	check := workflowCheck{
		registry: s.registry, subscribed: subscribedServices(s.registry), accepted: w.AcceptedDeprecatedTypes,
		// Empty lists, never null, as the contract requires.
		problems: []connectorsapi.WorkflowProblem{}, subscriptions: []connectorsapi.NodeSubscription{},
	}
	// A node reads the trigger and the reactions before it on its path
	// (ADR 0007): never itself, so each one is checked before it is seen.
	main := visible{}
	main.see("trigger", check.node("trigger", node.KindAction, w.Trigger.Type, w.Trigger.Params, main))
	for _, r := range w.Reactions {
		main.see(r.Id, check.node(r.Id, node.KindReaction, r.Type, r.Params, main))
	}
	if c := w.Condition; c != nil {
		// The condition ends the main chain, and publishes nothing. Each
		// branch reads the main chain, then its own earlier nodes.
		check.condition(c, main)
		for _, reactions := range [][]connectorsapi.WorkflowReaction{c.ThenReactions, c.ElseReactions} {
			branch := maps.Clone(main)
			for _, r := range reactions {
				branch.see(r.Id, check.node(r.Id, node.KindReaction, r.Type, r.Params, branch))
			}
		}
	}
	if check.err != nil {
		return nil, check.err
	}
	return connectorsapi.ValidateWorkflow200JSONResponse{
		Problems: check.problems, NodeSubscriptions: check.subscriptions,
	}, nil
}

// workflowCheck collects the problems of one workflow.
type workflowCheck struct {
	registry *node.Registry
	// subscribed holds the services that a user links with a Subscription.
	subscribed map[string]bool
	// accepted lists the deprecated types that this workflow may use.
	accepted      []string
	problems      []connectorsapi.WorkflowProblem
	subscriptions []connectorsapi.NodeSubscription
	// err is a problem code outside WorkflowProblemCode: a bug of this
	// service, which the API must not return to a client.
	err error
}

// node checks the type and the parameters of the node id, with the nodes it
// can read, and returns the declaration of its type, if the catalogue has it.
func (c *workflowCheck) node(id string, kind node.Kind, typeID string, params map[string]any, nodes visible) *node.Spec {
	spec, known := c.registry.Lookup(kind, typeID)
	if known && spec.Deprecated && !slices.Contains(c.accepted, typeID) {
		c.add(id, node.Problem{
			Code: string(connectorsapi.WorkflowProblemCodeDeprecatedNodeType), Path: "type",
			Args: map[string]string{"type": typeID},
		})
	}
	for _, problem := range c.registry.ValidateParams(kind, typeID, params) {
		c.add(id, problem)
	}
	if !known {
		// Without declarations, nothing tells which values are key paths.
		return nil
	}
	c.references(id, spec.Params, params, nodes)
	if service, _, _ := strings.Cut(typeID, "."); c.subscribed[service] {
		c.subscriptions = append(c.subscriptions, connectorsapi.NodeSubscription{Node: id, Service: service})
	}
	return &spec
}

// references checks the key paths of the declared parameters of the node id
// against the nodes it can read: a text accepts a key of any type, and a
// parameter of another type a key of its own type. Each key path is reported
// once per parameter.
func (c *workflowCheck) references(id string, decls []node.Param, params map[string]any, nodes visible) {
	for _, p := range decls {
		want := p.Type
		if p.Type == node.TypeString {
			want = ""
		}
		reported := map[keypath.Ref]bool{}
		for _, ref := range node.References(p.Type, params[p.ID]) {
			if !reported[ref] {
				reported[ref] = true
				c.reference(id, "params."+p.ID, ref, nodes, want)
			}
		}
	}
}

// reference checks the key path ref, found at path in the node id: it names a
// node visible from there, and a key that node publishes, of type want unless
// want is empty.
func (c *workflowCheck) reference(id, path string, ref keypath.Ref, nodes visible, want node.Type) {
	spec, seen := nodes[ref.Node]
	typ, declared := nodes.typeOf(ref)
	switch {
	case !seen:
		c.add(id, refProblem(connectorsapi.WorkflowProblemCodeUnknownNode, path, ref))
	case spec == nil:
		// unknown_node_type already refuses that node, whose keys are unknown.
	case !declared:
		c.add(id, refProblem(connectorsapi.WorkflowProblemCodeUnknownKey, path, ref))
	case want != "" && typ != want:
		problem := refProblem(connectorsapi.WorkflowProblemCodeKeyTypeMismatch, path, ref)
		problem.Args["type"] = string(want)
		c.add(id, problem)
	}
}

// refProblem returns a problem of the key path ref, which its args name.
func refProblem(code connectorsapi.WorkflowProblemCode, path string, ref keypath.Ref) node.Problem {
	return node.Problem{Code: string(code), Path: path, Args: map[string]string{"ref": ref.String()}}
}

// condition checks the condition against the nodes of the main chain: left
// names a visible key, of any type, and the comparison suits that type.
func (c *workflowCheck) condition(cond *connectorsapi.WorkflowCondition, nodes visible) {
	if ref, lone := keypath.Lone(cond.Params.Left); lone {
		c.reference(cond.Id, "params.left", ref, nodes, "")
	}
	comparison := node.Condition{Left: cond.Params.Left, Operator: cond.Params.Operator, Right: cond.Params.Right}
	for _, problem := range node.ValidateCondition(comparison, nodes.typeOf) {
		c.add(cond.Id, problem)
	}
}

// visible holds the nodes that a node can read, by id, with the declaration
// of their type: nil when the catalogue does not have it.
type visible map[string]*node.Spec

// see makes a node visible to the nodes after it. A repeated id keeps its
// first node.
func (v visible) see(id string, spec *node.Spec) {
	if _, seen := v[id]; !seen {
		v[id] = spec
	}
}

// typeOf returns the declared type of the key ref names, if a visible node
// of a known type publishes it.
func (v visible) typeOf(ref keypath.Ref) (node.Type, bool) {
	spec := v[ref.Node]
	if spec == nil {
		return "", false
	}
	i := slices.IndexFunc(spec.Outputs, func(o node.Output) bool { return o.ID == ref.Key })
	if i < 0 {
		return "", false
	}
	return spec.Outputs[i].Type, true
}

// subscribedServices returns the ids of the services that a user links with
// a Subscription: every service whose catalogue subscription is not none.
func subscribedServices(registry *node.Registry) map[string]bool {
	subscribed := map[string]bool{}
	for _, service := range registry.Catalog() {
		if service.Spec.Subscription != node.SubscriptionNone {
			subscribed[service.Spec.ID] = true
		}
	}
	return subscribed
}

// add records a problem of the node id, with a path from the root of the
// workflow.
func (c *workflowCheck) add(id string, problem node.Problem) {
	code := connectorsapi.WorkflowProblemCode(problem.Code)
	if !code.Valid() {
		c.err = fmt.Errorf("node %s: problem %q is outside WorkflowProblemCode", id, problem.Code)
		return
	}
	answer := connectorsapi.WorkflowProblem{Code: code, Path: id + "." + problem.Path}
	if len(problem.Args) > 0 {
		args := problem.Args
		answer.Args = &args
	}
	c.problems = append(c.problems, answer)
}
