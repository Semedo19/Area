// Package connectorsclient calls the internal API of the connectors service
// (ADR 0005), with the token of the calling service (ADR 0022). The API uses
// it to check the connectors, read the catalogue, check the workflows and
// link the services, the worker to execute the REActions (#48), the scheduler
// to poll the Actions (#230).
package connectorsclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"area/server/internal/config"
	"area/server/internal/generated/connectorsapi"
	"area/server/internal/node"
)

// requestTimeout bounds a call to the connectors. It stays well above the time
// the connectors give a REAction or the poll of an Action
// (config.ReactionTimeout), all its calls to the service included, and the
// write timeout of their server: the connectors answer first, even with a
// timeout.
const requestTimeout = 30 * time.Second

// ValidateTimeout bounds the check of a workflow (ADR 0023). The API waits
// for it while a client waits for the API, whose server cuts the connection
// at httpserver.WriteTimeout: the client must get the 503 before that. The
// check only computes, and answers far sooner.
const ValidateTimeout = 5 * time.Second

// AboutTimeout bounds the reading of the catalogue (ADR 0012), for the same
// reason as ValidateTimeout. The connectors only encode a document built
// from their registry.
const AboutTimeout = 5 * time.Second

// MaxBodyBytes is the largest body that the internal contract accepts
// (connectors.MaxBodyBytes): above it, the connectors answer 400.
const MaxBodyBytes = 8 << 20

// The answers of the connectors that the callers act on, each one a code of
// the internal contract.
var (
	// ErrUnreachable: the call did not reach the connectors, or got no
	// answer in time.
	ErrUnreachable = errors.New("unreachable")
	// ErrRefused marks an answer that a new try would not change: the
	// connectors do not know the token of the caller (401), or the operation
	// does not allow it (403, ADR 0022).
	ErrRefused = errors.New("refused")
	// ErrUnknownService: no service of the catalogue has this id, or it is not
	// linked through OAuth2 (404 unknown_service).
	ErrUnknownService = errors.New("unknown service")
	// ErrServiceNotConfigured: the client id or secret of the service is not
	// set on the connectors (503 service_not_configured).
	ErrServiceNotConfigured = errors.New("service not configured")
	// ErrCodeRejected: the service refused the authorization code (400
	// code_rejected).
	ErrCodeRejected = errors.New("code rejected")
	// ErrProviderUnavailable: the service did not answer the exchange, or gave
	// an answer that cannot be read (502 provider_unavailable).
	ErrProviderUnavailable = errors.New("provider unavailable")
	// ErrTooLarge: the body would be over MaxBodyBytes, so nothing was sent.
	// It comes from what the caller sends, not from the connectors.
	ErrTooLarge = errors.New("body too large")
)

// Client calls the internal API with the token of one calling service.
type Client struct {
	api *connectorsapi.ClientWithResponses
}

// New returns a client of the internal API at settings.URL, such as
// http://connectors:8080/internal, that presents settings.Token.
func New(settings config.ConnectorsClient) (*Client, error) {
	token := settings.Token
	api, err := connectorsapi.NewClientWithResponses(settings.URL,
		connectorsapi.WithHTTPClient(&http.Client{Timeout: requestTimeout}),
		connectorsapi.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+token.Reveal())
			return nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("connectors client: %w", err)
	}
	return &Client{api: api}, nil
}

// Health checks that the connectors answer and accept the token of this
// caller.
func (c *Client) Health(ctx context.Context) error {
	response, err := c.api.GetHealthWithResponse(ctx)
	if err != nil {
		return unreachable(err)
	}
	if response.JSON200 == nil {
		return unexpected("health", response.StatusCode(), response.Body)
	}
	return nil
}

// About reads the catalogue of the connectors (ADR 0012), within
// AboutTimeout. An error means that it could not be read: unreachable
// connectors or no answer in time (ErrUnreachable), or an answer other than
// the contract's, ErrRefused included.
func (c *Client) About(ctx context.Context) (connectorsapi.About, error) {
	ctx, cancel := context.WithTimeout(ctx, AboutTimeout)
	defer cancel()
	response, err := c.api.GetAboutWithResponse(ctx)
	if err != nil {
		return connectorsapi.About{}, unreachable(err)
	}
	if response.JSON200 == nil {
		return connectorsapi.About{}, unexpected("about", response.StatusCode(), response.Body)
	}
	return *response.JSON200, nil
}

