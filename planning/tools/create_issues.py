"""Crée dans un dépôt GitHub les épopées et les tâches du découpage, avec leur Project.

Par défaut : simulation. Les vérifications (lecture seule) tournent, rien n'est créé.
Avec --apply : crée labels, milestones, champs du Project manquants, issues, sous-issues,
relations « blocked by », puis remplit les champs du Project. Les champs d'issue définis par
l'organisation (Start date, Target date chez EpitechPGE3-2026) sont remplis sur l'issue.

Reprise : les numéros créés sont gardés dans le fichier d'état. Relancer la même commande
reprend là où elle s'est arrêtée, sans créer de doublon.

Avec --sync : ne crée rien, aligne les issues existantes sur le plan après une replanification.
Assignés, jalon et corps des issues générées par ce script, relations « blocked by » entre issues du
plan, dates, estimation, taille et case MoSCoW. Le statut des cartes n'est jamais touché, ni les
issues réutilisées (--reuse), ni les relations ajoutées à la main vers des issues hors du plan.

Exemple :
    python3 create_issues.py --repo ORG/NOUVEAU-DEPOT --project 12
    python3 create_issues.py --repo ORG/NOUVEAU-DEPOT --project 12 --apply
    python3 create_issues.py --repo ORG/DEPOT --project 12 --sync           # simulation de la synchro
    python3 create_issues.py --repo ORG/DEPOT --project 12 --sync --apply
"""
import argparse
import json
from collections import defaultdict
import os
import subprocess
import sys
import time

sys.dont_write_bytecode = True
import schedule as s  # noqa: E402
from plan_data import EPICS, MEMBERS  # noqa: E402

MILESTONES = {
    "M1": ("M1 — Plan", "2026-11-30",
           "3 docs de sélection techno (front, back, persistance), features additionnelles retenues et justifiées, "
           "une question d'architecture par membre, découpage complet des tâches, méthode de gestion de projet."),
    "M2": ("M2 — MVP", "2026-12-14",
           "Déploiement reproductible, workflow de bout en bout (1 trigger, ≥ 2 réactions, 1 condition), "
           "CI lint + tests + build, OpenAPI servie, première doc d'architecture, ≥ 1/3 du catalogue observable, "
           "plan mis à jour."),
    "M3": ("M3 — Final", "2027-01-18",
           "Produit complet, README et HOWTOCONTRIBUTE à jour, audit d'accessibilité, planning réel, post-mortem, "
           "démo live (workflow ≥ 4 réactions) et défense technique."),
}

