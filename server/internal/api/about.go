package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"area/server/internal/generated/connectorsapi"
	"area/server/internal/generated/publicapi"
)

// Catalogue reads the catalogue of the connectors (connectorsclient.Client).
type Catalogue interface {
	About(ctx context.Context) (connectorsapi.About, error)
}

var catalogueNotRead = publicapi.ConnectorsUnavailableJSONResponse{
	Code: publicapi.ApiErrorCodeConnectorsUnavailable, Message: "the catalogue cannot be read now, try again later",
}

// GetAbout serves the catalogue of the connectors (ADR 0012), without a
// session. It is read from them at each request, so that it is always the
// catalogue that they check the workflows against. When they do not give it,
// the answer is 503 connectors_unavailable.
func (s *Server) GetAbout(ctx context.Context, _ publicapi.GetAboutRequestObject) (publicapi.GetAboutResponseObject, error) {
	doc, err := s.catalogue.About(ctx)
	if err != nil {
		s.logger.WarnContext(ctx, "connectors could not give the catalogue", slog.Any("error", err))
		return publicapi.GetAbout503JSONResponse{ConnectorsUnavailableJSONResponse: catalogueNotRead}, nil
	}
	public, err := publicAbout(doc)
	if err != nil {
		return nil, err
	}
	return publicapi.GetAbout200JSONResponse(public), nil
}

// publicAbout returns doc in the types of the public contract. Both contracts
// describe the same document, and a test of the connectors keeps them equal:
// a field that the public types do not know is an error, never dropped.
func publicAbout(doc connectorsapi.About) (publicapi.About, error) {
	var out publicapi.About
	data, err := json.Marshal(doc)
	if err != nil {
		return out, fmt.Errorf("encode the catalogue: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&out); err != nil {
		return out, fmt.Errorf("read the catalogue in the types of the public contract: %w", err)
	}
	return out, nil
}
