package node

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"area/server/internal/keypath"
)

// Codes of the problems ValidateCondition returns (ADR 0007).
const (
	CodeInvalidKeyPath       = "invalid_key_path"
	CodeOperatorTypeMismatch = "operator_type_mismatch"
	CodeMissingOperand       = "missing_operand"
	CodeUnexpectedOperand    = "unexpected_operand"
	CodeInvalidOperand       = "invalid_operand"
)

// Condition is the one comparison of a condition node (ADR 0007): Left, a
// lone key path; Operator, from the closed list of the type of Left; Right, a
// literal value in the text format of that type (ADR 0009), nil for the
// operators that take none. Nothing in it is ever evaluated as code.
type Condition struct {
	Left     string
	Operator string
	Right    *string
}

// Branch is the branch a condition sends the run to.
type Branch string

const (
	BranchThen Branch = "then" // the comparison is true
	BranchElse Branch = "else"
)

// ConditionResult is what the run records in the step of the condition.
type ConditionResult struct {
	Branch      Branch
	LeftMissing bool // the value of Left was missing (ADR 0009)
}

// decimal is the only number format Right accepts: a point, no exponent, no
// NaN nor infinity, the format of ADR 0009.
var decimal = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// ValidateCondition checks a condition when a workflow is saved, with a path
// relative to the node: Left is a lone key path, Operator is allowed for its
// type, Right is present only when the operator takes one, and readable in
// that type. It returns one problem at most: each rule can only be checked
// once the previous ones hold.
//
// An empty Right is present, as the contract says: is_empty with "right": ""
// is unexpected_operand, and an empty number is invalid_operand. A client
// sends no right for an operator whose operand is false.
//
// typeOf gives the declared type of the key Left names, among the nodes
// visible from the condition. When it does not know the key, the validation
// of the key paths reports it (unknown_node, unknown_key), and
// ValidateCondition, which cannot check the rest, reports nothing more.
func ValidateCondition(c Condition, typeOf func(keypath.Ref) (Type, bool)) []Problem {
	ref, lone := keypath.Lone(c.Left)
	if !lone {
		return []Problem{{Code: CodeInvalidKeyPath, Path: "params.left", Args: map[string]string{"ref": c.Left}}}
	}
	typ, known := typeOf(ref)
	if !known {
		return nil
	}
	if _, _, problem := operation(typ, c); problem != nil {
		return []Problem{*problem}
	}
	return nil
}

// EvaluateCondition returns the branch a run takes, from the values its
// trigger and reactions published (ADR 0009). Left is checked as Substitute
// checks a key path: its node ran, its node type declares the key, and only an
// optional key, or a key of an Outdated node, may be missing.
//
// A missing value never fails the condition: it behaves as the empty value of
// its type, and a missing boolean is neither true nor false. Breaking a rule
// that the save checks fails it with a permanent invalid_params error, whose
// message names the parameters and the key path, never a value.
func (r *Registry) EvaluateCondition(c Condition, scope Scope) (ConditionResult, error) {
	ref, lone := keypath.Lone(c.Left)
	if !lone {
		return ConditionResult{}, Permanent(CodeInvalidParams, "params.left: not a lone key path")
	}
	s := substitution{registry: r, scope: scope}
	decl, value, ok := s.lookup("params.left", ref)
	if !ok {
		return ConditionResult{}, Permanent(CodeInvalidParams, strings.Join(s.invalid, "; "))
	}
	op, right, problem := operation(decl.Type, c)
	if problem != nil {
		return ConditionResult{}, Permanent(CodeInvalidParams, problem.Path+": "+problem.Code)
	}
	if value == nil {
		return ConditionResult{Branch: branch(op.trueWhenMissing()), LeftMissing: true}, nil
	}
	return ConditionResult{Branch: branch(compare(value, op.id, right))}, nil
}

// operation returns the operator of c for a Left of type typ, and Right read
// in that type, or the first rule c breaks.
func operation(typ Type, c Condition) (operatorDef, any, *Problem) {
	i := slices.IndexFunc(operators[typ], func(op operatorDef) bool { return op.id == c.Operator })
	if i < 0 {
		return operatorDef{}, nil, &Problem{Code: CodeOperatorTypeMismatch, Path: "params.operator",
			Args: map[string]string{"type": string(typ)}}
	}
	op := operators[typ][i]
	switch {
	case op.operand && c.Right == nil:
		return op, nil, &Problem{Code: CodeMissingOperand, Path: "params.right"}
	case !op.operand && c.Right != nil:
		return op, nil, &Problem{Code: CodeUnexpectedOperand, Path: "params.right"}
	case !op.operand:
		return op, nil, nil
	}
	right, ok := parseOperand(typ, *c.Right)
	if !ok {
		return op, nil, &Problem{Code: CodeInvalidOperand, Path: "params.right", Args: map[string]string{"type": string(typ)}}
	}
	return op, right, nil
}

// parseOperand reads Right in the Go type of typ: a string for string and
// string_list, a float64, or a time.Time in RFC 3339 with its time zone.
func parseOperand(typ Type, raw string) (any, bool) {
	switch typ {
	case TypeString, TypeStringList:
		return raw, true
	case TypeNumber:
		if !decimal.MatchString(raw) {
			return nil, false
		}
		f, err := strconv.ParseFloat(raw, 64)
		return f, err == nil
	case TypeDatetime:
		t, err := time.Parse(time.RFC3339, raw)
		return t, err == nil
	}
	return nil, false
}

// compare applies an operator to a present value in canonical form and to
// Right, read by parseOperand. Text comparisons respect case. On a list,
// contains looks for an equal item, not for a piece of text. Dates are
// compared to the second, as the messages show them (ADR 0009): a date copied
// from a message equals the value it came from.
func compare(value any, op string, right any) bool {
	switch v := value.(type) {
	case string:
		r, _ := right.(string)
		return textCompare(op, v == r, strings.Contains(v, r), v == "")
	case []string:
		r, _ := right.(string)
		return textCompare(op, false, slices.Contains(v, r), len(v) == 0)
	case float64:
		r, _ := right.(float64)
		return ordered(op, cmp.Compare(v, r))
	case time.Time:
		r, _ := right.(time.Time)
		return ordered(op, v.Truncate(time.Second).Compare(r.Truncate(time.Second)))
	case bool:
		return (op == "is_true" && v) || (op == "is_false" && !v)
	}
	return false
}

func textCompare(op string, equal, contains, empty bool) bool {
	switch op {
	case "equals":
		return equal
	case "not_equals":
		return !equal
	case "contains":
		return contains
	case "not_contains":
		return !contains
	case "is_empty":
		return empty
	case "is_not_empty":
		return !empty
	}
	return false
}

// ordered applies an operator to the result of a comparison: negative,
// zero or positive.
func ordered(op string, c int) bool {
	switch op {
	case "equals":
		return c == 0
	case "not_equals":
		return c != 0
	case "greater_than":
		return c > 0
	case "less_than":
		return c < 0
	}
	return false
}

func branch(result bool) Branch {
	if result {
		return BranchThen
	}
	return BranchElse
}
