// Outil du scénario : il joue ce que feraient le planificateur et l'API.
//
//	cli enqueue <workflow>  crée un run et sa tâche dans la même transaction (planificateur, ADR 0010)
//	cli replay <run>        rejoue un run de la dead letter, ou dit pourquoi c'est refusé (API, ADR 0013, « Rejeu »)
//	cli reconnect           reconnecte les Subscriptions et applique le réglage de la pause aux runs en attente
//	cli sweep               passe en dead letter les runs dont la tâche River a disparu
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"area/spikes/node-failure/internal/connector"
	"area/spikes/node-failure/internal/db"
	"area/spikes/node-failure/internal/jobs"
	"area/spikes/node-failure/internal/runs"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage : cli enqueue <workflow> | replay <run> | reconnect | sweep")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("base : %v", err)
	}
	defer pool.Close()
	client, err := jobs.NewClient(ctx, pool, nil, 0)
	if err != nil {
		log.Fatalf("file : %v", err)
	}

	tx := func(f func(pgx.Tx) error) {
		if err := pgx.BeginFunc(ctx, pool, f); err != nil {
			log.Fatal(err)
		}
	}
	switch os.Args[1] {
	case "enqueue":
		tx(func(tx pgx.Tx) error { return enqueue(ctx, client, tx, arg(2)) })
	case "replay":
		tx(func(tx pgx.Tx) error { return replay(ctx, client, tx, arg(2)) })
	case "reconnect":
		tx(func(tx pgx.Tx) error { return reconnect(ctx, client, tx) })
	case "sweep":
		tx(func(tx pgx.Tx) error { return sweep(ctx, tx) })
	default:
		log.Fatalf("commande inconnue : %s", os.Args[1])
	}
}

func enqueue(ctx context.Context, client *river.Client[pgx.Tx], tx pgx.Tx, workflowID int64) error {
	var runID int64
	if err := tx.QueryRow(ctx, `INSERT INTO runs (workflow_id, status) VALUES ($1, 'queued') RETURNING id`,
		workflowID).Scan(&runID); err != nil {
		return err
	}
	if _, err := jobs.Enqueue(ctx, client, tx, runID); err != nil {
		return err
	}
	fmt.Println(runID)
	return nil
}

// replay applique les règles du rejeu de l'ADR 0013. Le rejeu reprend au nœud en échec, avec la définition
// actuelle : c'est le worker qui s'en charge, comme pour un nouvel essai.
func replay(ctx context.Context, client *river.Client[pgx.Tx], tx pgx.Tx, runID int64) error {
	var status string
	var active, paused, failedNodeExists bool
	if err := tx.QueryRow(ctx, `
		SELECT r.status, w.active,
			EXISTS (SELECT 1 FROM nodes n JOIN subscriptions s ON s.id = n.subscription_id
				WHERE n.workflow_id = w.id AND s.state = 'to_reconnect'),
			EXISTS (SELECT 1 FROM steps st JOIN nodes n ON n.workflow_id = w.id AND n.id = st.node_id
				WHERE st.run_id = r.id AND st.status = 'failed')
		FROM runs r JOIN workflows w ON w.id = r.workflow_id
		WHERE r.id = $1 FOR UPDATE OF r`, runID).Scan(&status, &active, &paused, &failedNodeExists); err != nil {
		return err
	}
	refuse := ""
	switch {
	case status != "failed":
		refuse = "le run n'est pas en dead letter (" + status + ")"
	case !active:
		refuse = "workflow désactivé"
	case paused:
		refuse = "workflow en pause"
	case !failedNodeExists:
		refuse = "le nœud en échec n'existe plus dans le workflow"
	}
	if refuse != "" {
		fmt.Println("rejeu refusé : " + refuse)
		return nil
	}
	if err := runs.SetStatus(ctx, tx, runID, "queued"); err != nil {
		return err
	}
	if _, err := jobs.Enqueue(ctx, client, tx, runID); err != nil {
		return err
	}
	fmt.Println("rejeu accepté")
	return nil
}

// reconnect : la Subscription redevient active (ADR 0008), puis les runs en attente des workflows qui ne sont plus
// en pause suivent leur réglage (ADR 0010) : « process » reçoit une tâche, « ignore » est ignoré. Le run en attente
// d'un workflow désactivé au moment de la reconnexion est ignoré, quel que soit le réglage (ADR 0013, « Jeton refusé en plein
// run ») : un workflow désactivé ne fait plus rien.
func reconnect(ctx context.Context, client *river.Client[pgx.Tx], tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `UPDATE subscriptions SET state = 'active', provider_revoked = false,
		reconnected_at = now() WHERE state = 'to_reconnect' OR provider_revoked`); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		SELECT r.id, w.paused_items, w.active FROM runs r JOIN workflows w ON w.id = r.workflow_id
		WHERE r.status = 'held' ORDER BY r.id`)
	if err != nil {
		return err
	}
	type held struct { // champs exportés : pgx ne remplit que ceux-là
		ID     int64
		Policy string
		Active bool
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[held])
	if err != nil {
		return err
	}
	for _, h := range list {
		decision := h.Policy
		if !h.Active {
			decision = "ignore (workflow désactivé)"
		}
		if decision != "process" {
			err = runs.SetStatus(ctx, tx, h.ID, "ignored")
		} else if err = runs.SetStatus(ctx, tx, h.ID, "queued"); err == nil {
			_, err = jobs.Enqueue(ctx, client, tx, h.ID)
		}
		if err != nil {
			return err
		}
		fmt.Printf("run %d : %s\n", h.ID, decision)
	}
	return nil
}

// sweep rattrape un run dont la tâche River n'existe plus ou est terminée alors que le run ne l'est pas : par
// exemple un worker tué pendant le dernier essai, que River abandonne sans rappeler le worker. Le run passe en
// dead letter sur le premier nœud qui n'a pas réussi, et peut ensuite être rejoué.
func sweep(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `
		SELECT r.id FROM runs r LEFT JOIN river_job j ON j.id = r.job_id
		WHERE r.status IN ('queued', 'running', 'retrying')
		  AND (j.id IS NULL OR j.state IN ('discarded', 'cancelled', 'completed'))`)
	if err != nil {
		return err
	}
	lost, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, runID := range lost {
		nodes, err := runs.Nodes(ctx, tx, runID)
		if err != nil {
			return err
		}
		done, err := runs.Succeeded(ctx, tx, runID)
		if err != nil {
			return err
		}
		for i, n := range nodes {
			if _, ok := done[n.ID]; ok {
				continue
			}
			e := &connector.Error{Code: connector.CodeWorkerLost, Message: "tâche abandonnée par River"}
			if err := runs.SaveFailure(ctx, tx, runID, n.ID, nil, e); err != nil {
				return err
			}
			if err := runs.Skip(ctx, tx, runID, nodes[i+1:]); err != nil {
				return err
			}
			break
		}
		if err := runs.SetStatus(ctx, tx, runID, "failed"); err != nil {
			return err
		}
		fmt.Printf("run %d : tâche perdue, passé en dead letter\n", runID)
	}
	return nil
}

func arg(i int) int64 {
	if len(os.Args) <= i {
		log.Fatal("identifiant manquant")
	}
	v, err := strconv.ParseInt(os.Args[i], 10, 64)
	if err != nil {
		log.Fatalf("identifiant invalide : %q", os.Args[i])
	}
	return v
}
