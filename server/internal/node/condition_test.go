package node_test

import (
	"reflect"
	"strings"
	"testing"

	"area/server/internal/keypath"
	"area/server/internal/node"
)

func ptr(s string) *string { return &s }

func cond(left, operator string, right *string) node.Condition {
	return node.Condition{Left: left, Operator: operator, Right: right}
}

func evaluate(t *testing.T, c node.Condition, scope node.Scope) (node.ConditionResult, error) {
	t.Helper()
	return mustRegistry(t, defaultGithub()).EvaluateCondition(c, scope)
}

func TestEvaluateConditionTakesBothBranches(t *testing.T) {
	tests := []struct {
		name string
		c    node.Condition
		want node.Branch
	}{
		// string: trigger.title is "Build broken"; comparisons respect case.
		{"string equals", cond("{{ trigger.title }}", "equals", ptr("Build broken")), node.BranchThen},
		{"string equals respects case", cond("{{ trigger.title }}", "equals", ptr("build broken")), node.BranchElse},
		{"string not_equals", cond("{{ trigger.title }}", "not_equals", ptr("Build broken")), node.BranchElse},
		{"string contains a piece", cond("{{ trigger.title }}", "contains", ptr("broken")), node.BranchThen},
		{"string contains respects case", cond("{{ trigger.title }}", "contains", ptr("Broken")), node.BranchElse},
		{"string not_contains", cond("{{ trigger.title }}", "not_contains", ptr("green")), node.BranchThen},
		{"string is_empty", cond("{{ trigger.title }}", "is_empty", nil), node.BranchElse},
		{"string is_not_empty", cond("{{ trigger.title }}", "is_not_empty", nil), node.BranchThen},
		// string_list: trigger.labels is [bug, docs]; contains looks for an equal item.
		{"list contains an item", cond("{{ trigger.labels }}", "contains", ptr("bug")), node.BranchThen},
		{"list contains no piece of an item", cond("{{ trigger.labels }}", "contains", ptr("bu")), node.BranchElse},
		{"list not_contains", cond("{{ trigger.labels }}", "not_contains", ptr("bug")), node.BranchElse},
		{"list is_empty", cond("{{ node_1.mentions }}", "is_empty", nil), node.BranchThen},
		{"list is_not_empty", cond("{{ trigger.labels }}", "is_not_empty", nil), node.BranchThen},
		// number: trigger.number is 42.
		{"number equals", cond("{{ trigger.number }}", "equals", ptr("42")), node.BranchThen},
		{"number equals a decimal", cond("{{ trigger.number }}", "equals", ptr("42.0")), node.BranchThen},
		{"number not_equals", cond("{{ trigger.number }}", "not_equals", ptr("42")), node.BranchElse},
		{"number greater_than", cond("{{ trigger.number }}", "greater_than", ptr("41.5")), node.BranchThen},
		{"number greater_than itself", cond("{{ trigger.number }}", "greater_than", ptr("42")), node.BranchElse},
		{"number less_than", cond("{{ trigger.number }}", "less_than", ptr("-3")), node.BranchElse},
		// datetime: node_1.created_at is 2026-12-05T14:00:00.5Z, given in CET.
		// Dates are compared to the second, as the messages show them (ADR 0009).
		{"datetime equals across zones", cond("{{ node_1.created_at }}", "equals", ptr("2026-12-05T15:00:00+01:00")), node.BranchThen},
		{"datetime equals the date a message shows", cond("{{ node_1.created_at }}", "equals", ptr("2026-12-05T14:00:00Z")), node.BranchThen},
		{"datetime equals ignores a fraction in right", cond("{{ node_1.created_at }}", "equals", ptr("2026-12-05T14:00:00.9Z")), node.BranchThen},
		{"datetime not_equals the next second", cond("{{ node_1.created_at }}", "not_equals", ptr("2026-12-05T14:00:01Z")), node.BranchThen},
		{"datetime greater_than", cond("{{ node_1.created_at }}", "greater_than", ptr("2026-12-05T13:59:59Z")), node.BranchThen},
		{"datetime greater_than within the same second", cond("{{ node_1.created_at }}", "greater_than", ptr("2026-12-05T14:00:00Z")), node.BranchElse},
		{"datetime less_than", cond("{{ node_1.created_at }}", "less_than", ptr("2026-12-05T14:00:01Z")), node.BranchThen},
		{"datetime less_than within the same second", cond("{{ node_1.created_at }}", "less_than", ptr("2026-12-05T14:00:00.9Z")), node.BranchElse},
		// boolean: node_1.pinned is false.
		{"boolean is_true", cond("{{ node_1.pinned }}", "is_true", nil), node.BranchElse},
		{"boolean is_false", cond("{{ node_1.pinned }}", "is_false", nil), node.BranchThen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := evaluate(t, tt.c, runScope())

			if err != nil {
				t.Fatalf("EvaluateCondition() error = %v", err)
			}
			want := node.ConditionResult{Branch: tt.want}
			if got != want {
				t.Fatalf("EvaluateCondition() = %+v, want %+v", got, want)
			}
		})
	}
}

