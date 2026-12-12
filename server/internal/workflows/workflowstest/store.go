// Package workflowstest provides an in-memory workflows.Store for the tests
// of the packages that use the workflows.
package workflowstest

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"area/server/internal/workflows"
)

// Store keeps the workflows in memory, with the rules of the queries of
// workflows.PostgresStore.
type Store struct {
	mu        sync.Mutex
	workflows map[uuid.UUID]*stored
	// running holds the workflows that have a run not over yet.
	running map[uuid.UUID]bool
	// subscriptions holds the state of each Subscription, by user and service.
	subscriptions map[uuid.UUID]map[string]string
	now           func() time.Time
}

type stored struct {
	userID uuid.UUID
	w      workflows.Workflow
}

var _ workflows.Store = (*Store)(nil)

// NewStore returns an empty Store.
func NewStore() *Store {
	start := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	tick := 0
	return &Store{
		workflows: map[uuid.UUID]*stored{}, running: map[uuid.UUID]bool{},
		subscriptions: map[uuid.UUID]map[string]string{},
		// Every write gets a later date, as transactions do.
		now: func() time.Time { tick++; return start.Add(time.Duration(tick) * time.Second) },
	}
}

// SetRunning records whether a workflow has a run not over yet.
func (s *Store) SetRunning(id uuid.UUID, running bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running[id] = running
}

// SetSubscription records a Subscription of userID to service, in state
// active or needs_reconnect, as the connectors would.
func (s *Store) SetSubscription(userID uuid.UUID, service, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscriptions[userID] == nil {
		s.subscriptions[userID] = map[string]string{}
	}
	s.subscriptions[userID][service] = state
}

func (s *Store) Create(_ context.Context, userID uuid.UUID, def workflows.Definition, nextNodeSeq int) (workflows.Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	w := workflows.Workflow{
		ID: uuid.New(), Version: 1, PausePolicy: workflows.PausePolicyProcess, NextNodeSeq: nextNodeSeq,
		Definition: def, CreatedAt: now, UpdatedAt: now,
	}
	s.workflows[w.ID] = &stored{userID: userID, w: w}
	return s.read(w.ID), nil
}

func (s *Store) Get(_ context.Context, userID, id uuid.UUID) (workflows.Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.find(userID, id); err != nil {
		return workflows.Workflow{}, err
	}
	return s.read(id), nil
}

func (s *Store) List(_ context.Context, userID uuid.UUID) ([]workflows.Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []workflows.Workflow
	for id, kept := range s.workflows {
		if kept.userID == userID {
			list = append(list, s.read(id))
		}
	}
	slices.SortFunc(list, func(a, b workflows.Workflow) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(b.ID.String(), a.ID.String())
	})
	return list, nil
}

func (s *Store) Update(_ context.Context, userID, id uuid.UUID, version int, def workflows.Definition, nextNodeSeq int) (workflows.Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, err := s.lockForChange(userID, id)
	if err != nil {
		return workflows.Workflow{}, err
	}
	if kept.w.Version != version {
		return workflows.Workflow{}, workflows.ErrModified
	}
	kept.w.Definition = def
	kept.w.Version++
	kept.w.NextNodeSeq = max(kept.w.NextNodeSeq, nextNodeSeq)
	kept.w.UpdatedAt = s.now()
	return s.read(id), nil
}

func (s *Store) Delete(_ context.Context, userID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.lockForChange(userID, id); err != nil {
		return err
	}
	delete(s.workflows, id)
	return nil
}

func (s *Store) Activate(_ context.Context, userID, id uuid.UUID, version int) (workflows.Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, err := s.find(userID, id)
	if err != nil {
		return workflows.Workflow{}, err
	}
	if !kept.w.Active && kept.w.Version != version {
		return workflows.Workflow{}, workflows.ErrModified
	}
	kept.w.Active = true
	return s.read(id), nil
}

func (s *Store) Deactivate(_ context.Context, userID, id uuid.UUID) (workflows.Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, err := s.find(userID, id)
	if err != nil {
		return workflows.Workflow{}, err
	}
	kept.w.Active = false
	return s.read(id), nil
}

func (s *Store) SetPausePolicy(_ context.Context, userID, id uuid.UUID, policy workflows.PausePolicy) (workflows.Workflow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept, err := s.find(userID, id)
	if err != nil {
		return workflows.Workflow{}, err
	}
	kept.w.PausePolicy = policy
	return s.read(id), nil
}

func (s *Store) LinkedServices(_ context.Context, userID uuid.UUID) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var services []string
	for service := range s.subscriptions[userID] {
		services = append(services, service)
	}
	slices.Sort(services)
	return services, nil
}

// find returns a workflow of userID.
func (s *Store) find(userID, id uuid.UUID) (*stored, error) {
	kept, ok := s.workflows[id]
	if !ok || kept.userID != userID {
		return nil, workflows.ErrNotFound
	}
	return kept, nil
}

// lockForChange returns a workflow of userID that may change: inactive, and
// without a run not over yet.
func (s *Store) lockForChange(userID, id uuid.UUID) (*stored, error) {
	kept, err := s.find(userID, id)
	switch {
	case err != nil:
		return nil, err
	case kept.w.Active:
		return nil, workflows.ErrActive
	case s.running[id]:
		return nil, workflows.ErrRunning
	}
	return kept, nil
}

// read returns a copy of a workflow, paused while a Subscription of its owner
// for a service of its nodes is to reconnect.
func (s *Store) read(id uuid.UUID) workflows.Workflow {
	kept := s.workflows[id]
	w := kept.w
	w.Paused = false
	for service, state := range s.subscriptions[kept.userID] {
		if state == "needs_reconnect" && usesService(w.Definition, service) {
			w.Paused = true
		}
	}
	return w
}

func usesService(def workflows.Definition, service string) bool {
	types := []string{def.Trigger.Type}
	for _, r := range def.Reactions {
		types = append(types, r.Type)
	}
	if c := def.Condition; c != nil {
		for _, r := range slices.Concat(c.Then, c.Else) {
			types = append(types, r.Type)
		}
	}
	return slices.ContainsFunc(types, func(t string) bool { return strings.HasPrefix(t, service+".") })
}
