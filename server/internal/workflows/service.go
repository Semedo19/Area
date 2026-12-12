package workflows

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	"area/server/internal/connectorsclient"
	"area/server/internal/generated/connectorsapi"
)

// activateAttempts bounds the tries of an activation whose workflow changes
// between its check and its activation.
const activateAttempts = 3

// Create checks def and records it, inactive (ADR 0007).
func (s *Service) Create(ctx context.Context, userID uuid.UUID, def Definition) (Workflow, error) {
	if err := s.check(ctx, def, nil); err != nil {
		return Workflow{}, err
	}
	def = canonical(def)
	return s.store.Create(ctx, userID, def, nextNodeSeq(def, 1))
}

// Get returns a workflow of userID.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (Workflow, error) {
	return s.store.Get(ctx, userID, id)
}

// List returns the workflows of userID, the latest created first.
func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Workflow, error) {
	return s.store.List(ctx, userID)
}

// Update replaces the definition of a workflow that the client read at
// version. The workflow must be inactive and without a running run, so that
// no run reads a definition changed between two nodes (ADR 0007).
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, version int, def Definition) (Workflow, error) {
	current, err := s.store.Get(ctx, userID, id)
	if err != nil {
		return Workflow{}, err
	}
	// The refusals that do not depend on the new definition come first. The
	// store checks them again, with the running runs, as it writes.
	if current.Active {
		return Workflow{}, ErrActive
	}
	if current.Version != version {
		return Workflow{}, ErrModified
	}
	if err := s.check(ctx, def, &current); err != nil {
		return Workflow{}, err
	}
	def = canonical(def)
	return s.store.Update(ctx, userID, id, version, def, nextNodeSeq(def, current.NextNodeSeq))
}

// Delete deletes an inactive workflow without a running run, with its
// history of runs.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.store.Delete(ctx, userID, id)
}

// Activate checks the workflow against the catalogue of the moment, then
// that the user has linked each service that it uses, and activates it: only
// the items after now start it (ADR 0010). A deprecated type stays accepted
// (ADR 0012). A workflow already active is returned as it is.
func (s *Service) Activate(ctx context.Context, userID, id uuid.UUID) (Workflow, error) {
	for range activateAttempts {
		current, err := s.store.Get(ctx, userID, id)
		if err != nil || current.Active {
			return current, err
		}
		if err := s.checkActivation(ctx, userID, current); err != nil {
			return Workflow{}, err
		}
		// The workflow may have changed since it was read: then the checked
		// definition is not the one to activate, and it is checked again.
		activated, err := s.store.Activate(ctx, userID, id, current.Version)
		if !errors.Is(err, ErrModified) {
			return activated, err
		}
	}
	return Workflow{}, fmt.Errorf("activate workflow %s: changed %d times while being checked", id, activateAttempts)
}

// Deactivate stops the new runs of a workflow; the running ones go on.
func (s *Service) Deactivate(ctx context.Context, userID, id uuid.UUID) (Workflow, error) {
	return s.store.Deactivate(ctx, userID, id)
}

// SetPausePolicy sets what becomes of the items that come during a pause. It
// changes at any time: only the scheduler reads it (ADR 0007).
func (s *Service) SetPausePolicy(ctx context.Context, userID, id uuid.UUID, policy PausePolicy) (Workflow, error) {
	return s.store.SetPausePolicy(ctx, userID, id, policy)
}

// check checks def, which replaces current or nil, and returns every problem
// found: the structure here, the rest by the connectors (ADR 0023). They are
// called even when the structure is wrong, so that the client gets every
// problem at once (ADR 0007).
func (s *Service) check(ctx context.Context, def Definition, current *Workflow) error {
	if holdsNUL(def) {
		return ErrNULText
	}
	problems := checkStructure(def, current)
	accepted := []string{}
	if current != nil {
		// A deprecated type stays accepted where the stored version used it.
		accepted = current.types()
	}
	answer, err := s.validate(ctx, def, accepted)
	if err != nil {
		return err
	}
	return invalid(append(problems, fromConnectors(answer.Problems)...))
}

// checkActivation checks a stored workflow before it is activated: against
// the catalogue of the moment, then that each service it uses is linked. A
// Subscription to reconnect counts as linked: the workflow is activated, and
// paused (ADR 0008).
func (s *Service) checkActivation(ctx context.Context, userID uuid.UUID, w Workflow) error {
	answer, err := s.validate(ctx, w.Definition, w.types())
	if err != nil {
		return err
	}
	linked, err := s.store.LinkedServices(ctx, userID)
	if err != nil {
		return err
	}
	problems := fromConnectors(answer.Problems)
	for _, needed := range answer.NodeSubscriptions {
		if !slices.Contains(linked, needed.Service) {
			problems = append(problems, Problem{Code: CodeServiceNotLinked, Path: needed.Node + ".type",
				Args: map[string]string{"service": needed.Service}})
		}
	}
	return invalid(problems)
}

// validate asks the connectors to check def.
func (s *Service) validate(ctx context.Context, def Definition, acceptedDeprecated []string) (connectorsapi.WorkflowValidation, error) {
	answer, err := s.catalogue.ValidateWorkflow(ctx, validationRequest(def, acceptedDeprecated))
	switch {
	case err == nil:
		return answer, nil
	case errors.Is(err, connectorsclient.ErrTooLarge):
		return answer, fmt.Errorf("%w: %w", ErrTooLarge, err)
	default:
		// The client only learns to try again later: the cause is here.
		s.logger.WarnContext(ctx, "connectors could not check a workflow", slog.Any("error", err))
		return answer, fmt.Errorf("%w: %w", ErrCatalogueUnavailable, err)
	}
}

// invalid returns a *ValidationError of problems, or nil without any.
func invalid(problems []Problem) error {
	if len(problems) == 0 {
		return nil
	}
	return &ValidationError{Problems: problems}
}