// A missing value behaves as the empty value of its type, and a missing
// boolean is neither true nor false (ADR 0009). The condition never fails
// because of it.
func TestEvaluateConditionOnAMissingValue(t *testing.T) {
	tests := []struct {
		c    node.Condition
		want node.Branch
	}{
		{cond("{{ trigger.body }}", "is_empty", nil), node.BranchThen},
		{cond("{{ trigger.body }}", "is_not_empty", nil), node.BranchElse},
		{cond("{{ trigger.body }}", "equals", ptr("")), node.BranchElse},
		{cond("{{ trigger.body }}", "not_equals", ptr("x")), node.BranchThen},
		{cond("{{ trigger.body }}", "contains", ptr("")), node.BranchElse},
		{cond("{{ trigger.body }}", "not_contains", ptr("x")), node.BranchThen},
		{cond("{{ node_1.comment_id }}", "greater_than", ptr("0")), node.BranchElse},
		{cond("{{ node_1.comment_id }}", "less_than", ptr("0")), node.BranchElse},
		{cond("{{ node_1.mentions }}", "contains", ptr("a")), node.BranchElse},
		{cond("{{ node_1.pinned }}", "is_true", nil), node.BranchElse},
		{cond("{{ node_1.pinned }}", "is_false", nil), node.BranchElse},
	}
	scope := editScope("node_1", func(v node.Values) {
		delete(v, "pinned")
		delete(v, "mentions")
	})
	for _, tt := range tests {
		t.Run(tt.c.Left+" "+tt.c.Operator, func(t *testing.T) {
			got, err := evaluate(t, tt.c, scope)

			if err != nil {
				t.Fatalf("EvaluateCondition() error = %v", err)
			}
			want := node.ConditionResult{Branch: tt.want, LeftMissing: true}
			if got != want {
				t.Fatalf("EvaluateCondition() = %+v, want %+v", got, want)
			}
		})
	}
}

// A null value is missing too, as in Substitute.
func TestEvaluateConditionOnANullValue(t *testing.T) {
	got, err := evaluate(t, cond("{{ trigger.body }}", "is_empty", nil), scopeWith("trigger", "body", nil))

	if err != nil {
		t.Fatalf("EvaluateCondition() error = %v", err)
	}
	if want := (node.ConditionResult{Branch: node.BranchThen, LeftMissing: true}); got != want {
		t.Fatalf("EvaluateCondition() = %+v, want %+v", got, want)
	}
}

// A condition that breaks the declarations fails with invalid_params, without
// a retry: a typo never passes for an empty optional key (ADR 0009). The
// message never quotes a value.
func TestEvaluateConditionFailsOnABrokenCondition(t *testing.T) {
	tests := []struct {
		name   string
		c      node.Condition
		scope  node.Scope
		detail string
	}{
		{"left is not a lone key path", cond("title: {{ trigger.title }}", "is_empty", nil), runScope(), "params.left"},
		{"node did not run", cond("{{ node_7.title }}", "is_empty", nil), runScope(), "node_7.title"},
		{"key not declared", cond("{{ trigger.titel }}", "is_empty", nil), runScope(), "trigger.titel"},
		{"required key missing", cond("{{ trigger.title }}", "is_empty", nil), scopeWithout("trigger", "title"), "trigger.title"},
		{"value of another type", cond("{{ trigger.title }}", "is_empty", nil), scopeWith("trigger", "title", 3), "trigger.title"},
		{"unknown operator", cond("{{ trigger.title }}", "starts_with", ptr("B")), runScope(), "params.operator"},
		{"operator of another type", cond("{{ trigger.labels }}", "equals", ptr("bug")), runScope(), "params.operator"},
		{"right missing", cond("{{ trigger.title }}", "equals", nil), runScope(), "params.right"},
		{"right unexpected", cond("{{ trigger.title }}", "is_empty", ptr("secret-right")), runScope(), "params.right"},
		{"right not a number", cond("{{ trigger.number }}", "greater_than", ptr("secret-right")), runScope(), "params.right"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := evaluate(t, tt.c, tt.scope)

			wantNodeError(t, err, node.CodeInvalidParams, false, tt.detail)
			if strings.Contains(err.Error(), "Build broken") || strings.Contains(err.Error(), "secret-right") {
				t.Fatalf("error %q quotes a value", err)
			}
		})
	}
}

