// Package queue définit ce que le producteur et le worker attendent d'une file de travail.
// Ils ne connaissent que cette interface : l'implémentation, River, est dans river.go.
package queue

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Handler exécute un run. Une erreur renvoyée signale un échec : la file décide alors de le reprendre ou non.
type Handler func(ctx context.Context, runID int64) error

// Queue est la file de travail entre le producteur (futur planificateur) et le worker.
type Queue interface {
	// Enqueue met le run runID en file. tx est la transaction qui vient d'insérer le run et qui n'est pas encore
	// validée : le run et sa tâche sont validés ensemble, ou pas du tout.
	Enqueue(ctx context.Context, tx pgx.Tx, runID int64) error

	// Consume appelle handle pour chaque run en file, au plus concurrency à la fois.
	// Elle ne rend la main qu'à l'annulation de ctx (arrêt du worker) ou sur une erreur de la file.
	Consume(ctx context.Context, concurrency int, handle Handler) error

	// Close libère les connexions.
	Close() error
}

// Open ouvre la file, stockée dans PostgreSQL avec River.
func Open(ctx context.Context, pool *pgxpool.Pool) (Queue, error) {
	return openRiver(ctx, pool)
}
