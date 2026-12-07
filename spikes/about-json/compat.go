package catalog

import "fmt"

// Change est une différence entre deux versions du catalogue. Breaking signale une rupture : un workflow enregistré
// contre l'ancienne version pourrait ne plus être valide.
type Change struct {
	Path     string
	Breaking bool
	Reason   string
}

type located struct {
	service string
	kind    string // "action" ou "reaction"
	node    Node
}

func index(d Document) map[string]located {
	nodes := map[string]located{}
	for _, s := range d.Services {
		for _, n := range s.Actions {
			nodes[n.ID] = located{s.ID, "action", n}
		}
		for _, n := range s.Reactions {
			nodes[n.ID] = located{s.ID, "reaction", n}
		}
	}
	return nodes
}

// Compare liste les changements de contenu entre l'ancien et le nouveau catalogue. Les textes ne sont pas comparés :
// les modifier ne casse aucun workflow.
func Compare(old, cur Document) []Change {
	var changes []Change
	add := func(path string, breaking bool, format string, args ...any) {
		changes = append(changes, Change{path, breaking, fmt.Sprintf(format, args...)})
	}
	before, after := index(old), index(cur)
	for id, o := range before {
		n, kept := after[id]
		switch {
		case !kept && o.node.Deprecated:
			add(id, false, "retiré après sa dépréciation")
		case !kept:
			add(id, true, "retiré sans dépréciation")
		case n.kind != o.kind:
			add(id, true, "passé de %s à %s", o.kind, n.kind)
		default:
			compareNode(id, o.node, n.node, add)
		}
	}
	for id := range after {
		if _, existed := before[id]; !existed {
			add(id, false, "ajouté")
		}
	}
	compareServices(old, cur, add)
	compareLanguages(old.Languages, cur.Languages, add)
	compareOperators(old.ConditionOperators, cur.ConditionOperators, add)
	return changes
}

type adder func(path string, breaking bool, format string, args ...any)

func compareNode(id string, o, n Node, add adder) {
	if !o.Deprecated && n.Deprecated {
		add(id, false, "déprécié")
	}
	params := map[string]Param{}
	for _, p := range n.Params {
		params[p.ID] = p
	}
	for _, p := range o.Params {
		q, kept := params[p.ID]
		switch {
		case !kept:
			add(id+".params."+p.ID, true, "paramètre retiré")
		case q.Type != p.Type:
			add(id+".params."+p.ID, true, "type changé de %s à %s", p.Type, q.Type)
		case q.Required && !p.Required:
			add(id+".params."+p.ID, true, "paramètre devenu obligatoire")
		case !q.Required && p.Required:
			add(id+".params."+p.ID, false, "paramètre devenu facultatif")
		}
		delete(params, p.ID)
	}
	for pid, p := range params {
		add(id+".params."+pid, p.Required, "paramètre ajouté (obligatoire : %t)", p.Required)
	}
	outputs := map[string]Output{}
	for _, k := range n.Outputs {
		outputs[k.ID] = k
	}
	for _, k := range o.Outputs {
		m, kept := outputs[k.ID]
		switch {
		case !kept:
			add(id+".outputs."+k.ID, true, "clé publiée retirée")
		case m.Type != k.Type:
			add(id+".outputs."+k.ID, true, "type changé de %s à %s", k.Type, m.Type)
		case m.Optional && !k.Optional:
			add(id+".outputs."+k.ID, true, "clé devenue facultative")
		case !m.Optional && k.Optional:
			add(id+".outputs."+k.ID, false, "clé devenue obligatoire")
		}
		delete(outputs, k.ID)
	}
	for kid := range outputs {
		add(id+".outputs."+kid, false, "clé publiée ajoutée")
	}
}

func compareServices(old, cur Document, add adder) {
	subscription := map[string]string{}
	for _, s := range cur.Services {
		subscription[s.ID] = s.Subscription
	}
	for _, s := range old.Services {
		if now, kept := subscription[s.ID]; kept && now != s.Subscription {
			add(s.ID, true, "abonnement changé de %s à %s", s.Subscription, now)
		}
	}
}

func compareLanguages(old, cur []string, add adder) {
	have := map[string]bool{}
	for _, l := range cur {
		have[l] = true
	}
	for _, l := range old {
		if !have[l] {
			add("languages."+l, true, "langue retirée")
		}
	}
}

func compareOperators(old, cur map[string][]Operator, add adder) {
	for typ, ops := range cur {
		before := map[string]Operator{}
		for _, o := range old[typ] {
			before[o.ID] = o
		}
		for _, o := range ops {
			if _, existed := before[o.ID]; !existed {
				add("condition_operators."+typ+"."+o.ID, false, "opérateur ajouté")
			}
		}
	}
	for typ, ops := range old {
		now := map[string]Operator{}
		for _, o := range cur[typ] {
			now[o.ID] = o
		}
		for _, o := range ops {
			n, kept := now[o.ID]
			if !kept {
				add("condition_operators."+typ+"."+o.ID, true, "opérateur retiré")
			} else if n.Operand != o.Operand {
				add("condition_operators."+typ+"."+o.ID, true, "opérande changée")
			}
		}
	}
}

// Breaking renvoie les ruptures d'une liste de changements : la CI échoue s'il y en a une.
func Breaking(changes []Change) []Change {
	var out []Change
	for _, c := range changes {
		if c.Breaking {
			out = append(out, c)
		}
	}
	return out
}
