package queue

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// Délais de River réglés pour le PoC (voir POC.md, étape 5) :
//   - jobTimeout : un run qui dépasse cette durée est annulé et compté comme un échec ;
//   - rescueAfter : une tâche « en cours » depuis plus longtemps est jugée abandonnée (worker tué) et remise en
//     file. River vérifie toutes les 30 s : la reprise arrive entre rescueAfter et rescueAfter + 30 s.
//
// Par défaut, River attend 1 h avant de reprendre une tâche abandonnée. Il impose rescueAfter >= jobTimeout.
const (
	jobTimeout  = 10 * time.Second
	rescueAfter = 15 * time.Second
)

type riverQueue struct {
	client *river.Client[pgx.Tx]
	pool   *pgxpool.Pool
}

type runArgs struct {
	RunID int64 `json:"run_id"`
}

func (runArgs) Kind() string { return "run" }

func openRiver(ctx context.Context, pool *pgxpool.Pool) (Queue, error) {
	driver := riverpgxv5.New(pool)
	migrator, err := rivermigrate.New(driver, nil)

	if err != nil {
		return nil, err
	}
	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	if err != nil {
		return nil, err
	}
	client, err := river.NewClient(driver, &river.Config{})
	if err != nil {
		return nil, err
	}
	rQueue := &riverQueue{client: client, pool: pool}
	return rQueue, nil
}

func (rq *riverQueue) Enqueue(ctx context.Context, tx pgx.Tx, runID int64) error {
	_, err := rq.client.InsertTx(ctx, tx, runArgs{RunID: runID}, nil)
	return err
}

func (rq *riverQueue) Consume(ctx context.Context, concurrency int, handle Handler) error {
	workers := river.NewWorkers()
	river.AddWorker(workers, river.WorkFunc(func(ctx context.Context, job *river.Job[runArgs]) error {
		return handle(ctx, job.Args.RunID)
	}))
	client, err := river.NewClient(riverpgxv5.New(rq.pool), &river.Config{
		Workers: workers,
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: concurrency},
		},
		JobTimeout:           jobTimeout,
		RescueStuckJobsAfter: rescueAfter,
	})
	if err != nil {
		return err
	}
	// WithoutCancel : le SIGTERM réveille seulement l'attente ci-dessous, sans couper les runs en cours.
	if err := client.Start(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	<-ctx.Done()
	// Arrêt propre : plus de nouvelles tâches, et 8 s au plus pour finir celles en cours
	// (docker compose stop envoie SIGKILL au bout de 10 s).
	stopCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		return err
	}
	return ctx.Err()
}

func (rq *riverQueue) Close() error {
	return nil
}