# Les conventions de labels de l'équipe : nom -> (couleur, description).
LABELS = {
    "type:feat": ("1D76DB", "Nouvelle fonctionnalité"),
    "type:fix": ("1D76DB", "Correction"),
    "type:refactor": ("1D76DB", "Restructuration sans changement de comportement"),
    "type:test": ("1D76DB", "Ajout ou correction de tests"),
    "type:docs": ("1D76DB", "Doc livrable, ADR, README"),
    "type:chore": ("1D76DB", "Outillage, dépendances, config"),
    "type:ci": ("1D76DB", "Pipeline CI/CD"),
    "type:spike": ("1D76DB", "Exploration timeboxée (bootstrap)"),
    "zone:server": ("0E8A16", "Serveur : API, moteur, hooks, connecteurs"),
    "zone:web": ("0E8A16", "Client web, builder inclus"),
    "zone:mobile": ("0E8A16", "Client Android"),
    "zone:deploy": ("0E8A16", "Docker Compose, Dockerfiles"),
    "zone:api": ("0E8A16", "Contrat OpenAPI"),
    "zone:docs": ("0E8A16", "Documentation livrable"),
    "zone:ci": ("0E8A16", "Configuration CI"),
    "zone:spikes": ("0E8A16", "Spikes du bootstrap"),
    "zone:decision": ("0E8A16", "Matrices et recommandation de stack"),
    "zone:planning": ("0E8A16", "WBS, MoSCoW, kanban, post-mortem"),
    "domain:auth": ("5319E7", "Compte, confirmation, login local, OIDC"),
    "domain:services": ("5319E7", "Connecteurs, Subscription, OAuth2, jetons délégués"),
    "domain:workflow": ("5319E7", "Modèle, nœuds, condition, key paths, runs"),
    "domain:hooks": ("5319E7", "Détection, planification, déduplication"),
    "domain:catalogue": ("5319E7", "Endpoint de découverte (about.json)"),
    "domain:i18n": ("5319E7", "Au moins 2 langues sur tout le parcours"),
    "domain:a11y": ("5319E7", "WCAG AA, audit"),
    "domain:security": ("5319E7", "Sécurité de base, hors features SEC"),
    "needs-decision": ("FBCA04", "Bloqué par un choix d'architecture non tranché : ADR"),
    "contract": ("B60205", "Touche OpenAPI, catalogue ou schéma BDD : PR dédiée"),
    "external": ("6A737D", "Dépend d'un tiers (app OAuth, quota, service instable)"),
}
for _feat in ["ENG-ADR", "ENG-ASYNC", "ENG-EXT", "ENG-RETRY", "ENG-ADMIN", "SEC-CRYPTO", "SEC-DEPS",
              "SEC-GDPR", "SYS-HEALTH", "SYS-SECRETS", "SYS-BACKUP"]:
    LABELS[_feat] = ("C2E0C6", "Feature additionnelle retenue")

STATUS_OPTIONS = ["To do", "Doing", "Need review", "Blocked", "Done"]
# Champs personnalisés : nom -> (type, options)
FIELDS = {
    "Estimation (h)": ("NUMBER", None),
    "Size": ("SINGLE_SELECT", ["XS", "S", "M", "L", "XL"]),
    "Start date": ("DATE", None),
    "Target date": ("DATE", None),
    "MoSCoW": ("SINGLE_SELECT", ["Must", "Should", "Could", "Won't"]),
}

parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
parser.add_argument("--repo", required=True, help="dépôt cible, OWNER/NOM")
parser.add_argument("--project", required=True, help="numéro du GitHub Project")
parser.add_argument("--project-owner", help="propriétaire du Project (par défaut : celui du dépôt)")
parser.add_argument("--apply", action="store_true", help="exécuter pour de vrai")
parser.add_argument("--with-m1", action="store_true", help="créer aussi les tâches du jalon M1 (épopée E0)")
parser.add_argument("--reuse", action="append", default=[], metavar="CLE=NUMERO",
                    help="réutiliser une issue existante pour une clé (ex. E1=44), répétable")
parser.add_argument("--state", help="fichier d'état (par défaut : issues-<owner>-<nom>.json)")
parser.add_argument("--pause", type=float, default=3.0, help="secondes entre deux écritures (défaut : 3)")
parser.add_argument("--sync", action="store_true", help="aligner les issues existantes sur le plan, sans rien créer")
ARGS = parser.parse_args()

REPO = ARGS.repo
OWNER = ARGS.project_owner or REPO.split("/")[0]
STATE = ARGS.state or f"issues-{REPO.replace('/', '-')}.json"
APPLY = ARGS.apply
REUSED = {}
for item in ARGS.reuse:
    key, num = item.split("=")
    REUSED[key] = int(num)

state = json.load(open(STATE)) if os.path.exists(STATE) else {}
state.update({k: v for k, v in REUSED.items() if k not in state})
writes = 0


