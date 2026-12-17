package api

import (
	"context"
	"log/slog"

	"area/server/internal/generated/publicapi"
	"area/server/internal/health"
)

// Health runs the checks of the dependencies (health.Checker).
type Health interface {
	Run(ctx context.Context) ([]health.Result, bool)
}

// GetHealth reports each dependency of the API (ADR 0026): 200 when every
// required one is fine, 503 otherwise, with the same body. The cause of a
// failure goes to the logs only: the answer is public and holds a fixed code.
func (s *Server) GetHealth(ctx context.Context, _ publicapi.GetHealthRequestObject) (publicapi.GetHealthResponseObject, error) {
	results, healthy := s.health.Run(ctx)
	body := publicapi.Health{Dependencies: make([]publicapi.HealthDependency, 0, len(results))}
	for _, result := range results {
		if result.Err != nil {
			s.logger.WarnContext(ctx, "health check failed",
				slog.String("dependency", string(result.Name)), slog.Any("error", result.Err))
		}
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
