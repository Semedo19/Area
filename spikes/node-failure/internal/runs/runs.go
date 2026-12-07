// Package runs lit et écrit un run et ses étapes. Le worker et l'outil cmd/cli s'en servent tous les deux.
package runs

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"area/spikes/node-failure/internal/connector"
)

// DB est ce qu'offrent à la fois un pool et une transaction pgx.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Node est une réaction de la définition actuelle du workflow.
type Node struct {
	ID             string
	SubscriptionID int
	Params         map[string]string
}

// Nodes rend les nœuds du workflow du run, dans l'ordre : toujours la définition actuelle (ADR 0013, rejeu).
func Nodes(ctx context.Context, db DB, runID int64) ([]Node, error) {
	rows, err := db.Query(ctx, `
		SELECT n.id, n.subscription_id, n.params
		FROM runs r JOIN nodes n ON n.workflow_id = r.workflow_id
		WHERE r.id = $1 ORDER BY n.position`, runID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Node, error) {
		var n Node
		err := row.Scan(&n.ID, &n.SubscriptionID, &n.Params)
		return n, err
	})
}

// Succeeded rend les clés publiées par chaque nœud déjà réussi du run : ces nœuds ne sont pas rejoués.
func Succeeded(ctx context.Context, db DB, runID int64) (map[string]map[string]string, error) {
	rows, err := db.Query(ctx,
		`SELECT node_id, output FROM steps WHERE run_id = $1 AND status = 'succeeded'`, runID)
	if err != nil {
		return nil, err
	}
	done := map[string]map[string]string{}
	var id string
	var out map[string]string
	_, err = pgx.ForEachRow(rows, []any{&id, &out}, func() error {
		done[id] = out
		return nil
	})
	return done, err
}

// SaveSuccess enregistre le résultat d'un nœud dès sa réussite, dans sa propre écriture (ADR 0013, « Exécution et nouvel essai »).
func SaveSuccess(ctx context.Context, db DB, runID int64, nodeID string, input, output map[string]string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO steps (run_id, node_id, status, attempts, input, output)
		VALUES ($1, $2, 'succeeded', 1, $3, $4)
		ON CONFLICT (run_id, node_id) DO UPDATE SET status = 'succeeded', attempts = steps.attempts + 1,
			input = $3, output = $4, error_code = NULL, error_message = NULL`,
		runID, nodeID, jsonOf(input), jsonOf(output))
	return err
}

// SaveFailure enregistre l'échec d'un nœud : code, message et nombre d'essais.
func SaveFailure(ctx context.Context, db DB, runID int64, nodeID string, input map[string]string, e *connector.Error) error {
	_, err := db.Exec(ctx, `
		INSERT INTO steps (run_id, node_id, status, attempts, input, error_code, error_message)
		VALUES ($1, $2, 'failed', 1, $3, $4, $5)
		ON CONFLICT (run_id, node_id) DO UPDATE SET status = 'failed', attempts = steps.attempts + 1,
			input = $3, output = NULL, error_code = $4, error_message = $5`,
		runID, nodeID, jsonOf(input), e.Code, e.Message)
	return err
}

// RemovedFailedNode rend le nœud en échec du run quand il n'est plus dans la définition actuelle du workflow :
// supprimé pendant que le run attendait une reconnexion (ADR 0013, « Jeton refusé en plein run »).
func RemovedFailedNode(ctx context.Context, db DB, runID int64, nodes []Node) (string, bool, error) {
	ids := make([]string, len(nodes))
	for i, n := range nodes {
		ids[i] = n.ID
	}
	var id string
	err := db.QueryRow(ctx, `
		SELECT node_id FROM steps
		WHERE run_id = $1 AND status = 'failed' AND NOT (node_id = ANY($2))
		LIMIT 1`, runID, ids).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// MarkRemoved remplace l'erreur du nœud supprimé par node_removed, en gardant l'erreur d'origine dans le message.
// Ce n'est pas un essai de plus : le nombre d'essais ne change pas.
func MarkRemoved(ctx context.Context, db DB, runID int64, nodeID string) error {
	_, err := db.Exec(ctx, `
		UPDATE steps SET error_message = 'nœud supprimé pendant l''attente (erreur d''origine : '
			|| coalesce(error_code, '?') || ')', error_code = $3
		WHERE run_id = $1 AND node_id = $2`, runID, nodeID, connector.CodeNodeRemoved)
	return err
}

// Skip marque les nœuds qui suivent un échec : jamais exécutés (ADR 0013, « Exécution et nouvel essai »).
func Skip(ctx context.Context, db DB, runID int64, rest []Node) error {
	for _, n := range rest {
		if _, err := db.Exec(ctx, `
			INSERT INTO steps (run_id, node_id, status) VALUES ($1, $2, 'skipped')
			ON CONFLICT (run_id, node_id) DO UPDATE SET status = 'skipped', output = NULL`,
			runID, n.ID); err != nil {
			return err
		}
	}
	return nil
}

// SetStatus change le statut du run.
func SetStatus(ctx context.Context, db DB, runID int64, status string) error {
	_, err := db.Exec(ctx, `UPDATE runs SET status = $2, updated_at = now() WHERE id = $1`, runID, status)
	return err
}

func jsonOf(m map[string]string) []byte {
	if m == nil {
		return nil
	}
	b, _ := json.Marshal(m)
	return b
}
