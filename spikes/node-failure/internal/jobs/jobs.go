// Package jobs regroupe ce qui touche à River : la tâche « exécuter un run », la politique de nouvel essai, lue
// dans l'environnement (ADR 0013 : budget par run, délais croissants, valeurs en configuration), et la mise en file.
package jobs

import (
	"context"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"
)

// RunArgs est la tâche River : elle ne porte que l'identifiant du run (ADR 0010).
type RunArgs struct {
	RunID int64 `json:"run_id"`
}

func (RunArgs) Kind() string { return "run" }

// MaxAttempts est le budget d'essais d'un run, compté par River sur la tâche (ADR 0013, « Exécution et nouvel essai »).
func MaxAttempts() int { return envInt("RETRY_MAX_ATTEMPTS", 4) }

// RetryPolicy calcule le délai avant l'essai suivant : base, 2 × base, 4 × base…
type RetryPolicy struct{ Base time.Duration }

func (p RetryPolicy) NextRetry(job *rivertype.JobRow) time.Time {
	// job.Attempt vaut 1 après le premier essai.
	return time.Now().Add(p.Base << (job.Attempt - 1))
}

// NewClient migre les tables de River puis ouvre un client. Sans workers, le client sert seulement à insérer.
func NewClient(ctx context.Context, pool *pgxpool.Pool, workers *river.Workers, concurrency int) (*river.Client[pgx.Tx], error) {
	driver := riverpgxv5.New(pool)
	migrator, err := rivermigrate.New(driver, nil)
	if err != nil {
		return nil, err
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return nil, err
	}
	config := &river.Config{
		MaxAttempts: MaxAttempts(),
		RetryPolicy: RetryPolicy{Base: envDuration("RETRY_BASE_DELAY", time.Second)},
	}
	if workers != nil {
		config.Workers = workers
		config.Queues = map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: concurrency}}
		// Un run qui dépasse JobTimeout est annulé. Une tâche « en cours » depuis plus de RescueStuckJobsAfter est
		// jugée abandonnée (worker tué) ; River vérifie toutes les 30 s.
		config.JobTimeout = 15 * time.Second
		config.RescueStuckJobsAfter = 20 * time.Second
	}
	return river.NewClient(driver, config)
}

// Enqueue crée la tâche du run dans la transaction tx et rend son identifiant, à enregistrer sur le run.
func Enqueue(ctx context.Context, client *river.Client[pgx.Tx], tx pgx.Tx, runID int64) (int64, error) {
	res, err := client.InsertTx(ctx, tx, RunArgs{RunID: runID}, nil)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `UPDATE runs SET job_id = $2 WHERE id = $1`, runID, res.Job.ID)
	return res.Job.ID, err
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

// EnvDuration est exporté pour le worker (délai d'appel au connecteur).
func EnvDuration(key string, def time.Duration) time.Duration { return envDuration(key, def) }

// EnvInt est exporté pour le worker (capacité).
func EnvInt(key string, def int) int { return envInt(key, def) }