def gh(*args, parse=False, read=False, check=True):
    """Appelle gh. Les écritures ne partent qu'avec --apply ; les lectures tournent toujours."""
    global writes
    if not read:
        writes += 1
        if not APPLY:
            return {} if parse else "0"
    for attempt in range(6):
        res = subprocess.run(["gh", *args], capture_output=True, text=True)
        if res.returncode == 0:
            break
        err = res.stderr.lower()
        if "rate limit" not in err and "abuse" not in err:
            if not check:
                return None
            sys.exit(f"échec de : gh {' '.join(args[:5])}…\n{res.stderr}")
        wait = 60 * 2 ** attempt
        print(f"limite de débit GitHub, pause de {wait} s", flush=True)
        time.sleep(wait)
    else:
        sys.exit("limite de débit persistante : relance plus tard la même commande, elle reprendra")
    if not read:
        time.sleep(ARGS.pause)
    out = res.stdout.strip()
    return json.loads(out) if parse else out


def save():
    if APPLY:
        with open(STATE, "w") as f:
            json.dump(state, f, indent=1)


def people(code):
    """« ALL » ou une ou plusieurs initiales (« OLT »)."""
    return list(MEMBERS) if code == "ALL" else list(code)


def logins(code):
    return [MEMBERS[p][1] for p in people(code)]


def size(h):
    return "XS" if h <= 1 else "S" if h <= 2 else "M" if h <= 4 else "L" if h <= 6 else "XL"


def ref(key):
    return f"#{state[key]}" if state.get(key) else f"`{key}`"


def selected_tasks():
    keep = [x for x in s.T if ARGS.with_m1 or ARGS.sync or x["ms"] != "M1"]
    keys = {x["key"] for x in keep}
    for x in keep:
        x["deps"] = [d for d in x["deps"] if d in keys]
    # Ordre de création : une dépendance existe toujours avant la tâche qui l'attend.
    done, out = set(), []
    while len(out) < len(keep):
        x = next(x for x in keep if x["key"] not in done and all(d in done for d in x["deps"]))
        out.append(x)
        done.add(x["key"])
    return out


TASKS = selected_tasks()
EPIC_KEYS = [k for k in EPICS if any(x["epic"] == k for x in TASKS)]


def task_body(x):
    deps = "\n".join(f"- {ref(d)} {s.task[d]['title']}" for d in x["deps"]) or "- aucune"
    who = ", ".join(MEMBERS[p][0] for p in people(x["who"]))
    start = s.fmt(x["s"]) if x["s"] is not None else "—"
    return f"""Épopée : {ref(x['epic'])}. Tâche `{x['key']}` du découpage (`planning/board-project.md`).

## Quoi
{x['title']}

## Terminé quand
- {x['done']}
- PR relue et approuvée par un autre membre, CI verte

## Dépend de
{deps}

## Planning
Porteur : {who} · estimation {x['h']} h · prévu du {start} au {s.fmt(x['e'])} · {x['moscow']}
"""


def epic_body(k):
    return f"""{EPICS[k][3]}

Épopée du découpage (`planning/board-project.md`, section 10). Ses tâches sont les sous-issues.

## Terminé quand
Toutes les sous-issues sont fermées.
"""


# ------------------------------------------------------------------ champs d'issue
# Une organisation peut définir des champs d'issue (Start date, Target date, Priority…). Le Project les
# affiche, mais ils appartiennent à l'issue : `gh project item-edit` les refuse, il faut setIssueFieldValue.
ISSUE_FIELDS_QUERY = """query($o: String!) { organization(login: $o) { issueFields(first: 50) { nodes {
  __typename
  ... on IssueFieldDate { id name }
  ... on IssueFieldNumber { id name }
  ... on IssueFieldText { id name }
  ... on IssueFieldSingleSelect { id name options { id name } }
} } } }"""
ISSUE_FIELD_TYPE = {"date": "IssueFieldDate", "number": "IssueFieldNumber", "select": "IssueFieldSingleSelect"}
KIND = {"DATE": "date", "NUMBER": "number", "SINGLE_SELECT": "select"}
ISSUE_FIELDS = {}


