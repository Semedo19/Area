package api

import (
	"context"

	"area/server/internal/generated/publicapi"
	"area/server/internal/health"
)

// Health runs the checks of the dependencies (health.Checker).
type Health interface {
	Run(ctx context.Context) ([]health.Result, bool)
}

// GetHealth reports each dependency of the API (ADR 0026): 200 when every
// required one is fine, 503 otherwise, with the same body. The answer is
// public and holds a fixed code: the cause of a failure is in the logs, written
// by the checker when the state of a dependency changes.
func (s *Server) GetHealth(ctx context.Context, _ publicapi.GetHealthRequestObject) (publicapi.GetHealthResponseObject, error) {
	results, healthy := s.health.Run(ctx)
	body := publicapi.Health{Dependencies: make([]publicapi.HealthDependency, 0, len(results))}
	for _, result := range results {
		body.Dependencies = append(body.Dependencies, publicDependency(result))
	}
	if !healthy {
		return publicapi.GetHealth503JSONResponse(body), nil
	}
	return publicapi.GetHealth200JSONResponse(body), nil
}

// publicDependency is result in the types of the contract.
func publicDependency(result health.Result) publicapi.HealthDependency {
	dependency := publicapi.HealthDependency{
		Name:       publicapi.HealthDependencyName(result.Name),
		State:      publicapi.HealthState(result.State),
		Required:   result.Required,
		DurationMs: int(result.Duration.Milliseconds()),
	}
	if result.Failure != "" {
		failure := publicapi.HealthFailure(result.Failure)
		dependency.Failure = &failure
	}
	return dependency
}
