package workflows

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"area/server/internal/generated/connectorsapi"
)

// The codes of the rules that the API checks itself (contract,
// ValidationErrorCode). The connectors check the others (ADR 0023).
const (
	CodeNameEmpty         = "name_empty"
	CodeNameTooLong       = "name_too_long"
	CodeNoReaction        = "no_reaction"
	CodeBothBranchesEmpty = "both_branches_empty"
	CodeInvalidNodeID     = "invalid_node_id"
	CodeDuplicateNodeID   = "duplicate_node_id"
	CodeNodeIDReused      = "node_id_reused"
	CodeServiceNotLinked  = "service_not_linked"
)

// nodeID is the id of a node other than the trigger: node_N, N from 1.
var nodeID = regexp.MustCompile(`^node_([1-9][0-9]*)$`)

// maxNodeNumber keeps next_node_seq, an integer column, from overflowing: a
// node numbered above it could not be stored, and is an invalid id.
const maxNodeNumber = math.MaxInt32 - 1

// nodeNumber returns the N of node_N, if id is a valid node id.
func nodeNumber(id string) (int, bool) {
	m := nodeID.FindStringSubmatch(id)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n > maxNodeNumber {
		return 0, false
	}
	return n, true
}

// checkStructure checks the rules of def that do not depend on the
// catalogue: the name, the reactions, the branches and the node ids. current
// is the stored workflow that def replaces, nil for a new one. A node is
// named by the id it was sent with, whatever that id, as the connectors do.
func checkStructure(def Definition, current *Workflow) []Problem {
	var problems []Problem
	switch length := utf8.RuneCountInString(def.Name); {
	case length == 0:
		problems = append(problems, Problem{Code: CodeNameEmpty, Path: "name"})
	case length > MaxNameLength:
		problems = append(problems, Problem{Code: CodeNameTooLong, Path: "name",
			Args: map[string]string{"max": strconv.Itoa(MaxNameLength)}})
	}
	if len(def.reactions()) == 0 {
		problems = append(problems, Problem{Code: CodeNoReaction, Path: "reactions"})
	}
	if c := def.Condition; c != nil && len(c.Then) == 0 && len(c.Else) == 0 {
		problems = append(problems, Problem{Code: CodeBothBranchesEmpty, Path: c.ID})
	}
	return append(problems, checkNodeIDs(def, current)...)
}

// checkNodeIDs checks that each node other than the trigger has a node_N id,
// used once, and that a new node is not numbered below the next node number
// of current, so that a deleted id is never given again (ADR 0007).
func checkNodeIDs(def Definition, current *Workflow) []Problem {
	var problems []Problem
	stored := map[string]bool{}
	if current != nil {
		for _, id := range current.nodeIDs() {
			stored[id] = true
		}
	}
	seen := map[string]bool{}
	for _, id := range def.nodeIDs() {
		path := id + ".id"
		n, valid := nodeNumber(id)
		switch {
		case !valid:
			problems = append(problems, Problem{Code: CodeInvalidNodeID, Path: path})
		case seen[id]:
			problems = append(problems, Problem{Code: CodeDuplicateNodeID, Path: path, Args: map[string]string{"node": id}})
		case current != nil && !stored[id] && n < current.NextNodeSeq:
			problems = append(problems, Problem{Code: CodeNodeIDReused, Path: path,
				Args: map[string]string{"next_node_seq": strconv.Itoa(current.NextNodeSeq)}})
		}
		seen[id] = true
	}
	return problems
}

// holdsNUL tells whether a text of def holds the NUL character, anywhere:
// name, ids, types, condition, keys and values of the parameters. JSON
// accepts it, PostgreSQL does not.
func holdsNUL(def Definition) bool {
	texts := []string{def.Name, def.Trigger.Type}
	nul := valueHoldsNUL(def.Trigger.Params)
	for _, r := range def.reactions() {
		texts = append(texts, r.ID, r.Type)
		nul = nul || valueHoldsNUL(r.Params)
	}
	if c := def.Condition; c != nil {
		texts = append(texts, c.ID, c.Left, c.Operator)
		if c.Right != nil {
			texts = append(texts, *c.Right)
		}
	}
	return nul || slices.ContainsFunc(texts, func(t string) bool { return strings.ContainsRune(t, 0) })
}

// valueHoldsNUL looks for the NUL character in a decoded JSON value.
func valueHoldsNUL(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.ContainsRune(v, 0)
	case []any:
		return slices.ContainsFunc(v, valueHoldsNUL)
	case map[string]any:
		for key, item := range v {
			if strings.ContainsRune(key, 0) || valueHoldsNUL(item) {
				return true
			}
		}
	}
	return false
}

