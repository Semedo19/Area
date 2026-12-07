// Worker : exécute les runs de la file selon l'ADR 0013.
//
// À chaque prise de la tâche, il reprend au premier nœud qui n'a pas réussi, avec la définition actuelle du
// workflow. Selon l'erreur classée par le connecteur :
//   - temporaire, avec encore des essais : run « retrying », l'erreur est rendue à River qui réessaiera ;
//   - définitive, ou temporaire au dernier essai : run « failed » (dead letter), nœuds suivants « skipped » ;
//   - jeton refusé : run « held » jusqu'à la reconnexion.
//
// Avant tout appel, un run repris dont le nœud en échec a été supprimé est arrêté sans rien exécuter (node_removed).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"area/spikes/node-failure/internal/connector"
	"area/spikes/node-failure/internal/db"
	"area/spikes/node-failure/internal/jobs"
	"area/spikes/node-failure/internal/runs"
)

type runWorker struct {
	river.WorkerDefaults[jobs.RunArgs]
	pool         *pgxpool.Pool
	connectorURL string
	callTimeout  time.Duration
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("base : %v", err)
	}
	defer pool.Close()

	w := &runWorker{
		pool:         pool,
		connectorURL: os.Getenv("CONNECTOR_URL"),
		callTimeout:  jobs.EnvDuration("CONNECTOR_TIMEOUT", 2*time.Second),
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, w)

	client, err := jobs.NewClient(ctx, pool, workers, jobs.EnvInt("WORKER_CONCURRENCY", 4))
	if err != nil {
		log.Fatalf("file : %v", err)
	}
	if err := client.Start(context.WithoutCancel(ctx)); err != nil {
		log.Fatalf("démarrage : %v", err)
	}
	log.Printf("worker prêt : %d essais par run, délai d'appel %s", jobs.MaxAttempts(), w.callTimeout)
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = client.Stop(stopCtx)
}

// Work exécute un run. Elle est appelée à chaque essai de la tâche.
func (w *runWorker) Work(ctx context.Context, job *river.Job[jobs.RunArgs]) error {
	runID := job.Args.RunID
	lastAttempt := job.Attempt >= job.MaxAttempts

	// Un run terminé, en attente ou ignoré n'est pas exécuté, même si une tâche traîne encore.
	tag, err := w.pool.Exec(ctx, `UPDATE runs SET status = 'running', updated_at = now()
		WHERE id = $1 AND status IN ('queued', 'retrying', 'running')`, runID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		log.Printf("run %d : rien à faire", runID)
		return nil
	}

	nodes, err := runs.Nodes(ctx, w.pool, runID)
	if err != nil {
		return err
	}
	outputs, err := runs.Succeeded(ctx, w.pool, runID)
	if err != nil {
		return err
	}
	if removed, ok, err := runs.RemovedFailedNode(ctx, w.pool, runID, nodes); err != nil {
		return err
	} else if ok {
		return w.abandonRemoved(ctx, runID, removed, nodes, outputs)
	}

	for i, n := range nodes {
		if _, done := outputs[n.ID]; done {
			continue // déjà réussi : jamais refait (ADR 0013, « Exécution et nouvel essai »)
		}
		input := substitute(n.Params, outputs)
		out, cerr := w.call(ctx, runID, n, input)
		if cerr == nil {
			if err := runs.SaveSuccess(ctx, w.pool, runID, n.ID, input, out); err != nil {
				return err
			}
			outputs[n.ID] = out
			continue
		}

		log.Printf("run %d, %s, essai %d/%d : %v", runID, n.ID, job.Attempt, job.MaxAttempts, cerr)
		switch {
		case cerr.NeedsReconnect():
			// « Jeton refusé en plein run » : pas de nouvel essai, le run attend la reconnexion.
			return w.finish(ctx, runID, n, input, cerr, nil, "held")
		case cerr.Retryable && !lastAttempt:
			// Erreur temporaire : River réessaiera la tâche, qui reprendra à ce nœud.
			if err := w.inTx(ctx, func(tx pgx.Tx) error {
				if err := runs.SaveFailure(ctx, tx, runID, n.ID, input, cerr); err != nil {
					return err
				}
				return runs.SetStatus(ctx, tx, runID, "retrying")
			}); err != nil {
				return err
			}
			return cerr
		default:
			// Erreur définitive ou budget épuisé : le run s'arrête là, en dead letter.
			return w.finish(ctx, runID, n, input, cerr, nodes[i+1:], "failed")
		}
	}
	log.Printf("run %d : réussi", runID)
	return runs.SetStatus(ctx, w.pool, runID, "succeeded")
}

