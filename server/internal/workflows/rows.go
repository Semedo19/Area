package workflows

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The values of workflow_node (00001): a workflow is a main chain, then at
// most one condition, last of the chain, followed by its two branches.
const (
	kindTrigger   = "trigger"
	kindReaction  = "reaction"
	kindCondition = "condition"
	branchMain    = "main"
	branchThen    = "then"
	branchElse    = "else"
	triggerID     = "trigger"
)

// nodeRow is a row of workflow_node.
type nodeRow struct {
	id, kind, branch string
	typ              *string // NULL for the condition
	params           map[string]any
}

// get reads a workflow of userID with its nodes.
func get(ctx context.Context, db reader, userID, id uuid.UUID) (Workflow, error) {
	rows, err := db.Query(ctx, selectWorkflows+` WHERE w.id = $1 AND w.user_id = $2`, id, userID)
	if err != nil {
		return Workflow{}, fmt.Errorf("read the workflow: %w", err)
	}
	w, err := pgx.CollectExactlyOneRow(rows, scanWorkflow)
	if errors.Is(err, pgx.ErrNoRows) {
		return Workflow{}, ErrNotFound
	}
	if err != nil {
		return Workflow{}, fmt.Errorf("read the workflow: %w", err)
	}
	nodes, err := readNodes(ctx, db, selectNodes+` WHERE n.workflow_id = $1 ORDER BY n.position`, id)
	if err != nil {
		return Workflow{}, err
	}
	w.Definition = assemble(w.Name, nodes[id])
	return w, nil
}

// scanWorkflow reads a row of selectWorkflows, without its nodes.
func scanWorkflow(row pgx.CollectableRow) (Workflow, error) {
	var w Workflow
	var policy string
	err := row.Scan(&w.ID, &w.Version, &w.Name, &w.Active, &policy, &w.NextNodeSeq, &w.CreatedAt, &w.UpdatedAt, &w.Paused)
	w.PausePolicy = PausePolicy(policy)
	return w, err
}

// readNodes runs a query of selectNodes, and returns its rows by workflow, in
// the order of the query.
func readNodes(ctx context.Context, db reader, sql string, args ...any) (map[uuid.UUID][]nodeRow, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("read the nodes: %w", err)
	}
	nodes := map[uuid.UUID][]nodeRow{}
	var workflowID uuid.UUID
	var n nodeRow
	_, err = pgx.ForEachRow(rows, []any{&workflowID, &n.id, &n.kind, &n.branch, &n.typ, &n.params}, func() error {
		nodes[workflowID] = append(nodes[workflowID], n)
		n = nodeRow{}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the nodes: %w", err)
	}
	return nodes, nil
}

// assemble builds the tree of a workflow from its rows, each branch in the
// order of its positions.
func assemble(name string, rows []nodeRow) Definition {
	def := Definition{Name: name, Reactions: []Reaction{}}
	var then, otherwise []Reaction
	for _, n := range rows {
		switch {
		case n.kind == kindTrigger:
			def.Trigger = Trigger{Type: *n.typ, Params: n.params}
		case n.kind == kindCondition:
			def.Condition = conditionOf(n)
		case n.branch == branchThen:
			then = append(then, Reaction{ID: n.id, Type: *n.typ, Params: n.params})
		case n.branch == branchElse:
			otherwise = append(otherwise, Reaction{ID: n.id, Type: *n.typ, Params: n.params})
		default:
			def.Reactions = append(def.Reactions, Reaction{ID: n.id, Type: *n.typ, Params: n.params})
		}
	}
	if def.Condition != nil {
		def.Condition.Then = orNone(then)
		def.Condition.Else = orNone(otherwise)
	}
	return def
}

// conditionOf reads the comparison that a condition row keeps in params.
func conditionOf(n nodeRow) *Condition {
	c := &Condition{ID: n.id}
	c.Left, _ = n.params["left"].(string)
	c.Operator, _ = n.params["operator"].(string)
	if right, ok := n.params["right"].(string); ok {
		c.Right = &right
	}
	return c
}

// insertNodes records the nodes of def, one row each, in one round trip.
func insertNodes(ctx context.Context, tx pgx.Tx, workflowID uuid.UUID, def Definition) error {
	batch := &pgx.Batch{}
	add := func(id, kind, branch string, position int, typ any, params map[string]any) {
		if params == nil {
			params = map[string]any{}
		}
		batch.Queue(`INSERT INTO workflow_node (workflow_id, node_id, kind, branch, position, type, params)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, workflowID, id, kind, branch, position, typ, params)
	}
	add(triggerID, kindTrigger, branchMain, 0, def.Trigger.Type, def.Trigger.Params)
	for i, r := range def.Reactions {
		add(r.ID, kindReaction, branchMain, i+1, r.Type, r.Params)
	}
	if c := def.Condition; c != nil {
		add(c.ID, kindCondition, branchMain, len(def.Reactions)+1, nil, conditionParams(c))
		for i, r := range c.Then {
			add(r.ID, kindReaction, branchThen, i, r.Type, r.Params)
		}
		for i, r := range c.Else {
			add(r.ID, kindReaction, branchElse, i, r.Type, r.Params)
		}
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("insert the nodes: %w", err)
	}
	return nil
}

// conditionParams is the comparison of c, as a condition row keeps it.
func conditionParams(c *Condition) map[string]any {
	params := map[string]any{"left": c.Left, "operator": c.Operator}
	if c.Right != nil {
		params["right"] = *c.Right
	}
	return params
}

// orNone returns reactions, or an empty list rather than nil.
func orNone(reactions []Reaction) []Reaction {
	if reactions == nil {
		return []Reaction{}
	}
	return reactions
}
