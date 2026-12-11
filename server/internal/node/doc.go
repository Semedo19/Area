// Package node defines the common interface of Action and REAction types and
// the registry that holds them (ENG-EXT).
//
// # Interface
//
// Every node type implements Node: Spec declares it, Validate checks the
// rules its declaration cannot express. An Action adds Poll, which detects
// events (ADR 0010); a REAction adds Execute, which performs a task. The
// condition node is not a node type: it belongs to the workflow engine
// (ADR 0007), and has no Spec. This package still checks and evaluates it,
// since its Left reads a key that a node type declares: the function
// ValidateCondition when a workflow is saved, the method
// Registry.EvaluateCondition at run time, and the function ConditionOperators
// for about.json.
//
// A node type only talks to its own service, through the HTTP client it
// receives. It never reads a token, never builds a client, never loads code
// and never evaluates user text.
//
// # Registration
//
// Node types are grouped by Service and listed explicitly, in one place,
// when the connectors service starts (internal/connectors). There is no
// global registry, no init side effect and no dynamic loading: adding a node
// type touches its own file and one line of that list. NewRegistry refuses
// to start on a badly declared node type: malformed or duplicate id, unknown
// type, missing translation.
//
// # What the registry guarantees
//
// The workflow engine never calls a node directly: it goes through the
// Registry, which applies the same checks to every node type.
//   - ValidateParams, when a workflow is saved: declared parameters, required
//     ones present, literal values of their declared type, then Validate.
//   - Substitute, at run time, just before Execute: the key paths of a
//     REAction's parameters replaced by the values the run published, in
//     one pass and without evaluating anything, a missing value handled as
//     ADR 0009 requires.
//   - Execute and Poll, at run time: the same checks on the final values,
//     then the node, then its published keys against the declaration. A
//     required key missing, an undeclared key or a wrong type is a permanent
//     invalid_response error from Execute (ADR 0009); Poll leaves out such an
//     occurrence and lists it in PollResult.Rejected, so that the valid ones
//     still start their runs. The node's own errors pass through; it
//     classifies them with Temporary or Permanent (ADR 0013).
//
// Values leaving the registry use one Go type per declared Type: string,
// float64, bool, time.Time and []string, never nil. A node may also publish
// any integer or a float32 for a number, and a nil list or a []any of
// strings for a string_list: the registry converts them.
package node
