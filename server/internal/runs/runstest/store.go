// Package runstest provides an in-memory runs.Store for the tests of the
// packages that read the runs.
package runstest

import (
	"bytes"
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"

	"area/server/internal/runs"
)

// Store keeps runs in memory, with the rules of the queries of
// runs.PostgresStore.
type Store struct {
	mu   sync.Mutex
	runs []owned
	// Err, when set, is returned by every read.
	Err error
}

type owned struct {
	userID uuid.UUID
	run    runs.Run
}

var _ runs.Store = (*Store)(nil)

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{}
}

// Add records a run of a workflow of userID, as the scheduler and the worker
// would.
func (s *Store) Add(userID uuid.UUID, run runs.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append(s.runs, owned{userID: userID, run: run})
}

func (s *Store) List(_ context.Context, userID uuid.UUID, filter runs.Filter, after *runs.Position, n int) ([]runs.Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	var list []runs.Summary
	for _, o := range s.runs {
		r := o.run.Summary
		if o.userID != userID ||
			(filter.WorkflowID != nil && r.WorkflowID != *filter.WorkflowID) ||
			(filter.Status != nil && r.Status != *filter.Status) ||
			(after != nil && !before(r, *after)) {
			continue
		}
		list = append(list, r)
	}
	slices.SortFunc(list, func(a, b runs.Summary) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return bytes.Compare(b.ID[:], a.ID[:])
	})
	return list[:min(n, len(list))], nil
}

// before tells whether r comes after p in the history, which lists the runs
// by created_at, then id, both descending. PostgreSQL compares uuid as bytes.
func before(r runs.Summary, p runs.Position) bool {
	if !r.CreatedAt.Equal(p.CreatedAt) {
		return r.CreatedAt.Before(p.CreatedAt)
	}
	return bytes.Compare(r.ID[:], p.ID[:]) < 0
}

func (s *Store) Get(_ context.Context, userID, id uuid.UUID) (runs.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return runs.Run{}, s.Err
	}
	for _, o := range s.runs {
		if o.userID == userID && o.run.ID == id {
			return o.run, nil
		}
	}
	return runs.Run{}, runs.ErrNotFound
}