def org_issue_fields():
    """Champs d'issue de l'organisation du dépôt : nom -> id, type, options. Vide pour un compte personnel."""
    data = gh("api", "graphql", "-f", f"query={ISSUE_FIELDS_QUERY}", "-f", f"o={REPO.split('/')[0]}",
              read=True, parse=True, check=False) or {}
    org = (data.get("data") or {}).get("organization") or {}
    nodes = (org.get("issueFields") or {}).get("nodes") or []
    return {n["name"]: {"id": n["id"], "type": n["__typename"],
                        "options": {o["name"]: o["id"] for o in n.get("options", [])}}
            for n in nodes if n.get("name")}


def issue_field_input(name, kind, value):
    """Une entrée IssueFieldCreateOrUpdateInput, écrite en littéral GraphQL (ids et dates sans guillemets)."""
    f = ISSUE_FIELDS[name]
    if kind == "select":
        return f'{{fieldId: "{f["id"]}", singleSelectOptionId: "{f["options"][value]}"}}'
    if kind == "number":
        return f'{{fieldId: "{f["id"]}", numberValue: {float(value)}}}'
    return f'{{fieldId: "{f["id"]}", dateValue: "{value}"}}'


def set_issue_fields_mutation(inputs):
    return ("mutation($id: ID!) { setIssueFieldValue(input: {issueId: $id, issueFields: ["
            + ", ".join(inputs) + "]}) { clientMutationId } }")


# ------------------------------------------------------------------ vérifications
def preflight():
    """Tout ce qui peut faire échouer la création, vérifié avant la première écriture."""
    problems, todo = [], []
    ISSUE_FIELDS.update(org_issue_fields())
    if gh("repo", "view", REPO, "--json", "name", read=True, check=False) is None:
        sys.exit(f"dépôt introuvable ou inaccessible : {REPO}")
    for code, (name, login) in MEMBERS.items():
        if gh("api", f"repos/{REPO}/collaborators/{login}", "--silent", read=True, check=False) is None:
            problems.append(f"{name} ({login}) n'est pas collaborateur de {REPO} : impossible de lui assigner des issues")
    project = gh("project", "view", ARGS.project, "--owner", OWNER, "--format", "json", read=True, parse=True, check=False)
    if project is None:
        sys.exit(f"Project {OWNER}/{ARGS.project} introuvable. Vérifie le numéro, et que gh a le droit "
                 "`project` : gh auth refresh -s project")
    fields = {f["name"]: f for f in gh("project", "field-list", ARGS.project, "--owner", OWNER,
                                       "--format", "json", read=True, parse=True)["fields"]}
    status = [o["name"] for o in fields.get("Status", {}).get("options", [])]
    missing = [o for o in STATUS_OPTIONS if o not in status]
    if missing:
        problems.append(f"le champ Status du Project n'a pas les options {missing} : ajoute-les dans les réglages "
                        "du Project (Settings → Status)")
    on_issue = []
    for name, (kind, options) in FIELDS.items():
        if name in ISSUE_FIELDS:
            f = ISSUE_FIELDS[name]
            if f["type"] != ISSUE_FIELD_TYPE[KIND[kind]]:
                problems.append(f"« {name} » est un champ d'issue de l'organisation de type {f['type']}, "
                                f"le script attend {kind}")
            elif options and [o for o in options if o not in f["options"]]:
                lack = [o for o in options if o not in f["options"]]
                problems.append(f"le champ d'issue « {name} » de l'organisation n'a pas les options {lack}")
            else:
                on_issue.append(name)
        elif name not in fields:
            todo.append(f"champ « {name} » ({kind}) à créer dans le Project")
        elif options:
            have = [o["name"] for o in fields[name].get("options", [])]
            lack = [o for o in options if o not in have]
            if lack:
                problems.append(f"le champ « {name} » n'a pas les options {lack} : ajoute-les dans le Project")
    if on_issue:
        todo.append(f"champs d'issue de l'organisation, remplis sur chaque issue : {', '.join(on_issue)}")
    labels = set(gh("label", "list", "--repo", REPO, "--limit", "300", "--json", "name", "--jq", ".[].name",
                    read=True).splitlines())
    new_labels = [lab for lab in LABELS if lab not in labels]
    if new_labels:
        todo.append(f"{len(new_labels)} labels à créer")
    titles = set(gh("api", f"repos/{REPO}/milestones?state=all", "--jq", ".[].title", read=True).splitlines())
    used = {x["ms"] for x in TASKS}
    new_ms = [m for m in used if MILESTONES[m][0] not in titles]
    if new_ms:
        todo.append(f"milestones à créer : {', '.join(MILESTONES[m][0] for m in sorted(new_ms))}")
    for key, num in REUSED.items():
        if gh("api", f"repos/{REPO}/issues/{num}", "--silent", read=True, check=False) is None:
            problems.append(f"--reuse {key}={num} : l'issue #{num} n'existe pas dans {REPO}")
    return problems, todo, project["id"], new_labels, new_ms


