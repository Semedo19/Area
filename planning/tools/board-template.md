# Board du projet : méthode, colonnes, limites WIP et découpage jusqu'à M3

Livrables M1 couverts (`area-project.pdf`) :
- la méthode de gestion de projet et les outils choisis par l'équipe ;
- un découpage complet du projet, où chaque tâche est actionnable, planifiée, assignée, avec ses dépendances.

Ce fichier est aussi le `board-project.md` de l'exercice kanban du bootstrap : notre board, avec nos propres
limites.

**Statut** : proposition du 30/11, à valider en équipe (tâche M1b). L'outil est déjà choisi : GitHub Project
(`planning/pm-tool-comparison.md`).

## 1. Méthode : kanban à flux tiré, rythmé par les jalons

On ne travaille pas en sprints. Chaque membre tire la tâche suivante dans « To do » quand il en termine une, dans
la limite des colonnes. Les trois jalons du sujet servent de seule échéance.

Pourquoi pas Scrum :
- **Les jalons sont déjà des timebox.** M2 tombe deux semaines après M1, M3 cinq semaines après M2. Un sprint de
  plus ajouterait des cérémonies sans fixer de nouvelle échéance.
- **La disponibilité varie d'une semaine à l'autre.** Nous sommes à mi-temps, avec les fêtes au milieu. Une
  vélocité de sprint mesurée en décembre ne vaudrait rien en janvier.
- **Notre risque principal est le blocage**, pas la dérive du périmètre : décisions d'architecture en attente,
  services tiers, revues qui traînent. Les limites WIP le rendent visible tout de suite.

Ce qu'on emprunte à d'autres méthodes :
- le **WBS et le chemin critique** (`planning/project-wbs.md`) pour poser les dates ;
- le **MoSCoW** (`planning/moscow-features.md`) pour l'ordre de sacrifice ;
- la **rétrospective** de Scrum, à M2 et à M3, qui alimente le post-mortem.

| Quand | Quoi |
|---|---|
| Chaque lundi, 30 min | Point d'équipe, dans cet ordre : la colonne Blocked, puis Need review, puis les dates du chemin critique. Ensuite, chacun choisit ses tâches de la semaine dans To do. |
| Au fil de l'eau | Le porteur change le statut de sa carte quand il change. Une PR en Need review se relit **avant** de tirer une nouvelle tâche. |
| 10/12 et 11/12 | Plan mis à jour et analyse des changements (J4), révision de la sélection de features et redécoupage des tâches M3 (J5). |
| 15/12 et 14/01 | Rétrospective M2 (J6), post-mortem (J10). |

## 2. Colonnes

Les colonnes sont celles du champ Status du Project.

