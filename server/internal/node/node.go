package node

import (
	"context"
	"net/http"
	"time"
)

// Values maps a parameter or published key id to its value, with the Go type
// listed for its Type.
type Values map[string]any

// Node is the part shared by every Action and REAction type.
type Node interface {
	// Spec declares the node type. It must return the same declaration on
	// every call: the registry reads it once, at start-up.
	Spec() Spec

	// Validate checks the rules of this node type that its declaration cannot
	// express, such as "owner/repository". params holds only the values
	// known at that moment, already of their declared types: a parameter
	// whose value still holds a key path is absent at save time, and is
	// checked again once substituted, just before Execute or Poll, where a
	// text may be empty. Validate must not call any service.
	Validate(params Values) []ParamError
}

// Action detects an event in a service, by polling (ADR 0010).
type Action interface {
	Node

	// Poll returns the items that occurred at or after in.Since. Returning
	// an item twice is harmless: occurrences are deduplicated by ID.
	Poll(ctx context.Context, in PollInput) ([]Occurrence, error)
}

// Reaction performs a task in a service.
type Reaction interface {
	Node

	// Execute performs the task once, and returns the keys it publishes.
	Execute(ctx context.Context, in ExecInput) (Values, error)
}

// Call is what the connectors service gives a node for one call, besides its
// parameters. A new field, such as the id of the run, changes neither the
// signatures of the Registry nor their callers.
type Call struct {
	// HTTP is set up by the connectors service: it carries the user's
	// delegated token, or the bot's, and the call timeouts. A node never
	// builds its own client and never reads a token (ADR 0005, ADR 0008).
	HTTP *http.Client
	// Account is the id, in the service, of what the user's Subscription
	// links, for a service that records one: the Discord server where the
	// user added the bot (ADR 0019). It is empty for the other services. The
	// connectors service sets it from the Subscription: a node never reads a
	// Subscription, and never trusts an account named in its parameters.
	Account string
}

// PollInput is what an Action receives.
type PollInput struct {
	Params Values    // the trigger's parameters; never a key path
	Since  time.Time // the oldest occurrence date wanted
	Call
}

// ExecInput is what a REAction receives.
type ExecInput struct {
	Params Values // parameters after key path substitution (ADR 0009)
	Call
}

// Occurrence is one item found by an Action.
type Occurrence struct {
	ID      string    // stable id in the service, used for deduplication (ADR 0010)
	At      time.Time // date compared with the workflow's activation date
	Outputs Values    // the keys the trigger publishes
}

// ParamError is a rule of Validate that a parameter breaks. Reason is shown
// as a detail under the translated error, so it is written in English and
// never quotes a secret.
type ParamError struct {
	Param  string
	Reason string
}

// Service groups the node types of one third-party service, as listed at
// start-up.
type Service struct {
	Spec      ServiceSpec
	Actions   []Action
	Reactions []Reaction
}
