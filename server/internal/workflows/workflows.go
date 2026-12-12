// Package workflows runs, in the API, the workflows of the users (ADR 0007):
// it checks a definition, stores it as one row per node, and activates,
// deactivates and deletes it. The API checks the name and the structure; the
// connectors, which hold the catalogue, check the rest (ADR 0023).
package workflows

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"area/server/internal/generated/connectorsapi"
)

// MaxNameLength is the longest name of a workflow, in characters.
const MaxNameLength = 100

// PausePolicy says what becomes of the items that came during a pause
// (ADR 0010).
type PausePolicy string

// The pause policies of the contract.
const (
	PausePolicyProcess PausePolicy = "process"
	PausePolicyIgnore  PausePolicy = "ignore"
)

// Trigger is the Action that starts a workflow.
type Trigger struct {
	Type   string
	Params map[string]any
}

// Reaction is a REAction of the main chain or of a branch.
type Reaction struct {
	ID     string
	Type   string
	Params map[string]any
}

// Condition is the one comparison that may end the main chain, with its two
// branches (ADR 0007).
type Condition struct {
	ID       string
	Left     string
	Operator string
	Right    *string // absent for the operators that take none
	Then     []Reaction
	Else     []Reaction
}

// Definition is what a client writes: a workflow as a tree.
type Definition struct {
	Name      string
	Trigger   Trigger
	Reactions []Reaction
	Condition *Condition
}

// Workflow is a stored workflow.
type Workflow struct {
	ID          uuid.UUID
	Version     int
	Active      bool
	Paused      bool // a Subscription that it uses is to reconnect (ADR 0008)
	PausePolicy PausePolicy
	NextNodeSeq int
	Definition
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Problem is a broken rule, as the contract reports it (ValidationError): a
// code, the path of the faulty place, and the values of its message.
type Problem struct {
	Code string
	Path string
	Args map[string]string
}

// ValidationError lists every problem of a workflow (ADR 0007).
type ValidationError struct {
	Problems []Problem
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid workflow: %d problems", len(e.Problems))
}

var (
	// ErrNotFound: no workflow of this user has this id.
	ErrNotFound = errors.New("workflow not found")
	// ErrActive: the workflow must be deactivated first.
	ErrActive = errors.New("workflow active")
	// ErrRunning: a run of the workflow is queued, running or retrying.
	ErrRunning = errors.New("workflow has running runs")
	// ErrModified: the workflow changed since the client read it.
	ErrModified = errors.New("workflow modified")
	// ErrNULText: a text of the workflow holds the NUL character, which
	// PostgreSQL cannot store, in a text or in a jsonb.
	ErrNULText = errors.New("workflow text holds the NUL character")
	// ErrTooLarge: the workflow is too large to send to the connectors
	// (ADR 0023). It comes from what the client sent.
	ErrTooLarge = errors.New("workflow too large to check")
	// ErrCatalogueUnavailable: the connectors could not check the workflow
	// (ADR 0023).
	ErrCatalogueUnavailable = errors.New("catalogue unavailable")
)

// Store keeps the workflows, one row per node. Every method reads and writes
// only the workflows of userID: one of another user is ErrNotFound. It
// applies no rule but the ones its queries hold.
type Store interface {
	// Create records def, inactive, with the next node number nextNodeSeq.
	Create(ctx context.Context, userID uuid.UUID, def Definition, nextNodeSeq int) (Workflow, error)
	Get(ctx context.Context, userID, id uuid.UUID) (Workflow, error)
	// List returns the workflows of userID, the latest created first.
	List(ctx context.Context, userID uuid.UUID) ([]Workflow, error)
	// Update replaces the definition of an inactive workflow without a
	// running run, read at version: ErrActive, ErrRunning, ErrModified. The
	// next node number never goes down below nextNodeSeq.
	Update(ctx context.Context, userID, id uuid.UUID, version int, def Definition, nextNodeSeq int) (Workflow, error)
	// Delete deletes an inactive workflow without a running run, and its
	// history: ErrActive, ErrRunning.
	Delete(ctx context.Context, userID, id uuid.UUID) error
	// Activate activates the workflow if it is still at version, or returns
	// it if it is already active; ErrModified if its version changed.
	Activate(ctx context.Context, userID, id uuid.UUID, version int) (Workflow, error)
	Deactivate(ctx context.Context, userID, id uuid.UUID) (Workflow, error)
	SetPausePolicy(ctx context.Context, userID, id uuid.UUID, policy PausePolicy) (Workflow, error)
	// LinkedServices returns the services that userID has linked, whatever
	// the state of their Subscription.
	LinkedServices(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// Catalogue asks the connectors to check a workflow (connectorsclient.Client,
// ADR 0023).
type Catalogue interface {
	ValidateWorkflow(ctx context.Context, request connectorsapi.WorkflowValidationRequest) (connectorsapi.WorkflowValidation, error)
}

// Service runs the workflows of the users.
type Service struct {
	store     Store
	catalogue Catalogue
	logger    *slog.Logger
}

// NewService returns the workflows kept in store, checked against catalogue.
func NewService(store Store, catalogue Catalogue, logger *slog.Logger) *Service {
	return &Service{store: store, catalogue: catalogue, logger: logger}
}