def create_issue(key, title, body, labels, ms, assignees):
    if state.get(key):
        return
    path = f".body-{key}.md"
    with open(path, "w") as f:
        f.write(body)
    args = ["issue", "create", "--repo", REPO, "--title", title, "--body-file", path,
            "--milestone", MILESTONES[ms][0]]
    for lab in labels:
        args += ["--label", lab]
    for a in assignees:
        args += ["--assignee", a]
    url = gh(*args)
    os.remove(path)
    if APPLY:
        state[key] = int(url.rsplit("/", 1)[-1])
        save()


def main():
    problems, todo, project_id, new_labels, new_ms = preflight()
    print(f"Cible : {REPO}, Project {OWNER}/{ARGS.project}, état dans {STATE}")
    for line in todo:
        print(f"  à faire : {line}")
    if problems:
        print("\nÀ corriger avant de lancer :")
        for p in problems:
            print(f"  - {p}")
        sys.exit(1)

    # 1. Labels, milestones, champs du Project
    for lab in new_labels:
        color, desc = LABELS[lab]
        gh("label", "create", lab, "--repo", REPO, "--color", color, "--description", desc)
    for m in new_ms:
        title, due, desc = MILESTONES[m]
        # Midi UTC : une échéance à minuit UTC s'affiche la veille sur GitHub (constaté sur Semedo19/Area).
        gh("api", "-X", "POST", f"repos/{REPO}/milestones", "-f", f"title={title}",
           "-f", f"due_on={due}T12:00:00Z", "-f", f"description={desc}")
    existing = {f["name"] for f in gh("project", "field-list", ARGS.project, "--owner", OWNER,
                                      "--format", "json", read=True, parse=True)["fields"]}
    for name, (kind, options) in FIELDS.items():
        if name not in existing and name not in ISSUE_FIELDS:
            extra = ["--single-select-options", ",".join(options)] if options else []
            gh("project", "field-create", ARGS.project, "--owner", OWNER, "--name", name, "--data-type", kind, *extra)

    # 2. Épopées, puis tâches
    for k in EPIC_KEYS:
        title, owner, _, _ = EPICS[k]
        ts = [x for x in TASKS if x["epic"] == k]
        ms = max(ts, key=lambda x: x["e"])["ms"]
        zones = sorted({lab for x in ts for lab in x["labels"] if lab.startswith("zone:")})[:3]
        create_issue(k, title, epic_body(k), zones, ms, logins(owner))
    for x in TASKS:
        labels = list(x["labels"]) + ([x["feat"]] if x["feat"] else [])
        create_issue(x["key"], x["title"], task_body(x), labels, x["ms"], logins(x["who"]))

    # 3. Sous-issues et relations « blocked by »
    ids = {}

    def issue_id(key):
        if not APPLY:  # simulation : l'issue n'existe pas encore
            return "0"
        if key not in ids:
            ids[key] = gh("api", f"repos/{REPO}/issues/{state[key]}", "--jq", ".id", read=True)
        return ids[key]

    links = state.setdefault("_links", [])
    for x in TASKS:
        tag = f"sub:{x['epic']}:{x['key']}"
        if x["key"] not in REUSED and tag not in links:
            gh("api", "-X", "POST", f"repos/{REPO}/issues/{ref(x['epic'])[1:]}/sub_issues",
               "-F", f"sub_issue_id={issue_id(x['key'])}")
            links.append(tag)
            save()
        for d in x["deps"]:
            tag = f"dep:{x['key']}:{d}"
            if tag not in links:
                gh("api", "-X", "POST", f"repos/{REPO}/issues/{ref(x['key'])[1:]}/dependencies/blocked_by",
                   "-F", f"issue_id={issue_id(d)}")
                links.append(tag)
                save()

    # 4. Champs du Project
    fields = {f["name"]: f for f in gh("project", "field-list", ARGS.project, "--owner", OWNER,
                                       "--format", "json", read=True, parse=True)["fields"]}

    def option(name, value):
        if name not in fields:  # simulation : le champ n'est pas encore créé
            return "0"
        return next(o["id"] for o in fields[name]["options"] if o["name"] == value)

    def field_id(name):
        return fields[name]["id"] if name in fields else "0"

    def project_field_args(name, kind, value):
        if kind == "select":
            flag = ["--single-select-option-id", option(name, value)]
        elif kind == "number":
            flag = ["--number", str(value)]
        else:
            flag = ["--date", value]
        return ["--field-id", field_id(name), *flag]

    def node_id(key):
        if not APPLY:
            return "0"
        return gh("api", f"repos/{REPO}/issues/{state[key]}", "--jq", ".node_id", read=True)

    filled = state.setdefault("_fields", [])
    targets = [(k, None) for k in EPIC_KEYS] + [(x["key"], x) for x in TASKS]
    for key, x in targets:
        if key in filled:
            continue
        item = gh("project", "item-add", ARGS.project, "--owner", OWNER, "--url",
                  f"https://github.com/{REPO}/issues/{state.get(key, 0)}", "--format", "json", "--jq", ".id")
        if x is None:
            ts = [y for y in TASKS if y["epic"] == key]
            start = min(y["s"] for y in ts if y["s"] is not None)
            end, h, moscow = max(y["e"] for y in ts), None, None
        else:
            start, end, h, moscow = x["s"], x["e"], x["h"], x["moscow"]
        values = []  # (champ, type, valeur)
        if key not in REUSED:
            values.append(("Status", "select", "To do"))
        if start is not None:
            values.append(("Start date", "date", s.days[start].isoformat()))
        values.append(("Target date", "date", s.days[end].isoformat()))
        if h:
            values += [("Estimation (h)", "number", h), ("Size", "select", size(h))]
        if moscow:
            values.append(("MoSCoW", "select", moscow))
        on_issue = []
        for name, kind, value in values:
            if name in ISSUE_FIELDS:
                on_issue.append(issue_field_input(name, kind, value))
            else:
                gh("project", "item-edit", "--id", item, "--project-id", project_id,
                   *project_field_args(name, kind, value))
        if on_issue:
            gh("api", "graphql", "-f", f"query={set_issue_fields_mutation(on_issue)}", "-f", f"id={node_id(key)}")
        filled.append(key)
        save()

    created = len([k for k in EPIC_KEYS if k not in REUSED]) + len([x for x in TASKS if x["key"] not in REUSED])
    minutes = round(writes * (ARGS.pause + 1) / 60)
    if APPLY:
        print(f"\nTerminé : {created} issues, {writes} écritures. Numéros dans {STATE}.")
        print(f"Doc à jour : python3 gen_md.py board-template.md --state {STATE} > ../board-project.md")
    else:
        print(f"\nSimulation : {created} issues à créer, {writes} écritures, environ {minutes} min "
              "hors pauses imposées par GitHub. Rien n'a été envoyé. Ajoute --apply pour lancer.")