// AuthorizationURL asks the connectors for the address of the consent page of
// service (ADR 0016): state and the S256 challenge of the PKCE verifier go to
// the service, which comes back to redirectURI.
func (c *Client) AuthorizationURL(ctx context.Context, service, state, challenge, redirectURI string) (string, error) {
	response, err := c.api.BuildAuthorizationURLWithResponse(ctx, service, connectorsapi.AuthorizationRequest{
		State: state, CodeChallenge: challenge, RedirectUri: redirectURI,
	})
	if err != nil {
		return "", unreachable(err)
	}
	if response.JSON200 == nil {
		return "", unexpected("authorization URL", response.StatusCode(), response.Body)
	}
	return response.JSON200.AuthorizationUrl, nil
}

// Link asks the connectors to exchange code and record the Subscription of
// userID to service (ADR 0016). It returns the state of the Subscription.
func (c *Client) Link(ctx context.Context, service string, userID uuid.UUID, code, verifier, redirectURI string) (string, error) {
	response, err := c.api.LinkSubscriptionWithResponse(ctx, service, connectorsapi.LinkRequest{
		UserId: userID, Code: code, CodeVerifier: verifier, RedirectUri: redirectURI,
	})
	if err != nil {
		return "", unreachable(err)
	}
	if response.JSON200 == nil {
		return "", unexpected("link", response.StatusCode(), response.Body)
	}
	return string(response.JSON200.State), nil
}

// Reaction is one REAction for the connectors to execute.
type Reaction struct {
	RunID    uuid.UUID // with NodeID, ties the logs of the caller and the connectors together
	NodeID   string
	UserID   uuid.UUID // owner of the workflow
	NodeType string
	Params   map[string]any // after key path substitution (ADR 0009)
}

// ExecuteReaction asks the connectors to execute a REAction (ADR 0013). It
// returns the keys the REAction published, or the *node.Error of a failed
// node, as its connector classified it. Any other error means that the call
// itself failed: unreachable connectors (ErrUnreachable, which wraps a
// net.Error on a timeout), an answer of the connectors other than the
// contract's, or ErrRefused, a wrong configuration of this caller. Its text
// never quotes a third-party service.
func (c *Client) ExecuteReaction(ctx context.Context, r Reaction) (node.Values, error) {
	params := r.Params
	if params == nil {
		params = map[string]any{}
	}
	response, err := c.api.ExecuteReactionWithResponse(ctx, connectorsapi.ExecuteReactionRequest{
		RunId: r.RunID, NodeId: r.NodeID, UserId: r.UserID, NodeType: r.NodeType, Params: params,
	})
	if err != nil {
		return nil, unreachable(err)
	}
	switch {
	case response.JSON200 != nil:
		out := node.Values(response.JSON200.Outputs)
		if out == nil {
			out = node.Values{}
		}
		return out, nil
	case response.JSON422 != nil:
		f := response.JSON422
		return nil, &node.Error{Code: string(f.Code), Message: f.Message, Retryable: f.Retryable}
	default:
		return nil, unexpected("execute reaction", response.StatusCode(), response.Body)
	}
}

// Poll is one Action for the connectors to poll.
type Poll struct {
	WatchID  uuid.UUID // ties the logs of the caller and the connectors together
	UserID   uuid.UUID // owner of the Subscription of the watch
	NodeType string
	Params   map[string]any // the trigger's parameters, never a key path
	Since    time.Time      // the oldest date of an item wanted
}

