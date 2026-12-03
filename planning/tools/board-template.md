# Board du projet : méthode, colonnes, limites WIP et découpage jusqu'à M3

Livrables M1 couverts (`area-project.pdf`) :
- la méthode de gestion de projet et les outils choisis par l'équipe ;
- un découpage complet du projet, où chaque tâche est actionnable, planifiée, assignée, avec ses dépendances.

Ce fichier est aussi le `board-project.md` de l'exercice kanban du bootstrap : notre board, avec nos propres
limites.

**Statut** : validé en équipe le 30/11 (tâche M1b), replanifié le 03/12. L'outil est GitHub Project
(`planning/pm-tool-comparison.md`).

**Révision du 03/12.**
- **Ce qui a changé** :
  - Les zones : Guillaume prend le client web, Lucas le client mobile, Thiago la base, Docker, la CI, les
    connecteurs et le worker. Orion garde le cœur du serveur, et les features additionnelles gardent leur porteur.
  - M2 doit livrer les deux clients avec un parcours utilisable, et plus seulement le serveur et le web.
  - Le temps de travail jusqu'à M2 : 6 h par jour de semaine et 2 h par jour de week-end.
  - Guillaume ne travaille ni le jeudi ni le vendredi.
- **Pourquoi** : au 03/12, aucune tâche de M2 n'avait commencé (le plan en prévoyait dès le 01/12), et l'équipe
  veut montrer les deux clients à M2.
- **Ce que ça coûte** :
  - les deux week-ends avant M2 sont utilisés par tout le monde ;
  - le builder v0 passe au 15/12 ;
  - l'intégration du 11/12 se fait sans Guillaume ;
  - Thiago finit ses Must le 15/01, sans marge.

  Le détail est dans les sections 6 à 8.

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
| 10/12 et 12/12 | Plan mis à jour et analyse des changements (J4), révision de la sélection de features, répétition de la démo et redécoupage des tâches M3 (J5). |
| 15/12 et 12/01 | Rétrospective M2 (J6), post-mortem (J10). |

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

Hypothèses, depuis la révision du 03/12 :
- **Point de départ** : rien n'est planifié avant le 03/12. Les tâches de M1 sont faites et gardent leur date.
- **Jusqu'à M2** : 6 h par jour de semaine, et 3 h le 03/12, déjà entamé. Les deux week-ends comptent 2 h par jour.
- **Après M2** : 20 h par semaine, soit 4 h par jour de semaine, sans week-end. Du 21/12 au 01/01, le rythme est
  divisé par deux, et on ne travaille ni le 25/12 ni le 01/01.
- **Guillaume** ne travaille ni le jeudi ni le vendredi. Après M2, il fait 6 h ses autres jours de semaine (3 h
  pendant les fêtes).
- **Jours de jalon** : rien n'est planifié le 14/12 ni le 18/01.
- **Taille des tâches** : au plus 4 h jusqu'à M2, au plus 8 h après. Les tâches de M3 sont redécoupées à M2,
  quand on en saura plus.
- **Une dépendance entre deux personnes coûte au moins un jour** : le temps de la revue et du merge.
- **Ordre des tâches** : chacun enchaîne ses tâches une par une. À date égale, passent d'abord les tâches qui en
  débloquent d'autres (ADR, images Docker, polling), puis celle dont dépend la plus longue chaîne de travail.
- **Ordre des cases** : à M3, toutes les Must d'un membre passent avant ses Should, et ses Should avant ses Could.
- **Réunions et jalons à date fixe** : 07/12, 10/12, 11/12, 12/12, 15/12, puis 08/01, 11/01, 12/01 et 13/01.
  Toutes tombent un jour où Guillaume travaille, sauf l'intégration du 11/12, faite sans lui.
- **Non compté** : revues de PR, points d'équipe et imprévus. C'est la marge.

Au total : {N_TASKS} tâches et {TOTAL_H} h de travail planifié, réunions comprises.

Le calcul est fait par `planning/tools/schedule.py`, à partir de `planning/tools/plan_data.py`. Pour changer le
découpage, on modifie ce fichier, puis on régénère ce document (`planning/tools/README.md`).

## 7. Capacité et charge

{CAPACITY}

Capacité de M2 : du 03/12 au 13/12, week-ends compris. Capacité de M3 : du 15/12 au 15/01. Les heures planifiées
comptent les réunions à quatre.

### M2 : ce qu'on livre

- **Serveur** :
  - Docker Compose avec PostgreSQL, le serveur, le worker et la file de travail ;
  - inscription et connexion locales ;
  - abonnement OAuth2 à GitHub ;
  - API des workflows, avec la structure vérifiée à l'enregistrement ;
  - `about.json`, le nœud condition et la substitution des key paths ;
  - polling dédupliqué, et exécution des runs par le worker ;
  - description OpenAPI servie, avec son interface.
