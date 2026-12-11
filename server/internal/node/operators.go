package node

import "maps"

// Operator is a comparison a condition offers for one type of Left, as
// about.json publishes it (condition_operators, ADR 0012). Its description
// also says its result on a missing value (ADR 0009).
type Operator struct {
	ID          string
	Operand     bool // the operator takes a Right value
	Name        Text
	Description Text
}

// ConditionOperators returns, for each type of Left, its operators in the
// order the builder shows them. The table is a copy: changing it changes
// nothing in the package.
func ConditionOperators() map[Type][]Operator {
	out := make(map[Type][]Operator, len(operators))
	for typ, defs := range operators {
		ops := make([]Operator, len(defs))
		for i, d := range defs {
			ops[i] = Operator{ID: d.id, Operand: d.operand, Name: maps.Clone(d.name), Description: maps.Clone(d.description)}
		}
		out[typ] = ops
	}
	return out
}

type operatorDef struct {
	id          string
	operand     bool
	name        Text
	description Text
}

// trueWhenMissing is the result of the operator on a missing value: the value
// behaves as the empty value of its type, equals nothing, and a missing
// boolean is neither true nor false (ADR 0009).
func (op operatorDef) trueWhenMissing() bool {
	return op.id == "is_empty" || op.id == "not_equals" || op.id == "not_contains"
}

func text(en, fr string) Text { return Text{"en": en, "fr": fr} }

// operators is the closed list of ADR 0007, by type of Left. Adding one
// changes neither the data model nor the contract (ADR 0012).
var operators = map[Type][]operatorDef{
	TypeString: {
		{"equals", true, text("is equal to", "est égal à"),
			text("Same text, capitals included. False when the value is missing.",
				"Même texte, majuscules comprises. Faux si la valeur manque.")},
		{"not_equals", true, text("is not equal to", "est différent de"),
			text("Any other text. True when the value is missing.",
				"Tout autre texte. Vrai si la valeur manque.")},
		{"contains", true, text("contains", "contient"),
			text("Holds this piece of text, capitals included. False when the value is missing.",
				"Contient ce morceau de texte, majuscules comprises. Faux si la valeur manque.")},
		{"not_contains", true, text("does not contain", "ne contient pas"),
			text("Does not hold this piece of text. True when the value is missing.",
				"Ne contient pas ce morceau de texte. Vrai si la valeur manque.")},
		{"is_empty", false, text("is empty", "est vide"),
			text("Holds no text. True when the value is missing.",
				"Ne contient aucun texte. Vrai si la valeur manque.")},
		{"is_not_empty", false, text("is not empty", "n'est pas vide"),
			text("Holds some text. False when the value is missing.",
				"Contient du texte. Faux si la valeur manque.")},
	},
	TypeStringList: {
		{"contains", true, text("contains", "contient"),
			text(`One item equals this text, capitals included: "bug" does not find "debug". False when the list is missing.`,
				"Un élément est égal à ce texte, majuscules comprises : « bug » ne trouve pas « debug ». Faux si la liste manque.")},
		{"not_contains", true, text("does not contain", "ne contient pas"),
			text("No item equals this text. True when the list is missing.",
				"Aucun élément n'est égal à ce texte. Vrai si la liste manque.")},
		{"is_empty", false, text("is empty", "est vide"),
			text("The list has no item. True when the list is missing.",
				"La liste n'a aucun élément. Vrai si la liste manque.")},
		{"is_not_empty", false, text("is not empty", "n'est pas vide"),
			text("The list has at least one item. False when the list is missing.",
				"La liste a au moins un élément. Faux si la liste manque.")},
	},
	TypeNumber: {
		{"equals", true, text("is equal to", "est égal à"),
			text("Same number, written with a point: 3.5. False when the value is missing.",
				"Même nombre, écrit avec un point : 3.5. Faux si la valeur manque.")},
		{"not_equals", true, text("is not equal to", "est différent de"),
			text("Any other number, written with a point: 3.5. True when the value is missing.",
				"Tout autre nombre, écrit avec un point : 3.5. Vrai si la valeur manque.")},
		{"greater_than", true, text("is greater than", "est supérieur à"),
			text("Strictly greater than a number written with a point: 3.5. False when the value is missing.",
				"Strictement supérieur à un nombre écrit avec un point : 3.5. Faux si la valeur manque.")},
		{"less_than", true, text("is less than", "est inférieur à"),
			text("Strictly less than a number written with a point: 3.5. False when the value is missing.",
				"Strictement inférieur à un nombre écrit avec un point : 3.5. Faux si la valeur manque.")},
	},
	TypeDatetime: {
		{"equals", true, text("is", "est le"),
			text("The same date, compared to the second, in RFC 3339 with its time zone: 2026-12-14T09:00:00+01:00. False when the value is missing.",
				"La même date, comparée à la seconde près, en RFC 3339 avec son fuseau : 2026-12-14T09:00:00+01:00. Faux si la valeur manque.")},
		{"not_equals", true, text("is not", "n'est pas le"),
			text("Another date, compared to the second, in RFC 3339 with its time zone: 2026-12-14T09:00:00+01:00. True when the value is missing.",
				"Une autre date, comparée à la seconde près, en RFC 3339 avec son fuseau : 2026-12-14T09:00:00+01:00. Vrai si la valeur manque.")},
		{"greater_than", true, text("is after", "est après le"),
			text("Later than this date, compared to the second, in RFC 3339 with its time zone: 2026-12-14T09:00:00+01:00. False when the value is missing.",
				"Plus tard que cette date, comparée à la seconde près, en RFC 3339 avec son fuseau : 2026-12-14T09:00:00+01:00. Faux si la valeur manque.")},
		{"less_than", true, text("is before", "est avant le"),
			text("Earlier than this date, compared to the second, in RFC 3339 with its time zone: 2026-12-14T09:00:00+01:00. False when the value is missing.",
				"Plus tôt que cette date, comparée à la seconde près, en RFC 3339 avec son fuseau : 2026-12-14T09:00:00+01:00. Faux si la valeur manque.")},
	},
	TypeBoolean: {
		{"is_true", false, text("is true", "est vrai"),
			text("False when the value is missing: a missing value is neither true nor false.",
				"Faux si la valeur manque : une valeur manquante n'est ni vraie ni fausse.")},
		{"is_false", false, text("is false", "est faux"),
			text("False when the value is missing: a missing value is neither true nor false.",
				"Faux si la valeur manque : une valeur manquante n'est ni vraie ni fausse.")},
	},
}
