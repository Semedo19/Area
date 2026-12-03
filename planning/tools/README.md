# Outils du découpage

Ces scripts produisent `planning/board-project.md` et créent les issues du board dans GitHub.
Une seule source : `plan_data.py`. Toute modification du découpage passe par ce fichier.

| Fichier | Rôle |
|---|---|
| `plan_data.py` | Épopées et tâches : porteur, heures, jalon, dépendances, labels, feature, case MoSCoW, critère de fin |
| `schedule.py` | Calcule les dates de chaque tâche, affiche la charge par membre et les tâches en retard |
| `gen_md.py` + `board-template.md` | Régénèrent `planning/board-project.md` |
| `create_issues.py` | Crée épopées, tâches, sous-issues, relations *blocked by* et champs du Project |

Prérequis : Python 3.8 ou plus, et `gh` connecté avec le droit `project` (`gh auth refresh -s project`).

## Modifier le plan

Toutes les commandes se lancent depuis `planning/tools/`.

```bash
python3 schedule.py
```

Affiche la capacité et la charge de chacun, et les tâches qui finissent après l'échéance de leur jalon. Les règles
de calcul sont en tête de `schedule.py` : 20 h par semaine, rythme réduit pendant les fêtes, un jour de revue par
dépendance entre deux personnes. Les dates du calendrier y sont aussi.

```bash
python3 gen_md.py board-template.md > ../board-project.md
```

Régénère le document. Le texte fixe est dans `board-template.md`, les tableaux sont calculés.

## Créer les issues dans un dépôt

1. Créer le dépôt et le Project, ajouter les quatre membres comme collaborateurs du dépôt.
2. Dans le Project, donner au champ **Status** les options `To do`, `Doing`, `Need review`, `Blocked`, `Done`.
   C'est la seule chose que le script ne sait pas faire. Les autres champs, les labels et les milestones manquants
   sont créés par le script. Si l'organisation définit déjà Start date et Target date comme champs d'issue (c'est le
   cas d'EpitechPGE3-2026), le script les remplit sur chaque issue au lieu de créer des champs dans le Project.
3. Simulation : elle vérifie tout en lecture seule et n'écrit rien.

   ```bash
   python3 create_issues.py --repo ORG/DEPOT --project NUMERO
   ```

   Si le Project appartient à un autre compte que le dépôt, ajouter `--project-owner COMPTE`.
4. Création :

   ```bash
   python3 create_issues.py --repo ORG/DEPOT --project NUMERO --apply
   ```

   Comptez une à deux heures : environ 1 300 écritures, que GitHub limite en débit. En cas de coupure, relancez la
   même commande. Les numéros déjà créés sont dans `issues-ORG-DEPOT.json`, et rien n'est créé en double.
   **Ce fichier d'état ne se supprime pas** tant que la création n'est pas finie.
5. Remplacer les clés (D5, N1…) par les numéros d'issue dans le document :

   ```bash
   python3 gen_md.py board-template.md --state issues-ORG-DEPOT.json > ../board-project.md
   ```

6. À la main, dans la vue Board : limites WIP Doing 4, Need review 3, Blocked 2 (menu de chaque colonne,
   *Set limit*).

## Replanifier et mettre à jour les issues existantes

Après une modification de `plan_data.py` (porteurs, jalons, dépendances, durées) :

```bash
python3 schedule.py
python3 create_issues.py --repo ORG/DEPOT --project NUMERO --reuse E1=44 --reuse M1a=7 --reuse M1c=66 --sync
python3 create_issues.py --repo ORG/DEPOT --project NUMERO --reuse E1=44 --reuse M1a=7 --reuse M1c=66 --sync --apply
python3 gen_md.py board-template.md --state issues-ORG-DEPOT.json > ../board-project.md
```

La synchronisation ne crée rien. Elle aligne sur le plan :
- les assignés, le jalon et le corps des issues que le script a générées ;
- les relations *blocked by* entre issues du plan ;
- les dates, l'estimation, la taille et la case MoSCoW.

Elle ne touche jamais au statut des cartes, ni aux issues réutilisées (`--reuse`), ni aux relations ajoutées à la
main vers des issues hors du plan. Sans `--apply`, elle lit l'état réel et compte ce qui changerait.

Le fichier d'état `issues-ORG-DEPOT.json` relie chaque clé du plan (D5, N1…) à son numéro d'issue. Il est propre
à un dépôt et à son Project. Garde-le tant que le board existe, en le versionnant de préférence : la synchronisation
et les numéros du document en dépendent.

Options utiles :
- `--with-m1` crée aussi les tâches du jalon M1 (épopée E0). Par défaut, elles sont ignorées : M1 est passé.
- `--reuse E1=44` réutilise une issue existante au lieu d'en créer une. Option répétable.
- `--pause 5` espace davantage les écritures si GitHub bloque souvent.

Chaque membre reçoit une notification par issue qui lui est assignée.
