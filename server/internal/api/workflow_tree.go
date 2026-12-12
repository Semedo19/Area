package api

import (
	"area/server/internal/generated/publicapi"
	"area/server/internal/workflows"
)

// definitionOf reads the tree of a workflow that a client sends
// (WorkflowInput, WorkflowUpdate).
func definitionOf(name string, trigger publicapi.TriggerNode, reactions []publicapi.ReactionNode, condition *publicapi.ConditionNode) workflows.Definition {
	def := workflows.Definition{
		Name:      name,
		Trigger:   workflows.Trigger{Type: trigger.Type, Params: trigger.Params},
		Reactions: reactionsOf(reactions),
	}
	if condition != nil {
		def.Condition = &workflows.Condition{
			ID:       condition.Id,
			Left:     condition.Params.Left,
			Operator: condition.Params.Operator,
			Right:    condition.Params.Right,
			Then:     reactionsOf(condition.ThenReactions),
			Else:     reactionsOf(condition.ElseReactions),
		}
	}
	return def
}

func reactionsOf(nodes []publicapi.ReactionNode) []workflows.Reaction {
	out := make([]workflows.Reaction, len(nodes))
	for i, n := range nodes {
		out[i] = workflows.Reaction{ID: n.Id, Type: n.Type, Params: n.Params}
	}
	return out
}

// workflowOf writes a stored workflow as the contract gives it (Workflow),
// with empty lists and objects rather than null.
func workflowOf(w workflows.Workflow) publicapi.Workflow {
	answer := publicapi.Workflow{
		Id:          w.ID,
		Version:     w.Version,
		Name:        w.Name,
		Active:      w.Active,
		Paused:      w.Paused,
		PausePolicy: publicapi.PausePolicy(w.PausePolicy),
		NextNodeSeq: w.NextNodeSeq,
		Trigger:     publicapi.TriggerNode{Type: w.Trigger.Type, Params: nodeParams(w.Trigger.Params)},
		Reactions:   reactionNodes(w.Reactions),
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
	if c := w.Condition; c != nil {
		answer.Condition = &publicapi.ConditionNode{
			Id:            c.ID,
			Params:        publicapi.ConditionParams{Left: c.Left, Operator: c.Operator, Right: c.Right},
			ThenReactions: reactionNodes(c.Then),
			ElseReactions: reactionNodes(c.Else),
		}
	}
	return answer
}

func reactionNodes(reactions []workflows.Reaction) []publicapi.ReactionNode {
	out := make([]publicapi.ReactionNode, len(reactions))
	for i, r := range reactions {
		out[i] = publicapi.ReactionNode{Id: r.ID, Type: r.Type, Params: nodeParams(r.Params)}
	}
	return out
}

func nodeParams(params map[string]any) publicapi.NodeParams {
	if params == nil {
		return publicapi.NodeParams{}
	}
	return params
}