| Colonne | Une carte y entre quand | Elle en sort quand |
|---|---|---|
| To do | Elle est prête : porteur, estimation, dates, jalon, labels, épopée et relations *blocked by* sont saisis. | Son porteur commence. |
| Doing | Le porteur travaille dessus. Branche `<type>/<slug>` créée, PR ouverte tôt en *draft*. | La PR est prête à relire, ou la tâche est bloquée. |
| Need review | La PR est prête, la CI est verte (dès qu'elle existe), un relecteur est demandé. | La PR est mergée. |
| Blocked | La tâche attend une décision, une autre tâche ou un tiers. Un commentaire dit **quoi**, et **qui** peut débloquer. | Le blocage est levé. Elle retourne en Doing. |
| Done | La PR est mergée, et l'issue est fermée automatiquement. | — |

**Terminé veut dire** :
- la PR est relue et approuvée par un autre membre que l'auteur ;
- la CI est verte ;
- les tests couvrent le chemin de succès et les chemins d'échec importants ;
- le contrat OpenAPI et la doc concernée sont à jour ;
- côté client, aucune chaîne d'interface n'est écrite en dur ;
- aucun secret n'apparaît dans le code, les logs ou le message de commit ;
- le critère « Terminé quand » de la tâche est vérifié.

## 3. Limites WIP

| Colonne | Limite | Sur quoi elle repose |
|---|---|---|
| To do | aucune | C'est le stock des tâches prêtes, filtré par jalon. |
| Doing | **4**, et **1 par personne** | Jusqu'à M2, une tâche dure au plus 4 h, soit une journée de travail à 20 h/semaine. Une seule tâche à la fois suffit donc. En mener deux, c'est changer de contexte et laisser deux PR à moitié faites. |
| Need review | **3** | Entre l'ouverture et le merge, la médiane d'attente est de 4 h 40, et elle est montée jusqu'à 43 h (`planning/project-wbs.md`). Le planning compte déjà un jour de revue à chaque dépendance entre deux personnes. Si trois PR attendent, le quatrième membre relit avant d'ouvrir la sienne. |
| Blocked | **2** | Au-delà de 2, la moitié de l'équipe travaille sur autre chose que prévu. Avant M2, aucune tâche n'a de marge (section 7), donc un blocage qui dure se voit le jour même. |
| Done | aucune | — |

**Quand une colonne est pleine, personne ne tire de nouvelle tâche.** On relit une PR, ou on aide à débloquer :
prendre la décision qui manque, faire la tâche dont on dépend, trouver un contournement.

**Ce que GitHub ne fait pas.** Les limites du Project sont indicatives : il signale le dépassement, il ne
l'empêche pas (`planning/pm-tool-comparison.md`, compromis 1). Le point du lundi vérifie les compteurs, et un
dépassement s'y discute.

**Report dans le Project** : vue Board, menu de chaque colonne, *Set limit* : Doing 4, Need review 3, Blocked 2.

## 4. Champs et labels

| Champ | Usage |
|---|---|
| Status | Les cinq colonnes ci-dessus. |
| Assignees | Le porteur. « Tous » = les quatre membres, pour les réunions. |
| Milestone | M1, M2 ou M3 : le jalon où la tâche doit être finie. |
| Parent issue | L'épopée (section 9). Le champ Sub-issues progress donne l'avancement de chaque épopée. |
| MoSCoW | La case de la feature additionnelle. Les tâches du socle sont en Must. |
| Estimation (h) | Heures de travail effectif, revue non comprise. |
| Size | Déduite de l'estimation : XS ≤ 1 h, S 2 h, M 3 à 4 h, L 5 à 6 h, XL 8 h. |
| Start date, Target date | Calculées à la section 6. Ce sont des champs d'issue définis par l'organisation : ils appartiennent à l'issue, et le Project les affiche. Ce sont eux qui alimentent la vue Roadmap. |
| Relations *blocked by* | Les dépendances de la colonne « Dépend de ». Une carte bloquée affiche l'icône Blocked. |

Les labels suivent le journal des conventions : un `type:*`, au moins un `zone:*`, les `domain:*` concernés,
l'identifiant de la feature additionnelle (`ENG-EXT`…), `needs-decision` sur les ADR, `contract` quand la tâche
touche le contrat OpenAPI ou le schéma BDD, et `external` quand elle dépend d'un tiers.

**Priority** (Urgent, High, Medium, Low) et **Effort** (High, Medium, Low) sont aussi des champs d'issue de
l'organisation. On propose de ne pas s'en servir : l'ordre vient du jalon, de la case MoSCoW et du chemin critique,
et l'estimation en heures est plus précise qu'Effort. La vue « Priority board », qui regroupe par Priority, reste
donc vide : on propose de la supprimer.

## 5. Vues du Project

| Vue | Disposition | Pour quoi faire |
|---|---|---|
| Board | Colonnes par Status, limites WIP, filtre sur le jalon en cours | Le travail quotidien |
| Par membre | Tableau groupé par Assignees, trié par Start date | Ce que chacun fait cette semaine |
| Roadmap | Start date et Target date, repères des milestones | Le calendrier et les retards |
| Par épopée | Tableau groupé par Parent issue | L'avancement de chaque bloc |

## 6. Comment les dates sont calculées

Hypothèses :
- **20 h par membre et par semaine**, soit 4 h par jour ouvré. Du 21/12 au 01/01, le rythme est divisé par deux
  (2 h par jour), sans travail le 25/12 ni le 01/01. Rien n'est planifié le 14/12 ni le 18/01, jours de jalon.
- **Taille des tâches** : au plus 4 h jusqu'à M2, au plus 8 h après. Les tâches de M3 sont redécoupées à M2,
  quand on en saura plus.
- **Une dépendance entre deux personnes coûte au moins un jour** : le temps de la revue et du merge.
- Chacun enchaîne ses tâches une par une. À date égale, on prend d'abord celle dont dépend la plus longue chaîne
  de travail.
- **Ordre des cases** : à M3, toutes les Must d'un membre passent avant ses Should, et ses Should avant ses Could.
- Les réunions à quatre ont une date fixe : 30/11, 01/12, 11/12, 15/12, puis du 13/01 au 15/01.
- Revues de PR, points d'équipe et imprévus ne sont pas comptés dans les durées : c'est la marge.

Au total : {N_TASKS} tâches et {TOTAL_H} h de travail planifié, réunions comprises.

Le calcul est fait par `planning/tools/schedule.py`, à partir de `planning/tools/plan_data.py`. Pour changer le
découpage, on modifie ce fichier puis on régénère ce document (`planning/tools/README.md`).

## 7. Capacité et charge

{CAPACITY}

Capacité de M2 : du 01/12 au 11/12. Le week-end du 12-13/12 est gardé en réserve. Capacité de M3 : du 15/12 au
15/01. Les heures planifiées comptent les réunions à quatre.

### M2 : une première version ne tenait pas

La première version du découpage demandait 148 h avant M2 pour 144 h de capacité. Avec un jour de revue à chaque
passage de relais, la chaîne « auth → OAuth → GitHub → web » finissait le 17/12, trois jours après le jalon.

M2 n'exige ni le builder, ni le mobile (`area-project.pdf`, jalon 2). On a donc reporté après M2 tout ce que le
jalon ne demande pas. Pour M2, le workflow se crée depuis l'interface navigable de l'API, et le client web se
limite à l'inscription, la connexion et la liste des workflows.

| Clé | Reporté après M2 | Qui | Dates |
|---|---|---|---|
{DEFERRED}

Ce qui reste observable à M2 sur le catalogue : ENG-ADR (1, les ADR D2 à D8 et D10), ENG-ASYNC (3, file, worker et
exécution hors requête), ENG-EXT (2, interface et registre des nœuds), SYS-SECRETS (1, `.env.example`), SEC-DEPS
(1, `govulncheck` dans la CI). Soit 8 points sur 19, au-dessus du tiers exigé (6,3).

### M2 : aucune marge

Les quatre membres finissent leur dernière tâche M2 le **10/12**. Le 11/12 est réservé à l'intégration du workflow
de bout en bout (X5) et à la répétition (J5). Un jour de retard n'importe où entame le week-end de réserve.

La chaîne la plus fragile est celle du contrat, avec deux passages de relais :
**D3 → C1 → C2** (Guillaume, 02/12 → 07/12) **→ S2** (Orion, 08/12 → 09/12) **→ N4** (Guillaume, 10/12) **→ X5**.
L'inscription et la connexion (S2) attendent le code généré depuis le contrat. L'API des workflows (N4) attend S2
et le schéma de la base (N2, Lucas).

Autres chaînes sans marge : **D7 → X1 → X2 → X3**, du choix de la file de travail à l'exécuteur de runs (Thiago),
puis **S2 → K1**, le flux OAuth (Orion).

Ce qui casse M2 en premier, et la parade :
- **Un ADR qui n'est pas tranché le 02/12.** D2, D3, D5, D7 et D8 bloquent tout le reste. Ils se tranchent en
  équipe le 01/12 (D1), et le porteur rédige le lendemain.
- **Le contrat (C1) qui tarde.** Il bloque le serveur et le web. Guillaume le livre d'abord pour l'auth et les
  workflows, puis l'étend dans des PR dédiées.
- **Une revue qui traîne.** Avec la limite de Need review à 3, une PR qui attend passe avant toute nouvelle tâche.

## 8. M3 : les Should et les Could ne tiennent pas

Les Must tiennent : chacun a fini les siennes avant les répétitions du 13 au 15/01, mais sans marge pour Orion.
Dernière tâche Must de chacun : {MUST_END}.

Les Should et les Could ne tiennent pas. Au rythme prévu, chacune démarre après les Must de son porteur, entre le
08/01 et le 12/01, et **aucune n'est terminée au 15/01** :

{OVERFLOW}

Or une feature incomplète compte 0. Laisser chacun commencer « sa » Should en janvier, c'est risquer d'en finir
zéro sur quatre.

**À trancher à M2**, dernière occasion de changer la sélection (J5). Trois pistes, à chiffrer avec le plan mis à
jour :
1. Retirer ENG-RETRY (Could) et une Should, et mettre deux membres sur chacune des Should restantes.
2. Garder la sélection, mais démarrer une Should par membre dès le 04/01, en sachant qu'une Must risque alors de
   glisser.
3. Augmenter le temps passé sur le projet en janvier, si chacun le peut.

Le seuil D ≥ 8 n'est pas en jeu : les Must valent 11 points.

## 9. Épopées

Chaque épopée est une issue parente. Ses tâches en sont les sous-issues.

{EPICS}

## 10. Tâches par épopée

Les clés (D5, N1…) servent de référence jusqu'à la création des issues, puis les numéros d'issue les remplacent.
« **ne tient pas** » : la tâche ne trouve pas de place avant le 15/01 (section 8).

{TASKS}