// On a replay, a key absent from the values of an outdated node counts as
// missing instead of failing the condition (ADR 0013).
func TestEvaluateConditionOnAnOutdatedNode(t *testing.T) {
	scope := scopeWithout("trigger", "title")
	scope["trigger"] = node.Published{Type: scope["trigger"].Type, Values: scope["trigger"].Values, Outdated: true}

	got, err := evaluate(t, cond("{{ trigger.title }}", "is_empty", nil), scope)

	if err != nil {
		t.Fatalf("EvaluateCondition() error = %v", err)
	}
	if want := (node.ConditionResult{Branch: node.BranchThen, LeftMissing: true}); got != want {
		t.Fatalf("EvaluateCondition() = %+v, want %+v", got, want)
	}
}

// typesOf resolves a reference as the save-time validation of the key paths
// (#68) does: it reads the declared type of the key from the registry, for
// the node types of the run scope.
func typesOf(t *testing.T) func(keypath.Ref) (node.Type, bool) {
	t.Helper()
	reg := mustRegistry(t, defaultGithub())
	nodes := map[string]struct {
		kind node.Kind
		typ  string
	}{
		"trigger": {node.KindAction, "github.issue_opened"},
		"node_1":  {node.KindReaction, "github.comment_issue"},
	}
	return func(ref keypath.Ref) (node.Type, bool) {
		n, ok := nodes[ref.Node]
		if !ok {
			return "", false
		}
		spec, ok := reg.Lookup(n.kind, n.typ)
		if !ok {
			return "", false
		}
		for _, o := range spec.Outputs {
			if o.ID == ref.Key {
				return o.Type, true
			}
		}
		return "", false
	}
}

func TestValidateConditionAcceptsEveryOperatorOfItsType(t *testing.T) {
	tests := []node.Condition{
		cond("{{ trigger.title }}", "equals", ptr("")),
		cond("{{ trigger.title }}", "not_contains", ptr("wip")),
		cond("{{trigger.title}}", "is_not_empty", nil),
		cond("{{ trigger.labels }}", "contains", ptr("bug")),
		cond("{{ trigger.labels }}", "is_empty", nil),
		cond("{{ trigger.number }}", "greater_than", ptr("-1.5")),
		cond("{{ trigger.number }}", "not_equals", ptr("0")),
		cond("{{ node_1.created_at }}", "less_than", ptr("2026-12-14T09:00:00+01:00")),
		cond("{{ node_1.pinned }}", "is_true", nil),
	}
	for _, c := range tests {
		t.Run(c.Left+" "+c.Operator, func(t *testing.T) {
			if got := node.ValidateCondition(c, typesOf(t)); len(got) != 0 {
				t.Fatalf("ValidateCondition() = %+v, want no problem", got)
			}
		})
	}
}

