# Board du projet : méthode, colonnes, limites WIP et découpage jusqu'à M3

Livrables M1 couverts (`area-project.pdf`) :
- la méthode de gestion de projet et les outils choisis par l'équipe ;
- un découpage complet du projet, où chaque tâche est actionnable, planifiée, assignée, avec ses dépendances.

Ce fichier est aussi le `board-project.md` de l'exercice kanban du bootstrap : notre board, avec nos propres
limites.

**Statut** : validé en équipe le 30/11 (tâche M1b), replanifié le 03/12, puis à M2 le 14/12. L'outil est GitHub
Project (`planning/pm-tool-comparison.md`).

**Révision du 14/12 (M2).**
- **Ce qui a changé** :
  - les tâches de M2 sont faites et gardent leur date réelle ; le builder v0 (W5) est revenu dans M2 ;
  - ENG-RETRY sort de la sélection (R1 à R3 retirées), et SEC-GDPR passe avant ENG-ADMIN ;
  - douze issues ouvertes depuis le 03/12 entrent dans le plan (28 h), sous les clés F14, D15, S7, N10, N11, X10,
    V12, V13, W11, W12, MB9 et P5 ;
  - la capacité de M3 : 20 h par semaine pour chacun, fêtes comprises, week-ends en réserve ; Guillaume du lundi
    au mercredi ; les 24 et 31/12 chômés, sauf pour Orion.
- **Pourquoi** : le bilan de M2 et la révision de la sélection de features. L'analyse complète, avec la preuve et le
  coût de chaque changement depuis M1, est dans `planning/m2-change-analysis.md`.
- **Ce que ça coûte** : Orion est planifié à 100 % jusqu'au 15/01 et travaille les 24 et 31/12, et les fêtes ne
  sont plus allégées.

  Le détail est dans les sections 6 à 8.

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

Hypothèses, depuis la révision du 14/12 :
- **Point de départ** : rien n'est planifié avant le 15/12. Les tâches de M1 et de M2 sont faites et gardent leur
  date de fermeture.
- **Après M2** : 20 h par semaine pour chacun, fêtes comprises. Orion, Lucas et Thiago font 4 h par jour du lundi
  au vendredi, sauf le 25/12 et le 01/01, fériés. Lucas et Thiago ne travaillent pas non plus les 24 et 31/12 ;
  Orion si, parce que sa marge est nulle.
- **Guillaume** ne travaille que du lundi au mercredi : 7 h le lundi, 7 h le mardi, 6 h le mercredi.
- **Week-ends** : rien n'y est planifié. C'est la réserve de chacun pour rattraper un retard.
- **Jours de jalon** : rien n'est planifié le 18/01.
- **Taille des tâches** : au plus 8 h. Les estimations de M3 n'ont pas été revues à M2 (voir
  `planning/m2-change-analysis.md`, section 4).
- **Une dépendance entre deux personnes coûte au moins un jour** : le temps de la revue et du merge.
- **Ordre des tâches** : chacun enchaîne ses tâches une par une. À date égale, passent d'abord les tâches qui en
  débloquent d'autres (ADR, images Docker, polling), puis celle dont dépend la plus longue chaîne de travail.
- **Ordre des cases** : à M3, toutes les Must d'un membre passent avant ses Should, et ses Should avant ses Could.
- **Réunions et jalons à date fixe** : 15/12, puis 08/01, 11/01, 12/01 et 13/01. Celles à quatre tombent un jour
  où Guillaume travaille.
- **Non compté** : revues de PR, points d'équipe et imprévus. C'est la marge.

Au total : {N_TASKS} tâches et {TOTAL_H} h de travail planifié, réunions comprises.

Le calcul est fait par `planning/tools/schedule.py`, à partir de `planning/tools/plan_data.py`. Pour changer le
découpage, on modifie ce fichier, puis on régénère ce document (`planning/tools/README.md`).

## 7. Capacité et charge

{CAPACITY}

Capacité de M3 : du 15/12 au 15/01, week-ends exclus. Les heures planifiées comptent les réunions à quatre.

### M2 : bilan

M2 a livré ce qui était prévu, et le builder v0 en plus : 54 tâches planifiées, toutes fermées au 14/12. Elles ont
fini en moyenne 1,5 jour après leur date cible. Onze issues de M2 hors du découpage ont aussi été fermées, et dix ADR non
prévus écrits. L'analyse complète est dans `planning/m2-change-analysis.md`.

## 8. M3 : tout tient, mais sans marge pour Orion

Avec la capacité de la révision du 14/12, chaque tâche de M3 trouve sa place avant le 15/01. Dernière tâche Must de
chacun : {MUST_END}.

{OVERFLOW}

Ce qui a rendu ça possible :
- **ENG-RETRY retirée** : 18 h qu'on n'aurait de toute façon pas planifiées ;
- **20 h par semaine pendant les fêtes**, au lieu de la moitié : 16 h de plus pour Orion, 8 h pour Lucas et
  Thiago, qui ne travaillent pas les 24 et 31/12 ;
- **Guillaume à 20 h sur trois jours**, au lieu de 18 h : 27 h de plus pour lui sur M3, fêtes comprises.

Ce qui reste fragile :
- **Orion est planifié à 100 %**, 24 et 31/12 compris : sa dernière Should (SEC-GDPR) finit le 15/01. Sans ces
  deux jours, trois tâches de SEC-GDPR (P2, P4, P5) passaient après le 15/01. Si une tâche glisse, il prend sur
  ses week-ends. Si ça ne suffit pas, Guillaume, qui garde 21 h libres, reprend la partie web de l'export de
  SEC-GDPR (P2), ce qui respecte l'ordre décidé à M2 : SEC-GDPR passe avant ENG-ADMIN.
- **Les estimations de M3 datent de M1.** M2 a montré des retards d'un jour et demi en moyenne, et des tâches
  qu'aucun plan ne prévoyait. Les week-ends sont la réserve pour ça.
- **L'app GitHub de l'équipe doit exister avant le 05/01** (D15) : après, GitHub ne donne plus de jeton sans
  expiration, et l'ADR 0019 en dépend.

## 9. Épopées

Chaque épopée est une issue parente. Ses tâches en sont les sous-issues.

{EPICS}

## 10. Tâches par épopée

Chaque tâche garde sa clé (D5, N1…), suivie du numéro de son issue une fois créée.
« **ne tient pas** » : la tâche ne trouve pas de place avant le 15/01 (section 8). « fait » : l'issue est fermée.

{TASKS}