# ------------------------------------------------------------------ synchronisation
MARKER = "du découpage (`planning/board-project.md`"


def norm(text):
    return (text or "").replace("\r\n", "\n").strip()


def epic_milestone(k):
    return max((x for x in TASKS if x["epic"] == k), key=lambda x: x["e"])["ms"]


def wanted_dates(key):
    x = s.task.get(key)
    if x is None:
        ts = [y for y in TASKS if y["epic"] == key and y["key"] not in s.DONE] or [y for y in TASKS if y["epic"] == key]
        return s.days[min(y["s"] for y in ts if y["s"] is not None)].isoformat(), s.days[max(y["e"] for y in ts)].isoformat()
    start = s.days[x["s"]].isoformat() if x["s"] is not None else None
    return start, s.days[x["e"]].isoformat()


def current_dates(keys):
    """Dates actuelles (champs d'issue de l'organisation), lues par lots de 40."""
    out = {}
    name = REPO.split("/")
    for i in range(0, len(keys), 40):
        part = keys[i:i + 40]
        body = " ".join(f"k{j}: issue(number: {state[k]}) {{ issueFieldValues(first: 10) {{ nodes {{ "
                        f"... on IssueFieldDateValue {{ value field {{ ... on IssueFieldDate {{ name }} }} }} }} }} }}"
                        for j, k in enumerate(part))
        q = f'{{ repository(owner: "{name[0]}", name: "{name[1]}") {{ {body} }} }}'
        data = gh("api", "graphql", "-f", f"query={q}", parse=True, read=True)["data"]["repository"]
        for j, k in enumerate(part):
            out[k] = {n["field"]["name"]: n["value"] for n in data[f"k{j}"]["issueFieldValues"]["nodes"] if n}
    return out