// PollAction asks the connectors to poll an Action (ADR 0010). It returns the
// valid items and the ones left out, or the *node.Error of a failed Action,
// as its connector classified it. Any other error means that the call itself
// failed, as for ExecuteReaction. Its text never quotes a third-party
// service.
func (c *Client) PollAction(ctx context.Context, p Poll) (node.PollResult, error) {
	params := p.Params
	if params == nil {
		params = map[string]any{}
	}
	response, err := c.api.PollActionWithResponse(ctx, connectorsapi.PollActionRequest{
		WatchId: p.WatchID, UserId: p.UserID, NodeType: p.NodeType, Params: params, Since: p.Since,
	})
	if err != nil {
		return node.PollResult{}, unreachable(err)
	}
	switch {
	case response.JSON200 != nil:
		return pollResult(*response.JSON200), nil
	case response.JSON422 != nil:
		f := response.JSON422
		return node.PollResult{}, &node.Error{Code: string(f.Code), Message: f.Message, Retryable: f.Retryable}
	default:
		return node.PollResult{}, unexpected("poll action", response.StatusCode(), response.Body)
	}
}

// pollResult turns the answer of the contract into what Registry.Poll found.
func pollResult(r connectorsapi.PollResult) node.PollResult {
	out := node.PollResult{
		Occurrences: make([]node.Occurrence, len(r.Occurrences)),
		Rejected:    make([]node.Rejection, len(r.Rejected)),
	}
	for i, occ := range r.Occurrences {
		out.Occurrences[i] = node.Occurrence{ID: occ.Id, At: occ.At, Outputs: occ.Outputs}
	}
	for i, rej := range r.Rejected {
		out.Rejected[i] = node.Rejection{Index: rej.Index, ID: rej.Id, Reason: rej.Reason}
	}
	return out
}

// ValidateWorkflow asks the connectors to check a workflow against the
// catalogue (ADR 0023), within ValidateTimeout. A body over MaxBodyBytes is
// not sent (ErrTooLarge). Any other error means that the check could not be
// made: unreachable connectors or no answer in time (ErrUnreachable), or an
// answer other than the contract's, ErrRefused included.
func (c *Client) ValidateWorkflow(ctx context.Context, request connectorsapi.WorkflowValidationRequest) (connectorsapi.WorkflowValidation, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return connectorsapi.WorkflowValidation{}, fmt.Errorf("encode the workflow: %w", err)
	}
	if len(body) > MaxBodyBytes {
		return connectorsapi.WorkflowValidation{}, fmt.Errorf("validate workflow: %w: %d bytes", ErrTooLarge, len(body))
	}
	ctx, cancel := context.WithTimeout(ctx, ValidateTimeout)
	defer cancel()
	response, err := c.api.ValidateWorkflowWithBodyWithResponse(ctx, "application/json", bytes.NewReader(body))
	if err != nil {
		return connectorsapi.WorkflowValidation{}, unreachable(err)
	}
	if response.JSON200 == nil {
		return connectorsapi.WorkflowValidation{}, unexpected("validate workflow", response.StatusCode(), response.Body)
	}
	return *response.JSON200, nil
}

// unreachable wraps the error of a call that got no answer.
func unreachable(err error) error {
	return fmt.Errorf("reach the connectors: %w: %w", ErrUnreachable, err)
}

// unexpected describes an answer of the connectors other than the expected
// one, with the code of the contract when the body holds one, and wraps the
// error of that code, if the callers act on it.
func unexpected(operation string, status int, body []byte) error {
	detail := fmt.Sprintf("HTTP %d", status)
	var answer connectorsapi.InternalError
	if json.Unmarshal(body, &answer) == nil && answer.Code != "" {
		detail += " " + string(answer.Code)
	}
	var kind error
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		kind = ErrRefused
	case answer.Code == connectorsapi.InternalErrorCodeUnknownService:
		kind = ErrUnknownService
	case answer.Code == connectorsapi.InternalErrorCodeServiceNotConfigured:
		kind = ErrServiceNotConfigured
	case answer.Code == connectorsapi.InternalErrorCodeCodeRejected:
		kind = ErrCodeRejected
	case answer.Code == connectorsapi.InternalErrorCodeProviderUnavailable:
		kind = ErrProviderUnavailable
	}
	if kind == nil {
		return fmt.Errorf("connectors %s: %s", operation, detail)
	}
	return fmt.Errorf("connectors %s: %w: %s", operation, kind, detail)
}
