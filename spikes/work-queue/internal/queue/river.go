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
	})
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return err
	}
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		return err
	}
	return context.Canceled
}

func (rq *riverQueue) Close() error {
	return nil
}
