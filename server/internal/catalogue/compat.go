package catalogue

import (
	"cmp"
	"fmt"
	"slices"

	"area/server/internal/generated/connectorsapi"
)

// Change is a difference of content between two catalogues. A breaking
// change could make a saved workflow invalid, or change what it does: it
// needs a new id and the deprecation of the old one (ADR 0012).
type Change struct {
	Path     string // the element that changed: github.issue_opened.outputs.number
	Breaking bool
	Reason   string
}

func (c Change) String() string { return c.Path + ": " + c.Reason }

// Compare lists the changes of content from old to cur, sorted by path. The
// texts are not compared, since changing one breaks no workflow, nor is
// schema_version, the version of the format.
func Compare(old, cur connectorsapi.About) []Change {
	var c changes
	before, after := nodeIndex(old), nodeIndex(cur)
	for id, o := range before {
		n, kept := after[id]
		switch {
		case !kept && o.spec.Deprecated:
			c.add(id, false, "removed after its deprecation")
		case !kept:
			c.add(id, true, "removed without being deprecated first")
		case n.kind != o.kind:
			c.add(id, true, "moved from the %ss to the %ss", o.kind, n.kind)
		default:
			c.compareNode(id, o.spec, n.spec)
		}
	}
	for id := range after {
		if _, existed := before[id]; !existed {
			c.add(id, false, "added")
		}
	}
	c.compareSubscriptions(old.Services, cur.Services)
	c.compareLanguages(old.Languages, cur.Languages)
	c.compareOperators(old.ConditionOperators, cur.ConditionOperators)
	slices.SortFunc(c, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	return c
}

// Breaking returns the breaking changes of a list.
func Breaking(list []Change) []Change {
	var out []Change
	for _, change := range list {
		if change.Breaking {
			out = append(out, change)
		}
	}
	return out
}

type changes []Change

func (c *changes) add(path string, breaking bool, format string, args ...any) {
	*c = append(*c, Change{Path: path, Breaking: breaking, Reason: fmt.Sprintf(format, args...)})
}

// located is a node type and the list it belongs to.
type located struct {
	kind string // action or reaction
	spec connectorsapi.AboutNodeType
}

func nodeIndex(doc connectorsapi.About) map[string]located {
	out := map[string]located{}
	for _, s := range doc.Services {
		for _, n := range s.Actions {
			out[n.Id] = located{"action", n}
		}
		for _, n := range s.Reactions {
			out[n.Id] = located{"reaction", n}
		}
	}
	return out
}

func (c *changes) compareNode(id string, old, cur connectorsapi.AboutNodeType) {
	if !old.Deprecated && cur.Deprecated {
		c.add(id, false, "deprecated")
	}
	c.compareParams(id+".params.", old.Params, cur.Params)
	c.compareOutputs(id+".outputs.", old.Outputs, cur.Outputs)
}

// compareParams: a parameter that a saved workflow does not set must stay
// optional, and one that it sets must keep its type.
func (c *changes) compareParams(prefix string, old, cur []connectorsapi.AboutParam) {
	now := byID(cur, func(p connectorsapi.AboutParam) string { return p.Id })
	for _, p := range old {
		q, kept := now[p.Id]
		delete(now, p.Id)
		switch {
		case !kept:
			c.add(prefix+p.Id, true, "parameter removed")
		case q.Type != p.Type:
			c.add(prefix+p.Id, true, "type changed from %s to %s", p.Type, q.Type)
		case q.Required && !p.Required:
			c.add(prefix+p.Id, true, "parameter became required")
		case !q.Required && p.Required:
			c.add(prefix+p.Id, false, "parameter became optional")
		}
	}
	for id, q := range now {
		if q.Required {
			c.add(prefix+id, true, "required parameter added")
		} else {
			c.add(prefix+id, false, "optional parameter added")
		}
	}
}

// compareOutputs: a key that a saved workflow reads must stay published, with
// its type, and must not start to be missing (ADR 0009).
func (c *changes) compareOutputs(prefix string, old, cur []connectorsapi.AboutOutput) {
	now := byID(cur, func(o connectorsapi.AboutOutput) string { return o.Id })
	for _, k := range old {
		m, kept := now[k.Id]
		delete(now, k.Id)
		switch {
		case !kept:
			c.add(prefix+k.Id, true, "published key removed")
		case m.Type != k.Type:
			c.add(prefix+k.Id, true, "type changed from %s to %s", k.Type, m.Type)
		case m.Optional && !k.Optional:
			c.add(prefix+k.Id, true, "published key became optional")
		case !m.Optional && k.Optional:
			c.add(prefix+k.Id, false, "published key became required")
		}
	}
	for id := range now {
		c.add(prefix+id, false, "published key added")
	}
}

func (c *changes) compareSubscriptions(old, cur []connectorsapi.AboutService) {
	now := byID(cur, func(s connectorsapi.AboutService) string { return s.Id })
	for _, s := range old {
		if n, kept := now[s.Id]; kept && n.Subscription != s.Subscription {
			c.add(s.Id, true, "subscription changed from %s to %s", s.Subscription, n.Subscription)
		}
	}
}

func (c *changes) compareLanguages(old, cur []string) {
	for _, lang := range old {
		if !slices.Contains(cur, lang) {
			c.add("languages."+lang, true, "language removed")
		}
	}
	for _, lang := range cur {
		if !slices.Contains(old, lang) {
			c.add("languages."+lang, false, "language added")
		}
	}
}

func (c *changes) compareOperators(old, cur map[string][]connectorsapi.ConditionOperator) {
	operatorID := func(o connectorsapi.ConditionOperator) string { return o.Id }
	for typ, ops := range old {
		now := byID(cur[typ], operatorID)
		for _, o := range ops {
			path := "condition_operators." + typ + "." + o.Id
			n, kept := now[o.Id]
			switch {
			case !kept:
				c.add(path, true, "operator removed")
			case n.Operand != o.Operand:
				c.add(path, true, "operand changed from %t to %t", o.Operand, n.Operand)
			}
		}
	}
	for typ, ops := range cur {
		before := byID(old[typ], operatorID)
		for _, o := range ops {
			if _, existed := before[o.Id]; !existed {
				c.add("condition_operators."+typ+"."+o.Id, false, "operator added")
			}
		}
	}
}

func byID[T any](items []T, id func(T) string) map[string]T {
	out := make(map[string]T, len(items))
	for _, item := range items {
		out[id(item)] = item
	}
	return out
}
