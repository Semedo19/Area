package keypath

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Condition est le nœud condition de l'ADR 0007 : un key path, un opérateur, une valeur littérale.
type Condition struct {
	Left     string
	Operator string
	Right    string
}

// whenMissing donne le résultat de chaque opérateur sur une valeur manquante : elle se comporte comme le vide de
// son type, n'est égale à rien, et un booléen manquant n'est ni vrai ni faux.
var whenMissing = map[string]bool{
	"is_empty": true, "is_not_empty": false,
	"equals": false, "not_equals": true,
	"contains": false, "not_contains": true,
	"greater_than": false, "less_than": false,
	"is_true": false, "is_false": false,
}

// Evaluate renvoie vrai pour la branche « alors », faux pour la branche « sinon ».
func Evaluate(c Condition, out Outputs) (bool, error) {
	v, err := ResolveTyped(c.Left, out)
	if err != nil && !errors.Is(err, ErrMissingValue) {
		return false, err
	}
	if err != nil {
		result, known := whenMissing[c.Operator]
		if !known {
			return false, fmt.Errorf("opérateur inconnu %q", c.Operator)
		}
		return result, nil
	}
	switch v.Kind {
	case String:
		return compareString(v.Str, c.Operator, c.Right)
	case StringList:
		return compareList(v.List, c.Operator, c.Right)
	case Number:
		return compareNumber(v.Num, c.Operator, c.Right)
	case Datetime:
		return compareTime(v.Time, c.Operator, c.Right)
	default:
		return compareBool(v.Bool, c.Operator)
	}
}

func compareString(s, op, right string) (bool, error) {
	switch op {
	case "equals", "not_equals":
		return (s == right) == (op == "equals"), nil
	case "contains", "not_contains":
		return strings.Contains(s, right) == (op == "contains"), nil
	case "is_empty", "is_not_empty":
		return (s == "") == (op == "is_empty"), nil
	}
	return false, fmt.Errorf("opérateur %q impossible sur un texte", op)
}

func compareList(list []string, op, right string) (bool, error) {
	switch op {
	case "contains", "not_contains":
		return slices.Contains(list, right) == (op == "contains"), nil
	case "is_empty", "is_not_empty":
		return (len(list) == 0) == (op == "is_empty"), nil
	}
	return false, fmt.Errorf("opérateur %q impossible sur une liste", op)
}

func compareNumber(n float64, op, right string) (bool, error) {
	r, err := strconv.ParseFloat(right, 64)
	if err != nil {
		return false, fmt.Errorf("valeur %q illisible comme nombre : %w", right, err)
	}
	return ordered(n == r, n > r, n < r, op)
}

func compareTime(t time.Time, op, right string) (bool, error) {
	r, err := time.Parse(time.RFC3339, right)
	if err != nil {
		return false, fmt.Errorf("valeur %q illisible comme date : %w", right, err)
	}
	return ordered(t.Equal(r), t.After(r), t.Before(r), op)
}

func ordered(equal, greater, less bool, op string) (bool, error) {
	switch op {
	case "equals":
		return equal, nil
	case "not_equals":
		return !equal, nil
	case "greater_than":
		return greater, nil
	case "less_than":
		return less, nil
	}
	return false, fmt.Errorf("opérateur %q impossible sur un nombre ou une date", op)
}

func compareBool(b bool, op string) (bool, error) {
	switch op {
	case "is_true":
		return b, nil
	case "is_false":
		return !b, nil
	}
	return false, fmt.Errorf("opérateur %q impossible sur un booléen", op)
}