- **Web** : inscription, connexion, relier son compte GitHub, liste et activation des workflows.
- **Mobile** : adresse du serveur réglable, connexion, liste et activation des workflows, APK produit par le
  Compose.
- **Workflow de bout en bout** : une issue GitHub déclenche une condition sur son label, puis un message Discord et
  un commentaire sur l'issue. Il tourne sans client ouvert. Pour la démo, on le crée depuis l'interface de l'API.
- **CI** : lint, tests et build du serveur (avec `govulncheck`), du web et du mobile.
- **Docs** : les ADR de M2, la doc d'architecture v0 et le plan mis à jour.

Catalogue observable à M2 : 8 points sur 19, au-dessus du tiers exigé (6,3).
- ENG-ADR (1) : les ADR D2 à D10.
- ENG-ASYNC (3) : file, worker et exécution hors de la requête.
- ENG-EXT (2) : interface et registre des nœuds, `about.json`.
- SYS-SECRETS (1) : `.env.example`.
- SEC-DEPS (1) : `govulncheck` dans la CI.

Ne tient pas avant M2, et passe juste après :

| Clé | Reporté après M2 | Qui | Dates |
|---|---|---|---|
{DEFERRED}

Le builder v0 (W5) est le seul élément du parcours web qui manque. Guillaume n'a que 26 h avant M2 : il ne
travaille ni le jeudi ni le vendredi, et ne peut commencer le web que le samedi 05/12.

### M2 : aucune marge

Week-ends compris, M2 demande 158 h pour 167 h de capacité, soit 95 %. Tout le monde finit sa dernière tâche M2 le
12 ou le 13/12. Les week-ends ne sont donc pas une réserve : ils sont déjà planifiés.

L'intégration de bout en bout (X5) a lieu le vendredi 11/12 avec Orion, Lucas et Thiago. L'exécuteur des runs (X3)
et l'API des workflows (N4) finissent le matin même. La répétition de la démo (J5) se fait à quatre le samedi 12/12.

Les chaînes les plus fragiles :
- **Le contrat** : D3 → C1 → C2 (Lucas, 03/12 → 08/12), puis S2 (Orion, 09/12), puis N4 (Orion, 10/12 → 11/12),
  puis X5. L'inscription et la connexion attendent le code généré depuis le contrat, et l'API des workflows
  attend la connexion et le schéma de la base (N2, Thiago).
- **La file de travail** : D7 → F2 → X1 → X2 → X3 (Thiago, 03/12 → 11/12). C'est la question d'architecture de
  Thiago, et elle porte ENG-ASYNC.
- **Le web** : D2, puis W1 → W2 → W3 (Guillaume, 05/12 → 08/12). L'écran des services (W4) attend le flux OAuth
  d'Orion (K1, 10/12) et se fait le week-end du 12-13/12.

Ce qui casse M2 en premier, et la parade :
- **Un ADR qui tarde.** D3, D5, D7 et D8 bloquent le reste. Leurs porteurs les tranchent le 03 ou le 04/12, avec
  le statut « proposé ». L'équipe les valide en relisant la PR, sans attendre la réunion du 07/12.
- **Le contrat (C1) qui tarde.** Il bloque le serveur et les deux clients. Lucas le livre d'abord pour l'auth et les
  workflows, puis l'étend dans des PR dédiées. Les clients avancent contre un mock dérivé du contrat.
- **Une revue qui traîne.** Avec la limite de Need review à 3, une PR qui attend passe avant toute nouvelle tâche.

## 8. M3 : les Should et les Could ne tiennent pas toutes

Les Must tiennent : chacun a fini les siennes avant les répétitions du 11 au 13/01, sauf Thiago, qui finit le
15/01 sans marge. Dernière tâche Must de chacun : {MUST_END}.

Les Should et les Could démarrent après les Must de leur porteur, entre le 05/01 et le 15/01. Seules celles de
Lucas tiennent avant le 15/01 :

{OVERFLOW}

Or une feature incomplète compte 0. SEC-GDPR et ENG-ADMIN, à moitié faites, ne rapporteraient rien.

**À trancher à M2**, dernière occasion de changer la sélection (J5). Trois pistes, à chiffrer avec le plan mis à
jour :
1. Retirer ENG-RETRY (Could) et une Should, et reporter leurs heures sur les Should restantes.
2. Garder la sélection, mais démarrer chaque Should plus tôt, en sachant qu'une Must risque alors de glisser.
3. Augmenter le temps passé sur le projet en janvier, si chacun le peut.

Le seuil D ≥ 8 n'est pas en jeu : les Must valent 11 points.

## 9. Épopées

Chaque épopée est une issue parente. Ses tâches en sont les sous-issues.

{EPICS}

## 10. Tâches par épopée

Chaque tâche garde sa clé (D5, N1…), suivie du numéro de son issue une fois créée.
« **ne tient pas** » : la tâche ne trouve pas de place avant le 15/01 (section 8).

{TASKS}
