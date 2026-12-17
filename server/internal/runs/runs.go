// Package runs reads, in the API, the history of the runs of the users
// (ADR 0013): the runs of their workflows, the latest first and page by page,
// and each run with its steps. The scheduler creates the runs and the worker
// writes them (#48): this package only reads.
package runs

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Summary is a run without its steps, as the history lists it.
type Summary struct {
	ID         uuid.UUID
	WorkflowID uuid.UUID
	// WorkflowName is the name of the workflow now, not when it ran.
	WorkflowName string
	// Status is a RunStatus of the contract.
	Status    string
	CreatedAt time.Time
	// FinishedAt is nil until the run is succeeded, failed or ignored.
	FinishedAt *time.Time
}

// Run is a run with the data of its trigger and its steps, in the order of
// execution. The branch that the condition did not take has no step.
type Run struct {
	Summary
	TriggerType    string
	TriggerOutputs map[string]any
	Steps          []Step
}

// Step is the result of a reaction or of the condition in a run: the
// contract's RunStep.
type Step struct {
	NodeID string
	// Kind is reaction or condition.
	Kind string
	// NodeType is the REAction that ran; nil for the condition.
	NodeType *string
	// Status is a StepStatus of the contract.
	Status     string
	Attempts   int
	StartedAt  *time.Time // nil for a skipped step
	FinishedAt *time.Time // nil for a skipped step
	// Outputs are the keys a reaction published; nil unless it succeeded.
	Outputs map[string]any
	// MissingValues are the key paths found missing (ADR 0009), without
	// braces; empty if none was.
	MissingValues []string
	// Branch (then or else) and LeftMissing are set for a condition that
	// succeeded only.
	Branch      *string
	LeftMissing *bool
	// Error is set for a failed step only.
	Error *StepError
}

// StepError is why a step failed: a StepErrorCode of the contract and a
// message that never holds a token nor a secret.
type StepError struct {
	Code    string
	Message string
}

// Filter narrows the history. A nil field does not filter.
type Filter struct {
	WorkflowID *uuid.UUID
	Status     *string
}

// Position is a place in the history, which lists the runs by created_at,
// then id, both descending: a page starts just after the position of the last
// run of the previous one. The runs that come meanwhile are newer, so they
// neither shift the next pages nor show twice.
type Position struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// positionOf returns the position of a run in the history.
func positionOf(run Summary) Position {
	return Position{CreatedAt: run.CreatedAt, ID: run.ID}
}

// cursorLength is the length of a decoded cursor: created_at in microseconds,
// the precision of timestamptz, as 8 bytes, then the 16 bytes of the id.
const cursorLength = 8 + 16

// Cursor returns p as the opaque next_cursor of the contract.
func (p Position) Cursor() string {
	raw := make([]byte, cursorLength)
	binary.BigEndian.PutUint64(raw, uint64(p.CreatedAt.UnixMicro()))
	copy(raw[8:], p.ID[:])
	return base64.RawURLEncoding.EncodeToString(raw)
}

// ParseCursor reads a cursor that Position.Cursor wrote: ErrInvalidCursor
// otherwise. Any well-formed cursor is a valid position: a forged one only
// starts the page elsewhere among the runs of the user.
func ParseCursor(cursor string) (Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(raw) != cursorLength {
		return Position{}, ErrInvalidCursor
	}
	id, err := uuid.FromBytes(raw[8:])
	if err != nil {
		return Position{}, ErrInvalidCursor
	}
	micro := int64(binary.BigEndian.Uint64(raw)) //nolint:gosec // the reverse of Cursor
	return Position{CreatedAt: time.UnixMicro(micro).UTC(), ID: id}, nil
}

// Page is a page of the history, with the cursor of the next one: empty on
// the last page.
type Page struct {
	Items      []Summary
	NextCursor string
}

var (
	// ErrNotFound: no run of a workflow of this user has this id.
	ErrNotFound = errors.New("run not found")
	// ErrInvalidCursor: the cursor is not one that a page returned.
	ErrInvalidCursor = errors.New("invalid cursor")
)

// Store reads the runs. Every method reads only the runs of the workflows of
// userID: one of another user is ErrNotFound, or left out of a list.
type Store interface {
	// List returns at most n runs that pass filter, the latest first,
	// starting just after after, or from the latest if after is nil.
	List(ctx context.Context, userID uuid.UUID, filter Filter, after *Position, n int) ([]Summary, error)
	// Get returns a run with its steps, in the order of execution.
	Get(ctx context.Context, userID, id uuid.UUID) (Run, error)
}

// Service reads the history of the runs.
type Service struct {
	store Store
}

// NewService returns the history of the runs kept in store.
func NewService(store Store) *Service {
	return &Service{store: store}
}

// List returns a page of at most limit runs of userID that pass filter, the
// latest first. An empty cursor starts from the latest run; another one
// continues after the page that returned it.
func (s *Service) List(ctx context.Context, userID uuid.UUID, filter Filter, cursor string, limit int) (Page, error) {
	if limit < 1 {
		return Page{}, fmt.Errorf("list runs: limit %d below 1", limit)
	}
	var after *Position
	if cursor != "" {
		position, err := ParseCursor(cursor)
		if err != nil {
			return Page{}, err
		}
		after = &position
	}
	// One more run than the page tells whether another page follows.
	items, err := s.store.List(ctx, userID, filter, after, limit+1)
	if err != nil {
		return Page{}, err
	}
	if len(items) <= limit {
		return Page{Items: items}, nil
	}
	items = items[:limit]
	return Page{Items: items, NextCursor: positionOf(items[limit-1]).Cursor()}, nil
}

// Get returns a run of userID with its steps.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (Run, error) {
	return s.store.Get(ctx, userID, id)
}