// abandonRemoved arrête, sans rien exécuter, un run dont le nœud en échec a été supprimé pendant qu'il attendait une
// reconnexion (ADR 0013, « Jeton refusé en plein run ») : run « failed » (node_removed), nœuds restants « skipped ».
func (w *runWorker) abandonRemoved(ctx context.Context, runID int64, removed string, nodes []runs.Node,
	outputs map[string]map[string]string) error {
	var rest []runs.Node
	for _, n := range nodes {
		if _, done := outputs[n.ID]; !done {
			rest = append(rest, n)
		}
	}
	if err := w.inTx(ctx, func(tx pgx.Tx) error {
		if err := runs.MarkRemoved(ctx, tx, runID, removed); err != nil {
			return err
		}
		if err := runs.Skip(ctx, tx, runID, rest); err != nil {
			return err
		}
		return runs.SetStatus(ctx, tx, runID, "failed")
	}); err != nil {
		return err
	}
	log.Printf("run %d : nœud en échec %s supprimé, run arrêté", runID, removed)
	return river.JobCancel(fmt.Errorf("run %d : %s", runID, connector.CodeNodeRemoved))
}

// finish arrête le run sur le nœud n, puis termine la tâche sans nouvel essai (river.JobCancel).
func (w *runWorker) finish(ctx context.Context, runID int64, n runs.Node, input map[string]string,
	cerr *connector.Error, rest []runs.Node, status string) error {
	if err := w.inTx(ctx, func(tx pgx.Tx) error {
		if err := runs.SaveFailure(ctx, tx, runID, n.ID, input, cerr); err != nil {
			return err
		}
		if err := runs.Skip(ctx, tx, runID, rest); err != nil {
			return err
		}
		return runs.SetStatus(ctx, tx, runID, status)
	}); err != nil {
		return err
	}
	return river.JobCancel(cerr)
}

// call appelle le connecteur, avec un délai maximal (ADR 0005). Quand le connecteur ne répond pas, c'est le worker
// qui classe l'erreur : délai dépassé ou connecteur injoignable, tous deux temporaires (ADR 0013, « Classement des erreurs »).
func (w *runWorker) call(ctx context.Context, runID int64, n runs.Node, input map[string]string) (map[string]string, *connector.Error) {
	result, cerr := "ok", (*connector.Error)(nil)
	defer func() {
		if cerr != nil {
			result = cerr.Code
		}
		_, _ = w.pool.Exec(context.WithoutCancel(ctx),
			`INSERT INTO attempts (run_id, node_id, result) VALUES ($1, $2, $3)`, runID, n.ID, result)
	}()

	body, _ := json.Marshal(connector.Request{RunID: runID, NodeID: n.ID, SubscriptionID: n.SubscriptionID, Params: input})
	callCtx, cancel := context.WithTimeout(ctx, w.callTimeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(callCtx, http.MethodPost, w.connectorURL+"/execute", bytes.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			cerr = &connector.Error{Code: connector.CodeTimeout, Retryable: true, Message: "pas de réponse dans le délai"}
		} else {
			cerr = &connector.Error{Code: connector.CodeUnreachable, Retryable: true, Message: "connecteur injoignable"}
		}
		return nil, cerr
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		cerr = &connector.Error{}
		if err := json.NewDecoder(resp.Body).Decode(cerr); err != nil {
			cerr = &connector.Error{Code: "invalid_response", Message: fmt.Sprintf("statut %d illisible", resp.StatusCode)}
		}
		return nil, cerr
	}
	var r connector.Response
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		cerr = &connector.Error{Code: "invalid_response", Message: "réponse illisible"}
		return nil, cerr
	}
	return r.Output, nil
}

func (w *runWorker) inTx(ctx context.Context, f func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, w.pool, f)
}

// substitute remplace {{ node.key }} par la valeur publiée, sans rien évaluer. Une valeur manquante devient une
// chaîne vide, comme dans un paramètre texte (ADR 0009).
var keyPath = regexp.MustCompile(`\{\{\s*(\w+)\.(\w+)\s*\}\}`)

func substitute(params map[string]string, outputs map[string]map[string]string) map[string]string {
	res := make(map[string]string, len(params))
	for k, v := range params {
		res[k] = keyPath.ReplaceAllStringFunc(v, func(m string) string {
			p := keyPath.FindStringSubmatch(m)
			return outputs[p[1]][p[2]]
		})
	}
	return res
}
