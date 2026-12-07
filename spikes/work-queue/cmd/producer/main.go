// Faux producteur : crée N runs (1 par défaut, sinon le premier argument) et les met en file.
// Chaque run est inséré et mis en file dans sa propre transaction, comme le ferait le planificateur.
package main

import (
	"context"
	"log"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"area/spikes/work-queue/internal/db"
	"area/spikes/work-queue/internal/queue"
)

func main() {
	n := 1
	if len(os.Args) > 1 {
		v, err := strconv.Atoi(os.Args[1])
		if err != nil || v < 1 {
			log.Fatalf("nombre de runs invalide : %q", os.Args[1])
		}
		n = v
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx)
	if err != nil {
		log.Fatalf("base : %v", err)
	}
	defer pool.Close()

	q, err := queue.Open(ctx, pool)
	if err != nil {
		log.Fatalf("file : %v", err)
	}
	defer q.Close()

	for i := 0; i < n; i++ {
		if err := enqueueRun(ctx, pool, q); err != nil {
			log.Fatalf("run %d/%d : %v", i+1, n, err)
		}
	}
	log.Printf("%d runs mis en file", n)
}

// enqueueRun insère un run puis le met en file, dans la même transaction.
func enqueueRun(ctx context.Context, pool *pgxpool.Pool, q queue.Queue) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // sans effet une fois la transaction validée

	var runID int64
	if err := tx.QueryRow(ctx, `INSERT INTO runs DEFAULT VALUES RETURNING id`).Scan(&runID); err != nil {
		return err
	}
	if err := q.Enqueue(ctx, tx, runID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