// nextNodeSeq returns the next node number once def is stored: above every
// node of def, and never below from.
func nextNodeSeq(def Definition, from int) int {
	next := from
	for _, id := range def.nodeIDs() {
		if n, ok := nodeNumber(id); ok && n+1 > next {
			next = n + 1
		}
	}
	return next
}

// canonical returns def with the empty parameters of its nodes removed:
// null, "" and []. Once def is valid, such a parameter is an optional one,
// since an empty required parameter is refused (missing_param). Two workflows
// that watch the same thing then share one watch (ADR 0007, ADR 0010).
func canonical(def Definition) Definition {
	out := def
	out.Trigger.Params = canonicalParams(def.Trigger.Params)
	out.Reactions = canonicalReactions(def.Reactions)
	if def.Condition != nil {
		c := *def.Condition
		c.Then = canonicalReactions(c.Then)
		c.Else = canonicalReactions(c.Else)
		out.Condition = &c
	}
	return out
}

func canonicalReactions(reactions []Reaction) []Reaction {
	out := make([]Reaction, len(reactions))
	for i, r := range reactions {
		out[i] = Reaction{ID: r.ID, Type: r.Type, Params: canonicalParams(r.Params)}
	}
	return out
}

func canonicalParams(params map[string]any) map[string]any {
	out := make(map[string]any, len(params))
	for id, value := range params {
		if !isEmpty(value) {
			out[id] = value
		}
	}
	return out
}

// isEmpty tells whether a parameter counts as absent: null, "" or [], as the
// connectors count it (node.ValidateParams).
func isEmpty(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	default:
		return false
	}
}

// reactions returns every reaction of def: the main chain, then the branches.
func (def Definition) reactions() []Reaction {
	if def.Condition == nil {
		return def.Reactions
	}
	return slices.Concat(def.Reactions, def.Condition.Then, def.Condition.Else)
}

// nodeIDs returns the ids of the nodes of def other than the trigger, in the
// order of the workflow.
func (def Definition) nodeIDs() []string {
	var ids []string
	for _, r := range def.Reactions {
		ids = append(ids, r.ID)
	}
	if c := def.Condition; c != nil {
		ids = append(ids, c.ID)
		for _, r := range slices.Concat(c.Then, c.Else) {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// types returns the node types of def, each once.
func (def Definition) types() []string {
	types := []string{def.Trigger.Type}
	for _, r := range def.reactions() {
		if !slices.Contains(types, r.Type) {
			types = append(types, r.Type)
		}
	}
	return types
}

// validationRequest is def as the connectors check it, with the deprecated
// types they accept (ADR 0012, ADR 0023).
func validationRequest(def Definition, acceptedDeprecated []string) connectorsapi.WorkflowValidationRequest {
	request := connectorsapi.WorkflowValidationRequest{
		Trigger:                 connectorsapi.WorkflowTrigger{Type: def.Trigger.Type, Params: params(def.Trigger.Params)},
		Reactions:               internalReactions(def.Reactions),
		AcceptedDeprecatedTypes: acceptedDeprecated,
	}
	if c := def.Condition; c != nil {
		request.Condition = &connectorsapi.WorkflowCondition{
			Id:            c.ID,
			Params:        connectorsapi.ConditionParams{Left: c.Left, Operator: c.Operator, Right: c.Right},
			ThenReactions: internalReactions(c.Then),
			ElseReactions: internalReactions(c.Else),
		}
	}
	return request
}

func internalReactions(reactions []Reaction) []connectorsapi.WorkflowReaction {
	out := make([]connectorsapi.WorkflowReaction, len(reactions))
	for i, r := range reactions {
		out[i] = connectorsapi.WorkflowReaction{Id: r.ID, Type: r.Type, Params: params(r.Params)}
	}
	return out
}

// params returns the parameters of a node, an empty object rather than null.
func params(p map[string]any) connectorsapi.NodeParams {
	if p == nil {
		return connectorsapi.NodeParams{}
	}
	return p
}

// fromConnectors returns the problems that the connectors found.
func fromConnectors(problems []connectorsapi.WorkflowProblem) []Problem {
	out := make([]Problem, len(problems))
	for i, p := range problems {
		out[i] = Problem{Code: string(p.Code), Path: p.Path}
		if p.Args != nil {
			out[i].Args = *p.Args
		}
	}
	return out
}
