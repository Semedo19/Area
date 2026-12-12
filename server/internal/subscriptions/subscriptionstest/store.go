// Package subscriptionstest provides an in-memory subscriptions.Store for the
// tests of the packages that use the link flow.
package subscriptionstest

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"area/server/internal/subscriptions"
)

// Store keeps the states and the subscriptions in memory, with the rules of
// the queries of subscriptions.PostgresStore.
type Store struct {
	mu            sync.Mutex
	states        map[subscriptions.StateHash]subscriptions.State
	subscriptions map[uuid.UUID][]subscriptions.Subscription
}

var _ subscriptions.Store = (*Store)(nil)

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{
		states:        map[subscriptions.StateHash]subscriptions.State{},
		subscriptions: map[uuid.UUID][]subscriptions.Subscription{},
	}
}

// AddSubscription records a subscription of userID, as the connectors would.
func (s *Store) AddSubscription(userID uuid.UUID, subscription subscriptions.Subscription) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subscriptions[userID] = append(s.subscriptions[userID], subscription)
}

// States returns how many states are kept.
func (s *Store) States() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.states)
}

func (s *Store) SaveState(_ context.Context, hash subscriptions.StateHash, state subscriptions.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for other, kept := range s.states {
		if kept.UserID == state.UserID && !kept.ExpiresAt.After(now) {
			delete(s.states, other)
		}
	}
	s.states[hash] = state
	return nil
}

func (s *Store) StateClient(_ context.Context, hash subscriptions.StateHash, service string, now time.Time) (subscriptions.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.states[hash]
	if !ok || state.Service != service || !state.ExpiresAt.After(now) {
		return "", subscriptions.ErrInvalidState
	}
	return state.Client, nil
}

func (s *Store) ConsumeState(_ context.Context, hash subscriptions.StateHash, userID uuid.UUID, service string, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.states[hash]
	if !ok || state.UserID != userID || state.Service != service || !state.ExpiresAt.After(now) {
		return "", subscriptions.ErrInvalidState
	}
	delete(s.states, hash)
	return state.Verifier, nil
}

func (s *Store) List(_ context.Context, userID uuid.UUID) ([]subscriptions.Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := slices.Clone(s.subscriptions[userID])
	slices.SortFunc(list, func(a, b subscriptions.Subscription) int { return strings.Compare(a.Service, b.Service) })
	return list, nil
}
