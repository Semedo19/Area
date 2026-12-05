// Faux worker : exécute les runs de la file.
//
// Un run ne fait qu'attendre WORK_DURATION, mais laisse deux traces en base pour les mesures :
//   - started_count, incrémenté au début : combien de fois le run a été pris ;
//   - executions, incrémenté à la fin : combien de fois il est allé au bout.
//
// executions = 0 : run perdu ; executions > 1 : run exécuté deux fois ; started_count > 1 : run repris.
// L'incrément n'est volontairement pas idempotent : c'est lui qui rend les doublons visibles.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"area/spikes/work-queue/internal/db"
	"area/spikes/work-queue/internal/queue"
)

func main() {
	concurrency := envInt("WORKER_CONCURRENCY", 4)
	duration := envDuration("WORK_DURATION", 2*time.Second)

	// SIGTERM (docker compose stop) annule ctx : arrêt propre. SIGKILL (docker compose kill) coupe net.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	log.Printf("worker prêt : %d runs en parallèle, %s par run", concurrency, duration)

	err = q.Consume(ctx, concurrency, func(ctx context.Context, runID int64) error {
		if _, err := pool.Exec(ctx,
			`UPDATE runs SET started_count = started_count + 1 WHERE id = $1`, runID); err != nil {
			return err
		}
		log.Printf("run %d : début", runID)

		select {
		case <-time.After(duration):
		case <-ctx.Done():
			return ctx.Err()
		}

		if _, err := pool.Exec(ctx,
			`UPDATE runs SET executions = executions + 1, finished_at = now() WHERE id = $1`, runID); err != nil {
			return err
		}
		log.Printf("run %d : fin", runID)
		return nil
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("consommation : %v", err)
	}
	log.Print("worker arrêté")
}

func envInt(key string, def int) int {
	v, err := strconv.Atoi(os.Getenv(key))
	if err != nil || v < 1 {
		return def
	}
	return v
}

func envDuration(key string, def time.Duration) time.Duration {
	v, err := time.ParseDuration(os.Getenv(key))
	if err != nil || v <= 0 {
		return def
	}
	return v
}