def sync():
    problems, _, project_id, _, _ = preflight()
    print(f"Synchronisation : {REPO}, Project {OWNER}/{ARGS.project}, état dans {STATE}")
    if problems:
        print("\nÀ corriger avant de lancer :")
        for p in problems:
            print(f"  - {p}")
        sys.exit(1)
    # Une épopée sans issue dont toutes les tâches sont faites (E0, le rendu M1) n'a rien à synchroniser.
    open_epics = [k for k in EPIC_KEYS
                  if state.get(k) or any(x["key"] not in s.DONE for x in TASKS if x["epic"] == k)]
    keys = open_epics + [x["key"] for x in TASKS if x["key"] not in s.DONE]
    missing = [k for k in keys if not state.get(k)]
    if missing:
        sys.exit(f"issues absentes du fichier d'état : {missing}. Crée-les d'abord (sans --sync).")
    counts = defaultdict(int)
    milestones = {m["title"]: m["number"] for m in
                  gh("api", f"repos/{REPO}/milestones?state=all&per_page=100", parse=True, read=True)}

    # 1. Assignés, jalon et corps des issues générées par le script
    for key in keys:
        issue = gh("api", f"repos/{REPO}/issues/{state[key]}", parse=True, read=True)
        if MARKER not in (issue.get("body") or "") or key in REUSED:
            continue
        x = s.task.get(key)
        who, ms = (EPICS[key][1], epic_milestone(key)) if x is None else (x["who"], x["ms"])
        body = epic_body(key) if x is None else task_body(x)
        patch = {}
        if sorted(a["login"] for a in issue["assignees"]) != sorted(logins(who)):
            patch["assignees"] = logins(who)
            counts["assignés"] += 1
        if (issue.get("milestone") or {}).get("title") != MILESTONES[ms][0]:
            patch["milestone"] = milestones[MILESTONES[ms][0]]
            counts["jalon"] += 1
        if norm(issue.get("body")) != norm(body):
            patch["body"] = body
            counts["corps"] += 1
        if patch:
            path = f".patch-{key}.json"
            with open(path, "w") as f:
                json.dump(patch, f, ensure_ascii=False)
            gh("api", "-X", "PATCH", f"repos/{REPO}/issues/{state[key]}", "--input", path, "--silent")
            os.remove(path)

    # 2. Relations « blocked by » entre issues du plan
    plan_numbers = {v for k, v in state.items() if not k.startswith("_")}
    ids = {}

    def issue_id(key):
        if key not in ids:
            ids[key] = gh("api", f"repos/{REPO}/issues/{state[key]}", "--jq", ".id", read=True)
        return ids[key]

    for x in TASKS:
        if x["key"] in s.DONE:
            continue
        have = {i["number"]: i["id"] for i in gh("api", f"repos/{REPO}/issues/{state[x['key']]}/dependencies/blocked_by",
                                                   parse=True, read=True)}
        want = {state[d]: d for d in x["deps"]}
        for n, d in want.items():
            if n not in have:
                gh("api", "-X", "POST", f"repos/{REPO}/issues/{state[x['key']]}/dependencies/blocked_by",
                   "-F", f"issue_id={issue_id(d)}", "--silent")
                counts["dépendance ajoutée"] += 1
        for n, iid in have.items():
            if n in plan_numbers and n not in want:
                gh("api", "-X", "DELETE", f"repos/{REPO}/issues/{state[x['key']]}/dependencies/blocked_by/{iid}",
                   "--silent")
                counts["dépendance retirée"] += 1

    # 3. Dates (champs d'issue de l'organisation ou du Project)
    fields = {f["name"]: f for f in gh("project", "field-list", ARGS.project, "--owner", OWNER,
                                       "--format", "json", read=True, parse=True)["fields"]}
    items = {it["content"].get("number"): it for it in
             gh("project", "item-list", ARGS.project, "--owner", OWNER, "--limit", "1000", "--format", "json",
                read=True, parse=True)["items"] if it["content"].get("type") == "Issue"}
    dates = current_dates(keys) if ISSUE_FIELDS else {}
    for key in keys:
        start, end = wanted_dates(key)
        item = items.get(state[key], {})
        have = dates.get(key) if ISSUE_FIELDS else {"Start date": item.get("start date"), "Target date": item.get("target date")}
        changes = [(n, v) for n, v in (("Start date", start), ("Target date", end)) if v and (have or {}).get(n) != v]
        if not changes:
            continue
        counts["dates"] += 1
        on_issue = [issue_field_input(n, "date", v) for n, v in changes if n in ISSUE_FIELDS]
        if on_issue:
            nid = gh("api", f"repos/{REPO}/issues/{state[key]}", "--jq", ".node_id", read=True)
            gh("api", "graphql", "-f", f"query={set_issue_fields_mutation(on_issue)}", "-f", f"id={nid}", "--silent")
        for n, v in changes:
            if n not in ISSUE_FIELDS:
                gh("project", "item-edit", "--id", item["id"], "--project-id", project_id,
                   "--field-id", fields[n]["id"], "--date", v)

    # 4. Estimation, taille et case MoSCoW (champs du Project)
    for x in TASKS:
        if x["key"] in s.DONE or state[x["key"]] not in items:
            continue
        item = items[state[x["key"]]]
        for name, key, value, kind in (("Estimation (h)", "estimation (h)", x["h"], "number"),
                                       ("Size", "size", size(x["h"]), "select"),
                                       ("MoSCoW", "moSCoW", x["moscow"], "select")):
            if item.get(key) == value:
                continue
            counts[name] += 1
            if kind == "number":
                flag = ["--number", str(value)]
            else:
                flag = ["--single-select-option-id", next(o["id"] for o in fields[name]["options"] if o["name"] == value)]
            gh("project", "item-edit", "--id", item["id"], "--project-id", project_id,
               "--field-id", fields[name]["id"], *flag)

    summary = ", ".join(f"{n} : {c}" for n, c in counts.items()) or "rien à changer"
    verb = "Mis à jour" if APPLY else "Simulation, rien n'a été envoyé"
    print(f"\n{verb}. {summary}. Écritures : {writes}.")


if __name__ == "__main__":
    if ARGS.sync:
        sync()
    else:
        main()