func TestValidateConditionReportsEachProblem(t *testing.T) {
	tests := []struct {
		name string
		c    node.Condition
		want []node.Problem
	}{
		{
			name: "left is text around a key path",
			c:    cond("label {{ trigger.labels }}", "is_empty", nil),
			want: []node.Problem{{Code: "invalid_key_path", Path: "params.left",
				Args: map[string]string{"ref": "label {{ trigger.labels }}"}}},
		},
		{
			name: "left is plain text",
			c:    cond("bug", "is_empty", nil),
			want: []node.Problem{{Code: "invalid_key_path", Path: "params.left", Args: map[string]string{"ref": "bug"}}},
		},
		{
			name: "operator of another type",
			c:    cond("{{ trigger.labels }}", "equals", ptr("bug")),
			want: []node.Problem{{Code: "operator_type_mismatch", Path: "params.operator",
				Args: map[string]string{"type": "string_list"}}},
		},
		{
			name: "unknown operator",
			c:    cond("{{ trigger.number }}", "between", ptr("1")),
			want: []node.Problem{{Code: "operator_type_mismatch", Path: "params.operator",
				Args: map[string]string{"type": "number"}}},
		},
		{
			name: "right missing",
			c:    cond("{{ trigger.title }}", "contains", nil),
			want: []node.Problem{{Code: "missing_operand", Path: "params.right"}},
		},
		{
			name: "right unexpected",
			c:    cond("{{ node_1.pinned }}", "is_true", ptr("true")),
			want: []node.Problem{{Code: "unexpected_operand", Path: "params.right"}},
		},
		{
			name: "number in another notation",
			c:    cond("{{ trigger.number }}", "equals", ptr("1e3")),
			want: []node.Problem{{Code: "invalid_operand", Path: "params.right", Args: map[string]string{"type": "number"}}},
		},
		{
			name: "number with a comma",
			c:    cond("{{ trigger.number }}", "equals", ptr("3,5")),
			want: []node.Problem{{Code: "invalid_operand", Path: "params.right", Args: map[string]string{"type": "number"}}},
		},
		{
			name: "not a number at all",
			c:    cond("{{ trigger.number }}", "less_than", ptr("NaN")),
			want: []node.Problem{{Code: "invalid_operand", Path: "params.right", Args: map[string]string{"type": "number"}}},
		},
		{
			name: "date without a time zone",
			c:    cond("{{ node_1.created_at }}", "greater_than", ptr("2026-12-14T09:00:00")),
			want: []node.Problem{{Code: "invalid_operand", Path: "params.right", Args: map[string]string{"type": "datetime"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := node.ValidateCondition(tt.c, typesOf(t))

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ValidateCondition() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// A key path the declarations do not know is reported by the validation of
// the key paths (unknown_node, unknown_key): the condition adds nothing.
func TestValidateConditionLeavesAnUnknownKeyPathToTheKeyPathCheck(t *testing.T) {
	got := node.ValidateCondition(cond("{{ trigger.titel }}", "between", nil), typesOf(t))

	if len(got) != 0 {
		t.Fatalf("ValidateCondition() = %+v, want no problem", got)
	}
}

func TestConditionOperatorsCoverEveryTypeInEveryLanguage(t *testing.T) {
	want := map[node.Type][]string{
		node.TypeString:     {"equals", "not_equals", "contains", "not_contains", "is_empty", "is_not_empty"},
		node.TypeStringList: {"contains", "not_contains", "is_empty", "is_not_empty"},
		node.TypeNumber:     {"equals", "not_equals", "greater_than", "less_than"},
		node.TypeDatetime:   {"equals", "not_equals", "greater_than", "less_than"},
		node.TypeBoolean:    {"is_true", "is_false"},
	}
	withoutOperand := map[string]bool{"is_empty": true, "is_not_empty": true, "is_true": true, "is_false": true}

	got := node.ConditionOperators()

	if len(got) != len(want) {
		t.Fatalf("ConditionOperators() has %d types, want %d", len(got), len(want))
	}
	for typ, ids := range want {
		ops := got[typ]
		if len(ops) != len(ids) {
			t.Fatalf("%s: %d operators, want %d", typ, len(ops), len(ids))
		}
		for i, op := range ops {
			if op.ID != ids[i] {
				t.Errorf("%s[%d] = %s, want %s", typ, i, op.ID, ids[i])
			}
			if op.Operand == withoutOperand[op.ID] {
				t.Errorf("%s.%s: Operand = %v", typ, op.ID, op.Operand)
			}
			for _, lang := range node.Languages() {
				if op.Name[lang] == "" || op.Description[lang] == "" {
					t.Errorf("%s.%s: no text in %s", typ, op.ID, lang)
				}
			}
		}
	}
}

// ConditionOperators returns a copy: a caller cannot change the table.
func TestConditionOperatorsReturnsACopy(t *testing.T) {
	node.ConditionOperators()[node.TypeString][0].Name["fr"] = "changed"

	if got := node.ConditionOperators()[node.TypeString][0].Name["fr"]; got == "changed" {
		t.Fatal("ConditionOperators() shares its texts")
	}
}
