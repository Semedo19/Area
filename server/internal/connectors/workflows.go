package connectors

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"area/server/internal/generated/connectorsapi"
	"area/server/internal/keypath"
	"area/server/internal/node"
)

// ValidateWorkflow checks, for the API, the rules of a workflow that depend
// on the catalogue (ADR 0023): the type and the parameters of each node, then
// the condition against the nodes visible from it. It answers every problem
// found, in the order of the nodes, and the service of each node that needs a
// Subscription. It never relies on a valid structure: a node is checked under
// the id it was sent with, whatever that id.
func (s *Server) ValidateWorkflow(_ context.Context, request connectorsapi.ValidateWorkflowRequestObject) (connectorsapi.ValidateWorkflowResponseObject, error) {
	w := request.Body
	check := workflowCheck{
		registry: s.registry, subscribed: subscribedServices(s.registry),
		accepted: w.AcceptedDeprecatedTypes, visible: map[string][]node.Output{},
		// Empty lists, never null, as the contract requires.
		problems: []connectorsapi.WorkflowProblem{}, subscriptions: []connectorsapi.NodeSubscription{},
	}
	check.see("trigger", check.node("trigger", node.KindAction, w.Trigger.Type, w.Trigger.Params))
	for _, r := range w.Reactions {
		check.see(r.Id, check.node(r.Id, node.KindReaction, r.Type, r.Params))
	}
	if c := w.Condition; c != nil {
		// The main chain is visible from the condition, which ends it
		// (ADR 0007); the branches are not.
		check.condition(c)
		for _, r := range slices.Concat(c.ThenReactions, c.ElseReactions) {
			check.node(r.Id, node.KindReaction, r.Type, r.Params)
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
	accepted []string
	// visible holds the published keys of the nodes of the main chain checked
	// so far, by id: the nodes a condition placed after them can read.
	visible       map[string][]node.Output
	problems      []connectorsapi.WorkflowProblem
	subscriptions []connectorsapi.NodeSubscription
	// err is a problem code outside WorkflowProblemCode: a bug of this
	// service, which the API must not return to a client.
	err error
}

// node checks the type and the parameters of the node id, and returns the
// declaration of its type, if the catalogue has it.
func (c *workflowCheck) node(id string, kind node.Kind, typeID string, params map[string]any) *node.Spec {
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
		return nil
	}
	if service, _, _ := strings.Cut(typeID, "."); c.subscribed[service] {
		c.subscriptions = append(c.subscriptions, connectorsapi.NodeSubscription{Node: id, Service: service})
	}
	return &spec
}

// see makes the published keys of a node of the main chain visible from the
// condition. A repeated id keeps its first node.
func (c *workflowCheck) see(id string, spec *node.Spec) {
	if _, seen := c.visible[id]; spec != nil && !seen {
		c.visible[id] = spec.Outputs
	}
}

// condition checks the comparison of the condition against the keys of the
// nodes before it.
func (c *workflowCheck) condition(cond *connectorsapi.WorkflowCondition) {
	typeOf := func(ref keypath.Ref) (node.Type, bool) {
		i := slices.IndexFunc(c.visible[ref.Node], func(o node.Output) bool { return o.ID == ref.Key })
		if i < 0 {
			return "", false
		}
		return c.visible[ref.Node][i].Type, true
	}
	comparison := node.Condition{Left: cond.Params.Left, Operator: cond.Params.Operator, Right: cond.Params.Right}
	for _, problem := range node.ValidateCondition(comparison, typeOf) {
		c.add(cond.Id, problem)
	}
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
