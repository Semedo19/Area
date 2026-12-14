"""Planifie les tâches de plan_data.py et affiche la charge par membre.

Usage : python3 schedule.py

Règles (révision du 14/12, à M2) :
- les tâches de M1 et de M2 sont faites (DONE) : rien n'est planifié avant le 15/12 (REPLAN), ni le 18/01 ;
- 20 h par semaine pour chacun, sans week-end : les week-ends sont la réserve pour rattraper un retard ;
- Orion, Lucas, Thiago : 4 h par jour du lundi au vendredi, rien le 25/12 ni le 01/01 (fériés) ; Lucas et Thiago
  ne travaillent pas non plus les 24 et 31/12, Orion si (décidé le 14/12, sa marge est nulle) ;
- Guillaume : rien du jeudi au dimanche, 7 h le lundi, 7 h le mardi, 6 h le mercredi ;
- une personne enchaîne ses tâches une par une ; une dépendance entre deux personnes coûte un jour (revue et
  merge) ; à date égale, on prend d'abord une tâche marquée `first`, puis celle dont dépend la plus longue chaîne ;
- phases : M2, puis M3 Must, M3 Should, M3 Could. Les tâches faites (DONE) gardent leur date.
"""
import datetime as dt
import sys
from collections import defaultdict

sys.dont_write_bytecode = True
from plan_data import DONE, FIXED, MEMBERS, T  # noqa: E402

D0 = dt.date(2026, 11, 30)
END = dt.date(2027, 1, 18)
REPLAN = dt.date(2026, 12, 15)
M2_DAY, M3_DAY = dt.date(2026, 12, 14), dt.date(2027, 1, 18)
M2_START, M3_START = dt.date(2026, 12, 3), dt.date(2026, 12, 15)
OFF = {dt.date(2026, 12, 25), dt.date(2027, 1, 1)}
EVES = {dt.date(2026, 12, 24), dt.date(2026, 12, 31)}  # chômés pour Lucas et Thiago
DEADLINE = {"M1": dt.date(2026, 11, 30), "M2": dt.date(2026, 12, 13), "M3": dt.date(2027, 1, 15)}
PEOPLE = list(MEMBERS)

days = []
d = D0
while d <= END:
    days.append(d)
    d += dt.timedelta(days=1)
IDX = {d: i for i, d in enumerate(days)}


GUILLAUME_DAYS = {0: 7, 1: 7, 2: 6}  # lundi, mardi, mercredi : 20 h


def base_cap(p, d):
    """Heures de travail de p le jour d."""
    if d < REPLAN or d in (M2_DAY, M3_DAY) or d.weekday() >= 5:
        return 0
    if p == "G":
        return GUILLAUME_DAYS.get(d.weekday(), 0)
    if d in OFF or (d in EVES and p in ("L", "T")):
        return 0
    return 4


def owners(x):
    """« ALL » : les quatre membres ; sinon une ou plusieurs initiales, par exemple « OLT »."""
    return PEOPLE if x["who"] == "ALL" else list(x["who"])


cap = {p: [base_cap(p, d) for d in days] for p in PEOPLE}
CAP0 = {p: list(c) for p, c in cap.items()}
cursor = {p: 0 for p in PEOPLE}
task = {x["key"]: x for x in T}
for x in T:
    for dep in x["deps"]:
        assert dep in task, (x["key"], dep)


def allocate(p, start, h):
    i, left, first = start, h, None
    while left > 0:
        if i >= len(days):
            return first, len(days) - 1
        use = min(cap[p][i], left)
        if use > 0:
            first = i if first is None else first
            cap[p][i] -= use
            left -= use
        if left > 0:
            i += 1
    return first, i


# Tâches faites : elles gardent leur date. Puis les réunions à date fixe.
for k, day in DONE.items():
    task[k]["s"] = task[k]["e"] = IDX[dt.date.fromisoformat(day)]
