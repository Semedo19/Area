"""Génère planning/board-project.md depuis le gabarit et le planning.

Usage : python3 gen_md.py board-template.md [--state issues-<owner>-<repo>.json] > ../board-project.md
Avec --state, les numéros d'issue créés par create_issues.py remplacent les clés.
"""
import argparse
import datetime as dt
import json
import sys

sys.dont_write_bytecode = True
import schedule as s  # noqa: E402
from plan_data import EPICS, EXISTING, MEMBERS  # noqa: E402

NAME = {k: v[0] for k, v in MEMBERS.items()}
NAME["ALL"] = "Tous"


def who(x):
    if x["who"] == "ALL":
        return NAME["ALL"]
    return ", ".join(NAME[c] for c in x["who"])


def span(x):
    if x["key"] in s.DONE:
        return "fait"
    if x["s"] is None or s.days[x["e"]] > s.DEADLINE[x["ms"]]:
        return "**ne tient pas**"
    a, b = s.fmt(x["s"]), s.fmt(x["e"])
    return a if a == b else f"{a} → {b}"


def deps(x):
    return ", ".join(f"{d} ({issue(d)})" if d in NUM else d for d in x["deps"]) or "—"


ARGS = argparse.ArgumentParser(description=__doc__.splitlines()[0])
ARGS.add_argument("template")
ARGS.add_argument("--state", help="fichier d'état écrit par create_issues.py")
OPTS = ARGS.parse_args()
if OPTS.state:
    NUM = {k: v for k, v in json.load(open(OPTS.state)).items() if not k.startswith("_")}
else:
    NUM = dict(EXISTING)


def issue(key):
    return f"#{NUM[key]}" if key in NUM else "—"


def capacity_table():
    rows = ["| Membre | Capacité M2 | Planifié M2 | Capacité M3 | Must M3 | Should M3 | Could M3 | Total M3 |",
            "|---|---|---|---|---|---|---|---|"]
    a2, b2 = s.IDX[s.M2_START], s.IDX[s.DEADLINE["M2"]]
    a3, b3 = s.IDX[s.M3_START], s.IDX[s.DEADLINE["M3"]]
    for p in s.PEOPLE:
        c2 = sum(s.CAP0[p][a2:b2 + 1])
        c3 = sum(s.CAP0[p][a3:b3 + 1])
        mine = [x for x in s.T if p in s.owners(x)]
        m2 = sum(x["h"] for x in mine if x["ms"] == "M2")
        m3 = {c: sum(x["h"] for x in mine if x["ms"] == "M3" and x["moscow"] == c) for c in ("Must", "Should", "Could")}
        tot = sum(m3.values())
        flag = " ⚠" if tot > c3 else ""
        rows.append(f"| {NAME[p]} | {c2} h | {m2} h | {c3} h | {m3['Must']} h | {m3['Should']} h | {m3['Could']} h | **{tot} h**{flag} |")
    return "\n".join(rows)


def epics_table():
    rows = ["| Épopée | Porteur | Issue | Tâches | Heures |", "|---|---|---|---|---|"]
    for k, (title, owner, num, _) in EPICS.items():
        ts = [x for x in s.T if x["epic"] == k]
        rows.append(f"| {k} {title} | {NAME[owner]} | {issue(k) if k in NUM else ('#' + str(num) if num and not OPTS.state else 'à créer')} | {len(ts)} | {sum(x['h'] for x in ts)} h |")
    return "\n".join(rows)


def tasks_tables():
    out = []
    for k, (title, owner, num, desc) in EPICS.items():
        rank = {"M1": 0, "M2": 1, "M3": 2}
        ts = sorted([x for x in s.T if x["epic"] == k],
                    key=lambda x: (rank[x["ms"]], x["s"] is None or s.days[x["e"]] > s.DEADLINE[x["ms"]], x["s"] or 0))
        out.append(f"### {k}. {title}\n\n{desc} Porteur : {NAME[owner]}.\n")
        out.append("| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |")
        out.append("|---|---|---|---|---|---|---|---|---|")
        for x in ts:
            key = x["key"] + (f" ({issue(x['key'])})" if x["key"] in NUM else "")
            out.append(f"| {key} | {x['title']} | {who(x)} | {x['h']} | {x['ms']} | {x['moscow']} | {span(x)} | {deps(x)} | {x['done']} |")
        out.append("")
    return "\n".join(out)


def deferred_list():
    keys = ["W5", "S3", "N5", "H1", "X6", "K2", "K3", "SS1", "F11", "DP1"]
    return "\n".join(f"| {k} | {s.task[k]['title']} | {who(s.task[k])} | {span(s.task[k])} |" for k in keys)


def overflow_table():
    feats = {}
    for x in s.T:
        if x["moscow"] in ("Should", "Could") and x["feat"]:
            feats.setdefault(x["feat"], []).append(x)
    feats["Plus de 10 A + R"] = [s.task["V10"]]
    feats["3e langue"] = [s.task["MB8"]]
    rows = ["| Feature | Case | Porteur | Heures | Planifiées avant le 15/01 | Tâches qui ne tiennent pas |",
            "|---|---|---|---|---|---|"]
    for f, xs in feats.items():
        fit = [x for x in xs if x["s"] is not None and s.days[x["e"]] <= s.DEADLINE["M3"]]
        miss = [x["key"] for x in xs if x not in fit]
        rows.append(f"| {f} | {xs[0]['moscow']} | {who(xs[0])} | {sum(x['h'] for x in xs)} h | "
                    f"{sum(x['h'] for x in fit)} h | {', '.join(miss) or '—'} |")
    return "\n".join(rows)


def must_end():
    rows = []
    for p in s.PEOPLE:
        e = max(x["e"] for x in s.T if x["who"] == p and x["moscow"] == "Must" and x["key"] not in s.DONE)
        rows.append(f"{NAME[p]} {s.fmt(e)}")
    return ", ".join(rows)


if __name__ == "__main__":
    tpl = open(OPTS.template).read()
    total = sum(x["h"] * (4 if x["who"] == "ALL" else 1) for x in s.T)
    md = (tpl.replace("{CAPACITY}", capacity_table())
             .replace("{EPICS}", epics_table())
             .replace("{TASKS}", tasks_tables())
             .replace("{DEFERRED}", deferred_list())
             .replace("{OVERFLOW}", overflow_table())
             .replace("{MUST_END}", must_end())
             .replace("{N_TASKS}", str(len(s.T)))
             .replace("{TOTAL_H}", str(total)))
    sys.stdout.write(md)