for k, day in FIXED.items():
    x = task[k]
    i = IDX[dt.date.fromisoformat(day)]
    spans = [allocate(p, i, x["h"]) for p in owners(x)]
    x["s"], x["e"] = min(s for s, _ in spans), max(e for _, e in spans)


def earliest(x):
    lo = IDX[M2_START] if x["ms"] == "M2" else IDX[M3_START] if x["ms"] == "M3" else 0
    for dep in x["deps"]:
        y = task[dep]
        same = y["who"] == x["who"] and len(x["who"]) == 1
        lo = max(lo, y["e"] + (0 if same else 1))
    return lo


def phase(x):
    if x["ms"] != "M3":
        return x["ms"]
    return {"Must": "M3", "Should": "M3S", "Could": "M3C"}[x["moscow"]]


order = {k: i for i, k in enumerate(task)}
succ = defaultdict(list)
for x in T:
    for dep in x["deps"]:
        succ[dep].append(x["key"])
tail = {}


def tail_of(k):
    """Heures de travail sur la plus longue chaîne qui part de k."""
    if k not in tail:
        tail[k] = task[k]["h"] + max([tail_of(n) for n in succ[k]] or [0])
    return tail[k]


for ph in ["M1", "M2", "M3", "M3S", "M3C"]:
    todo = [x for x in T if phase(x) == ph and "s" not in x]
    while todo:
        ready = [x for x in todo if all("e" in task[d] for d in x["deps"])]
        if not ready:
            sys.exit(f"cycle ou dépendance vers une phase plus tardive : {[x['key'] for x in todo]}")

        def est(x):
            return max([earliest(x)] + [cursor[p] for p in owners(x)])

        x = min(ready, key=lambda y: (est(y), not y["first"], -tail_of(y["key"]), order[y["key"]]))
        start = est(x)
        spans = [allocate(p, start, x["h"]) for p in owners(x)]
        x["s"], x["e"] = min(s for s, _ in spans), max(e for _, e in spans)
        for p in owners(x):
            cursor[p] = x["e"]
        todo.remove(x)


def fmt(i):
    return days[i].strftime("%d/%m")


late = [x for x in T if x["key"] not in DONE and days[x["e"]] > DEADLINE[x["ms"]]]
# Une tâche à date fixe n'attend pas ses dépendances : on signale celles qui finissent après elle.
fixed_conflicts = [(k, d) for k in FIXED for d in task[k]["deps"] if task[d]["e"] > task[k]["s"]]

# Charge par membre et par période.
periods = [("M3 (15/12→15/01)", M3_START, DEADLINE["M3"], "M3")]
if __name__ == "__main__":
    for name, a, b, ms in periods:
        print(name)
        for p in PEOPLE:
            capacity = sum(CAP0[p][IDX[a]:IDX[b] + 1])
            planned = defaultdict(int)
            for x in T:
                if x["ms"] == ms and p in owners(x):
                    planned[x["moscow"]] += x["h"]
            tot = sum(planned.values())
            print(f"  {MEMBERS[p][0]:10} cap {capacity:3} h  planifié {tot:3} h  {dict(planned)}")
    print("\nDépendances qui finissent après leur tâche à date fixe :")
    for k, d in fixed_conflicts:
        print(f"  {k} ({fmt(task[k]['s'])}) attend {d} (fin {fmt(task[d]['e'])})")
    print("\nEn retard sur l'échéance de leur jalon :")
    for x in late:
        print(f"  {x['key']:4} {x['who']:3} {x['moscow']:6} fin {fmt(x['e'])}  {x['title'][:70]}")
    print("\nFin de la dernière tâche par membre et par case :")
    for p in PEOPLE:
        ends = {}
        for x in T:
            if x["key"] not in DONE and x["who"] == p:
                ends[phase(x)] = max(ends.get(phase(x), 0), x["e"])
        print(f"  {MEMBERS[p][0]:10}", {k: fmt(v) for k, v in ends.items()})
