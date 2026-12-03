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

Au total : 127 tâches et 469 h de travail planifié, réunions comprises.

Le calcul est fait par `planning/tools/schedule.py`, à partir de `planning/tools/plan_data.py`. Pour changer le
découpage, on modifie ce fichier, puis on régénère ce document (`planning/tools/README.md`).

## 7. Capacité et charge

| Membre | Capacité M2 | Planifié M2 | Capacité M3 | Must M3 | Should M3 | Could M3 | Total M3 |
|---|---|---|---|---|---|---|---|
| Orion | 47 h | 44 h | 72 h | 61 h | 17 h | 0 h | **78 h** ⚠ |
| Guillaume | 26 h | 23 h | 66 h | 48 h | 20 h | 3 h | **71 h** ⚠ |
| Lucas | 47 h | 45 h | 72 h | 50 h | 16 h | 0 h | **66 h** |
| Thiago | 47 h | 46 h | 72 h | 69 h | 0 h | 18 h | **87 h** ⚠ |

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
| W5 | Builder v0 : trigger, condition, réactions, paramètres lus dans `about.json` | Guillaume | 15/12 |
| S3 | Tests de cloisonnement : un utilisateur ne voit jamais les ressources d'un autre | Orion | 18/12 |
| N5 | Validation des key paths à l'enregistrement : référence non déclarée refusée | Orion | 16/12 → 17/12 |
| H1 | SYS-HEALTH : endpoint de santé par dépendance (BDD, OIDC, file), réponse en moins d'1 s | Guillaume | 15/12 → 16/12 |
| X6 | API de l'historique des runs d'un workflow | Thiago | 15/12 |
| K2 | SEC-CRYPTO : dump de la base avant chiffrement, données sensibles identifiées | Orion | 15/12 |
| K3 | SEC-CRYPTO : jetons chiffrés (AES-GCM), clé fournie par l'environnement, altération refusée | Orion | 15/12 → 16/12 |
| SS1 | SYS-SECRETS : scan des secrets du contenu et de l'historique en CI | Lucas | 15/12 |
| F11 | Protection de `main` : revue approuvée et CI verte obligatoires | Thiago | 18/12 |
| DP1 | SEC-DEPS : scan des dépendances du serveur et des deux clients en CI, seuil bloquant | Thiago | 29/12 → 30/12 |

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
15/01 sans marge. Dernière tâche Must de chacun : Orion 08/01, Guillaume 05/01, Lucas 06/01, Thiago 15/01.

Les Should et les Could démarrent après les Must de leur porteur, entre le 05/01 et le 15/01. Seules celles de
Lucas tiennent avant le 15/01 :

| Feature | Case | Porteur | Heures | Planifiées avant le 15/01 | Tâches qui ne tiennent pas |
|---|---|---|---|---|---|
| SYS-BACKUP | Should | Lucas | 10 h | 10 h | — |
| SEC-GDPR | Should | Orion | 17 h | 9 h | P2, P4 |
| ENG-ADMIN | Should | Guillaume | 20 h | 14 h | AD4 |
| ENG-RETRY | Could | Thiago | 18 h | 0 h | R1, R2, R3 |
| Plus de 10 A + R | Should | Lucas | 6 h | 6 h | — |
| 3e langue | Could | Guillaume | 3 h | 0 h | MB8 |

Or une feature incomplète compte 0. SEC-GDPR et ENG-ADMIN, à moitié faites, ne rapporteraient rien.

**À trancher à M2**, dernière occasion de changer la sélection (J5). Trois pistes, à chiffrer avec le plan mis à
jour :
1. Retirer ENG-RETRY (Could) et une Should, et reporter leurs heures sur les Should restantes.
2. Garder la sélection, mais démarrer chaque Should plus tôt, en sachant qu'une Must risque alors de glisser.
3. Augmenter le temps passé sur le projet en janvier, si chacun le peut.

Le seuil D ≥ 8 n'est pas en jeu : les Must valent 11 points.

## 9. Épopées

Chaque épopée est une issue parente. Ses tâches en sont les sous-issues.

| Épopée | Porteur | Issue | Tâches | Heures |
|---|---|---|---|---|
| E0 Rendu M1 | Orion | #67 | 4 | 4 h |
| E1 ENG-ADR : ADR des décisions d'architecture (hors stack) | Guillaume | #44 | 14 | 31 h |
| E2 Fondations : monorepo, Docker Compose, CI/CD | Thiago | #68 | 14 | 38 h |
| E3 Contrat API OpenAPI | Lucas | #69 | 5 | 16 h |
| E4 Serveur : comptes et authentification | Orion | #70 | 6 | 26 h |
| E5 Abonnements aux services et SEC-CRYPTO | Orion | #71 | 6 | 20 h |
| E6 Moteur de workflow et ENG-EXT | Orion | #72 | 9 | 30 h |
| E7 Hooks et exécution asynchrone : ENG-ASYNC, ENG-RETRY | Thiago | #73 | 12 | 45 h |
| E8 Connecteurs des 5 services | Thiago | #74 | 11 | 46 h |
| E9 Client web Angular | Guillaume | #75 | 10 | 41 h |
| E10 Client mobile Flutter | Lucas | #76 | 7 | 28 h |
| E11 Exploitation et sécurité : SYS-HEALTH, SYS-SECRETS, SEC-DEPS, SYS-BACKUP | Lucas | #77 | 11 | 34 h |
| E12 Données personnelles et administration : SEC-GDPR, ENG-ADMIN | Orion | #78 | 8 | 37 h |
| E13 Documentation, jalons et soutenance | Orion | #79 | 10 | 28 h |

## 10. Tâches par épopée

Chaque tâche garde sa clé (D5, N1…), suivie du numéro de son issue une fois créée.
« **ne tient pas** » : la tâche ne trouve pas de place avant le 15/01 (section 8).

### E0. Rendu M1

Clôture du jalon Plan : board, validation du découpage, questions d'architecture, relecture. Porteur : Orion.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| M1a (#7) | Board du projet : `planning/board-project.md`, limites WIP reportées dans le Project | Orion | 1 | M1 | Must | fait | — | `planning/board-project.md` mergé ; limites WIP saisies dans la vue Board du Project |
| M1b (#80) | Valider en équipe le découpage jusqu'à M3 : tâches, porteurs, dates, dépendances | Tous | 1 | M1 | Must | fait | M1a (#7) | Chaque membre a relu ses tâches ; écarts corrigés dans le Project |
| M1c (#66) | Question d'architecture de chaque membre, un fichier par membre dans `docs/architecture/questions/` | Tous | 1 | M1 | Must | fait | — | Une question par membre, écrite et commitée par lui, rattachée à l'ADR qui la tranchera |
| M1d (#81) | Relecture croisée du rendu M1 | Tous | 1 | M1 | Must | fait | M1b (#80), M1c (#66) | Les livrables M1 du sujet sont cochés un par un |

### E1. ENG-ADR : ADR des décisions d'architecture (hors stack)

Toutes les décisions d'architecture laissées au groupe, chacune dans un ADR. Porteur : Guillaume.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| D3 (#84) | ADR : contrat API spec-first et génération du serveur Go et des clients Angular et Dart | Lucas | 3 | M2 | Must | 03/12 | — | ADR mergé : générateurs choisis pour Go, Angular et Dart |
| D5 (#86) | ADR : modèle de workflow, validation à l'enregistrement, branche vide après une condition | Orion | 3 | M2 | Must | 03/12 | — | ADR mergé : types de nœuds, clés publiées, règles de validation, sort d'une branche vide |
| D7 (#88) | ADR : exécution des hooks, file de travail, worker, déduplication des événements | Thiago | 3 | M2 | Must | 03/12 | — | ADR mergé : file choisie et justifiée, identifiant d'occurrence par Action |
| D4 (#85) | ADR : arborescence du monorepo, outils de lint, format et tests par zone | Thiago | 2 | M2 | Must | 04/12 | — | ADR mergé ; commandes reportées dans le tableau des commandes |
| D6 (#87) | ADR : valeur manquante à l'exécution d'un key path | Orion | 2 | M2 | Must | 04/12 → 05/12 | D5 (#86) | ADR mergé : comportement déterministe documenté |
| D8 (#89) | ADR : session des clients, liaison OIDC et compte local, cycle de vie des jetons délégués | Orion | 3 | M2 | Must | 04/12 | — | ADR mergé : fournisseur OIDC, forme de la session, durée et renouvellement des jetons |
| D9 (#90) | ADR : schéma de `about.json` et politique de version | Orion | 2 | M2 | Must | 04/12 | D5 (#86) | ADR mergé : schéma documenté et versionné |
| D10 (#91) | ADR : sémantique d'échec d'un nœud en cours de run | Thiago | 2 | M2 | Must | 04/12 | D5 (#86), D7 (#88) | ADR mergé : état d'un run après l'échec d'un nœud ; premier livrable d'ENG-RETRY |
| D2 (#83) | ADR : découpage en microservices, base partagée ou par service | Guillaume | 3 | M2 | Must | 05/12 → 06/12 | — | ADR mergé : liste des services, leurs responsabilités et leur accès à la base |
| D1 (#82) | Trancher en équipe : stratégie de merge, langue de la doc, protection de `main` | Tous | 1 | M2 | Must | 07/12 | — | Décisions reportées dans le journal des décisions et `planning/vcs-choice.md` |
| D11 (#92) | Services du MVP : GitHub OAuth App ou GitHub App, abonnement au bot Discord | Lucas | 1 | M2 | Must | 09/12 | — | Questions 2 et 4 de `planning/services-actions-reactions.md` tranchées |
| D12 (#177) | ADR : cible et chaîne du déploiement continu | Thiago | 2 | M3 | Must | 17/12 | — | ADR mergé |
| D13 (#180) | ENG-ADR : statuts à jour, ADR remplacés reliés, `docs/features/ENG-ADR.md` | Guillaume | 2 | M3 | Must | 29/12 | D12 (#177) | Chaque ADR a un statut et une date |
| D14 (#186) | ENG-ADR : répétition, décrire le produit sous une option rejetée de chaque ADR | Tous | 2 | M3 | Must | 11/01 | D13 (#180) | Chaque membre répond pour chaque ADR |

### E2. Fondations : monorepo, Docker Compose, CI/CD

Le produit se construit, se teste et se lance de façon reproductible. Porteur : Thiago.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| F1 (#93) | Squelette du monorepo selon l'ADR d'arborescence | Thiago | 2 | M2 | Must | 04/12 | D4 (#85) | Dossiers créés, module Go initialisé, README minimal, `.editorconfig` |
| F10 (#131) | CI mobile : `flutter analyze`, tests, build de l'APK | Lucas | 2 | M2 | Must | 04/12 | MB1 (#128) | Un échec est visible sur la PR |
| F2 (#94) | Docker Compose : PostgreSQL 17, volume nommé, utilisateur applicatif à moindres privilèges | Thiago | 4 | M2 | Must | 05/12 → 06/12 | F1 (#93) | `docker compose up` lance la base ; l'utilisateur applicatif ne peut pas créer de table |
| F3 (#95) | Pilote PostgreSQL et outil de migration du serveur, migrations jouées au démarrage | Thiago | 3 | M2 | Must | 07/12 | F2 (#94) | Une migration de test passe et repasse sans erreur |
| F7 (#130) | APK Android produit par le compose, SDK Flutter et NDK figés | Lucas | 4 | M2 | Must | 07/12 → 08/12 | MB1 (#128), F2 (#94) | `docker compose up` produit un APK installable |
| F5 (#100) | Images Docker du serveur et du worker, services du compose | Thiago | 3 | M2 | Must | 08/12 | S1 (#99), F2 (#94), D2 (#83) | Image multi-étapes minimale ; `docker compose up` sert l'API |
| F6 (#120) | Image Docker du client web, service du compose | Guillaume | 2 | M2 | Must | 09/12 | W1 (#119), F2 (#94) | Le client web est servi par le compose |
| F9 (#121) | CI web : lint, tests, build | Guillaume | 2 | M2 | Must | 09/12 | W1 (#119) | Un échec est visible sur la PR |
| F4 (#97) | `.env.example` complet, configuration uniquement par l'environnement | Lucas | 1 | M2 | Must | 11/12 | F2 (#94) | Chaque variable a une description et une valeur factice |
| F8 (#101) | CI serveur : `go vet`, tests avec `-race`, `govulncheck`, build | Thiago | 3 | M2 | Must | 11/12 → 13/12 | S1 (#99) | Un échec est visible sur la PR |
| J3 (#122) | README v0 : lancer la stack, adresses de l'API, de sa doc et du web | Lucas | 1 | M2 | Must | 12/12 | F5 (#100), F6 (#120) | Un membre lance la stack sur un clone frais en suivant le README |
| F11 (#143) | Protection de `main` : revue approuvée et CI verte obligatoires | Thiago | 1 | M3 | Must | 18/12 | F8 (#101), F9 (#121), F10 (#131), D1 (#82) | Un push direct et une PR rouge sont refusés |
| F13 (#179) | Déploiement automatique depuis `main`, sans étape manuelle | Thiago | 6 | M3 | Must | 31/12 → 04/01 | D12 (#177), F11 (#143) | Un merge sur `main` déploie le produit |
| F12 (#178) | Test de bout en bout du workflow MVP en CI, sur le compose | Thiago | 4 | M3 | Must | 07/01 → 08/01 | X5 (#136) | La CI lance le compose et vérifie un run réussi |

### E3. Contrat API OpenAPI

Contrat spec-first, code et clients générés, description servie et testée. Porteur : Lucas.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| C1 (#98) | Contrat OpenAPI v0 : auth locale, workflows, `about.json`, abonnements, runs | Lucas | 4 | M2 | Must | 05/12 → 06/12 | D3 (#84), D5 (#86) | Contrat mergé dans une PR dédiée, valide au linter OpenAPI |
| C3 (#123) | Client HTTP Angular généré depuis le contrat | Guillaume | 2 | M2 | Must | 07/12 | C1 (#98), W1 (#119) | Le client est régénéré par une commande documentée |
| C4 (#129) | Client HTTP Dart généré depuis le contrat | Lucas | 3 | M2 | Must | 07/12 | C1 (#98), MB1 (#128) | Le client est régénéré par une commande documentée |
| C2 (#102) | Code serveur généré depuis le contrat, description et interface navigable servies | Lucas | 3 | M2 | Must | 08/12 | C1 (#98), S1 (#99) | La description et son interface sont accessibles depuis le compose |
| C5 (#149) | Test de conformité : échoue si l'implémentation diverge de la description | Lucas | 4 | M3 | Must | 18/12 → 21/12 | C2 (#102) | Le test casse quand on modifie une réponse sans toucher au contrat |

### E4. Serveur : comptes et authentification

Inscription, confirmation, connexion locale et OIDC, cloisonnement par utilisateur. Porteur : Orion.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| S1 (#99) | Squelette du serveur Go : routeur, configuration par l'environnement, logs sans secret | Orion | 4 | M2 | Must | 05/12 → 07/12 | F1 (#93) | Le serveur démarre, lit son port dans l'environnement, journalise en JSON |
| S2 (#103) | Inscription et connexion locales : mot de passe haché, session selon l'ADR | Orion | 4 | M2 | Must | 09/12 | S1 (#99), F3 (#95), C2 (#102), D8 (#89) | Tests du succès, du mauvais mot de passe et du compte inexistant |
| S3 (#104) | Tests de cloisonnement : un utilisateur ne voit jamais les ressources d'un autre | Orion | 3 | M3 | Must | 18/12 | S2 (#103) | Test : un utilisateur reçoit 404 sur le workflow d'un autre |
| S5 (#146) | Connexion OIDC : redirection, callback, vérification du jeton d'identité | Orion | 6 | M3 | Must | 21/12 → 23/12 | S2 (#103), D8 (#89) | Connexion de bout en bout avec le fournisseur choisi |
| S4 (#145) | Confirmation de compte par e-mail : lien à usage unique, SMTP de dev dans le compose | Orion | 6 | M3 | Must | 24/12 → 29/12 | S2 (#103) | Compte non confirmé refusé ; lien rejoué refusé |
| S6 (#147) | OIDC : rattachement à un compte local existant | Orion | 3 | M3 | Must | 06/01 | S5 (#146) | Même e-mail : comportement de l'ADR, testé |

### E5. Abonnements aux services et SEC-CRYPTO

OAuth2 délégué, jetons stockés chiffrés, rafraîchis, rotation de clé. Porteur : Orion.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| K1 (#105) | Abonnement OAuth2 générique : `state` anti-CSRF, callback, Subscription enregistrée | Orion | 4 | M2 | Must | 09/12 → 10/12 | S2 (#103), D8 (#89) | Un compte GitHub est relié ; un `state` rejoué est refusé |
| K2 (#140) | SEC-CRYPTO : dump de la base avant chiffrement, données sensibles identifiées | Orion | 2 | M3 | Must | 15/12 | K1 (#105) | Extrait du dump « avant » conservé pour la note de preuve |
| K3 (#141) | SEC-CRYPTO : jetons chiffrés (AES-GCM), clé fournie par l'environnement, altération refusée | Orion | 4 | M3 | Must | 15/12 → 16/12 | K2 (#140) | Le dump ne montre que du chiffré ; un octet modifié est refusé |
| K4 (#148) | Rafraîchissement des jetons délégués expirés | Orion | 3 | M3 | Must | 17/12 → 18/12 | K3 (#141) | Un hook Google tourne au-delà de l'heure de vie du jeton d'accès |
| K5 (#173) | SEC-CRYPTO : rotation de clé outillée et documentée, aucun jeton dans les logs d'un run | Orion | 4 | M3 | Must | 30/12 → 31/12 | K3 (#141) | Rotation rejouée ; grep des logs d'un run complet vide |
| K6 (#174) | SEC-CRYPTO : note de preuve `docs/security/SEC-CRYPTO.md` | Orion | 3 | M3 | Must | 06/01 → 07/01 | K5 (#173) | Au format de `area-security_evidence.pdf` |

### E6. Moteur de workflow et ENG-EXT

Modèle de workflow, registre de nœuds, about.json, key paths, validation. Porteur : Orion.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| N2 (#96) | Schéma BDD des workflows et des nœuds, avec la doc du modèle de persistance | Thiago | 3 | M2 | Must | 07/12 → 08/12 | D5 (#86), F3 (#95) | Migration mergée ; `docs/architecture/` décrit tables, contraintes et cascades |
| N1 (#106) | ENG-EXT : interface commune des nœuds (validation, exécution) et registre au démarrage | Orion | 4 | M2 | Must | 07/12 | D5 (#86), F1 (#93) | Interface documentée ; aucun chargement dynamique ; tests du registre |
| N6 (#109) | Substitution des key paths sans évaluation de code, valeur manquante selon l'ADR | Orion | 3 | M2 | Must | 08/12 | N1 (#106), D6 (#87) | Tests : clé présente, clé manquante, tentative d'injection de template |
| N4 (#108) | API des workflows : créer, lire, lister, activer, désactiver, supprimer, structure validée | Orion | 4 | M2 | Must | 10/12 → 11/12 | N2 (#96), S2 (#103), C2 (#102) | Une chaîne invalide (2 conditions, branche qui fusionne) est refusée à l'enregistrement ; requêtes filtrées par utilisateur |
| N3 (#107) | Endpoint `about.json` généré depuis le registre | Orion | 3 | M2 | Must | 11/12 → 12/12 | N1 (#106), D9 (#90), C2 (#102) | Un nœud enregistré apparaît dans `about.json` sans autre modification |
| N7 (#110) | Nœud condition : égal, contient, supérieur à | Lucas | 3 | M2 | Must | 11/12 | N1 (#106) | Deux successeurs ; tests des deux branches |
| N5 (#134) | Validation des key paths à l'enregistrement : référence non déclarée refusée | Orion | 3 | M3 | Must | 16/12 → 17/12 | N4 (#108), N1 (#106) | Test : `{{ node_2.inconnu }}` refusé avec un message clair |
| N8 (#175) | `HOWTOCONTRIBUTE.md` : ajouter un Service, une Action, une REAction, un type de nœud | Orion | 4 | M3 | Must | 04/01 | N5 (#134) | Un autre membre ajoute un nœud en suivant la procédure |
| N9 (#176) | ENG-EXT : `docs/features/ENG-EXT.md`, répétition de l'ajout d'un nœud en direct | Orion | 3 | M3 | Must | 07/01 → 08/01 | N8 (#175) | Le commit du dernier nœud ne touche que le nœud et son enregistrement |

### E7. Hooks et exécution asynchrone : ENG-ASYNC, ENG-RETRY

File de travail, worker, polling dédupliqué, exécution des runs, retries. Porteur : Thiago.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| X1 (#111) | ENG-ASYNC : file de travail choisie par l'ADR, ajoutée au compose | Thiago | 3 | M2 | Must | 08/12 → 09/12 | D7 (#88), F2 (#94) | La file démarre avec le compose |
| X2 (#112) | ENG-ASYNC : worker séparé, capacité réglée par configuration | Thiago | 4 | M2 | Must | 09/12 → 10/12 | X1 (#111), S1 (#99) | Changer une variable change le nombre de runs en parallèle |
| X7 (#113) | Client HTTP sortant commun avec timeouts bornés et documentés | Lucas | 2 | M2 | Must | 09/12 | F1 (#93) | Tous les connecteurs passent par lui ; un tiers muet coupe au timeout |
| X4 (#115) | Planificateur de polling des Actions, déduplication par identifiant d'occurrence | Thiago | 4 | M2 | Must | 09/12 | X1 (#111), N1 (#106), N2 (#96), D7 (#88) | Test : la même issue vue deux fois ne lance qu'un run |
| X3 (#114) | Exécuteur de run : trigger, condition, réactions, résultat de chaque nœud enregistré | Thiago | 4 | M2 | Must | 10/12 → 11/12 | X2 (#112), N6 (#109), N2 (#96), D10 (#91) | Un run réussi et un run en échec sont enregistrés selon l'ADR |
| X5 (#136) | Workflow MVP de bout en bout sur le compose : issue GitHub, condition, Discord et commentaire | Orion, Lucas, Thiago | 2 | M2 | Must | 11/12 | X3 (#114), X4 (#115), V2 (#117), V3 (#118), K1 (#105), N4 (#108), W3 (#135), F5 (#100), MB2 (#132) | Le workflow tourne sans client ouvert, sur un clone frais |
| X6 (#139) | API de l'historique des runs d'un workflow | Thiago | 3 | M3 | Must | 15/12 | X3 (#114), C2 (#102) | Contrat étendu dans une PR dédiée ; pagination |
| X8 (#157) | ENG-ASYNC : worker arrêté, travail mis en file, redémarrage sans perte | Thiago | 3 | M3 | Must | 07/01 | X3 (#114) | Scénario rejouable en démo, test automatisé |
| X9 (#158) | ENG-ASYNC : `docs/features/ENG-ASYNC.md` | Thiago | 2 | M3 | Must | 14/01 → 15/01 | X8 (#157) | Où observer chaque critère |
| R2 (#202) | ENG-RETRY : REActions à effet de bord protégées contre les doublons | Thiago | 6 | M3 | Could | **ne tient pas** | R1 (#201) | Mécanisme expliqué, test du double envoi |
| R3 (#203) | ENG-RETRY : dead letter, inspection et rejeu, `docs/features/ENG-RETRY.md` | Thiago | 6 | M3 | Could | **ne tient pas** | R1 (#201) | Run en dead letter rejoué avec succès après correction |
| R1 (#201) | ENG-RETRY : retries bornés à délais croissants, politique en configuration | Thiago | 6 | M3 | Could | **ne tient pas** | X3 (#114), D10 (#91) | Politique annoncée avant la panne provoquée |

### E8. Connecteurs des 5 services

GitHub, Discord, Gmail, Google Calendar, Spotify : Actions et REActions. Porteur : Thiago.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| V1 (#116) | GitHub : app OAuth et Action « nouvelle issue » (polling avec ETag) | Lucas | 4 | M2 | Must | 10/12 | N1 (#106), D11 (#92), X7 (#113), D8 (#89) | Une issue ouverte publie `title`, `labels`, `url`, `number` |
| V2 (#117) | GitHub : REAction « commenter une issue » | Lucas | 2 | M2 | Must | 10/12 | V1 (#116) | Commentaire posté avec un texte qui contient un key path |
| V3 (#118) | Discord : REAction « envoyer un message » par webhook de salon | Thiago | 2 | M2 | Must | 10/12 | N1 (#106), D11 (#92), X7 (#113) | Message posté dans un salon de test |
| V4 (#150) | GitHub : REAction « créer une issue » et Action « run en échec » | Thiago | 6 | M3 | Must | 16/12 → 17/12 | V1 (#116) | Workflow « CI cassée » rejoué sur notre propre dépôt |
| V5 (#151) | Discord : bot et Action « nouveau message dans un salon » | Thiago | 4 | M3 | Must | 18/12 → 21/12 | V3 (#118) | Message vu une fois, jamais retraité |
| V6 (#152) | Gmail : client OAuth Google et Action « mail reçu » | Thiago | 6 | M3 | Must | 21/12 → 24/12 | K4 (#148) | Mail filtré publie `from`, `subject`, `message_id` ; question 1 des services tranchée |
| V9 (#155) | Spotify : app OAuth, Action « titre liké » et REAction « ajouter à une playlist » | Lucas | 6 | M3 | Must | 21/12 → 24/12 | K4 (#148) | Question 3 des services tranchée ; chemins d'API de 2026 |
| V7 (#153) | Gmail : REAction « envoyer un mail » | Thiago | 3 | M3 | Must | 24/12 → 28/12 | V6 (#152) | Mail envoyé avec un objet issu d'un key path |
| V8 (#154) | Google Calendar : Action « événement imminent » et REAction « créer un événement » | Lucas | 6 | M3 | Must | 29/12 → 04/01 | V6 (#152) | Les deux nœuds apparaissent dans `about.json` |
| V11 (#156) | Contrôle des seuils : S ≥ 5 dont 3 en OAuth2, A + R ≥ 10 sur le client le moins complet | Thiago | 1 | M3 | Must | 06/01 | V4 (#150), V5 (#151), V7 (#153), V8 (#154), V9 (#155) | Décompte écrit, vérifié sur le web et le mobile |
| V10 (#200) | Actions et REActions au-delà de 10, puisées dans la réserve | Lucas | 6 | M3 | Should | 08/01 → 12/01 | V11 (#156) | Chaque ajout a un workflow qui le justifie |

### E9. Client web Angular

Parcours complet, builder, i18n, WCAG AA. Porteur : Guillaume.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| W1 (#119) | Squelette Angular : routeur, intercepteur d'auth, Transloco fr/en, ESLint | Guillaume | 4 | M2 | Must | 06/12 → 07/12 | — | Lint et tests passent ; bascule fr/en sans rechargement |
| W2 (#124) | Écrans d'inscription et de connexion | Guillaume | 3 | M2 | Must | 08/12 | W1 (#119), C3 (#123) | Erreurs du serveur affichées ; aucune chaîne en dur |
| W3 (#135) | Web : liste des workflows, activer et désactiver | Guillaume | 3 | M2 | Must | 08/12 | W2 (#124), C1 (#98) | Activation visible immédiatement ; aucune chaîne en dur |
| W4 (#125) | Écran des services : relier un compte par OAuth2 | Guillaume | 2 | M2 | Must | 12/12 → 13/12 | W2 (#124), K1 (#105) | Le compte GitHub se relie depuis le web |
| W5 (#137) | Builder v0 : trigger, condition, réactions, paramètres lus dans `about.json` | Guillaume | 4 | M3 | Must | 15/12 | W3 (#135), N3 (#107), N4 (#108) | Le workflow MVP se crée depuis le web ; aucun catalogue codé en dur |
| W7 (#160) | Web : historique des runs d'un workflow | Guillaume | 4 | M3 | Must | 16/12 → 21/12 | W3 (#135), X6 (#139) | Succès et échec de chaque nœud visibles |
| W6 (#159) | Builder : réordonner (glisser-déposer et boutons clavier), branches, insertion de key paths | Guillaume | 8 | M3 | Must | 21/12 → 23/12 | W5 (#137), N5 (#134) | Workflow de 4 réactions créé au clavier seul |
| W9 (#162) | Web : responsive et cohérence visuelle avec le mobile | Guillaume | 4 | M3 | Must | 28/12 → 29/12 | W6 (#159) | Parcours complet sur mobile, tablette et bureau |
| W8 (#161) | Web : connexion OIDC et confirmation de compte | Guillaume | 3 | M3 | Must | 04/01 | S4 (#145), S5 (#146) | Parcours d'inscription complet depuis le web |
| W10 (#163) | Web : audit WCAG AA et corrections, deux langues sur tout le parcours | Guillaume | 6 | M3 | Must | 04/01 → 05/01 | W9 (#162), W8 (#161) | `docs/accessibility/` : outil, écrans, corrigé, non corrigé et pourquoi |

### E10. Client mobile Flutter

Liste, activation, historique des runs, i18n, WCAG AA, APK. Porteur : Lucas.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| MB1 (#128) | Squelette Flutter : `gen-l10n` fr/en, adresse du serveur configurable | Lucas | 4 | M2 | Must | 04/12 | — | L'application démarre ; l'adresse du serveur se change dans les réglages |
| MB2 (#132) | Mobile : connexion, liste des workflows, activer et désactiver | Lucas | 4 | M2 | Must | 08/12 → 09/12 | MB1 (#128), C4 (#129) | Tests widget avec `MockClient` et `meetsGuideline` |
| MB3 (#164) | Mobile : historique des runs d'un workflow | Lucas | 4 | M3 | Must | 16/12 → 17/12 | MB2 (#132), X6 (#139) | Le mobile montre ce que le workflow a fait |
| MB5 (#166) | Mobile : responsive et cohérence visuelle avec le web | Lucas | 3 | M3 | Must | 17/12 → 18/12 | MB3 (#164) | Téléphone et tablette, portrait et paysage |
| MB4 (#165) | Mobile : connexion OIDC | Lucas | 4 | M3 | Must | 24/12 → 29/12 | S5 (#146), MB2 (#132) | Connexion OIDC depuis l'APK |
| MB6 (#167) | Mobile : audit WCAG AA et corrections, deux langues sur tout le parcours | Lucas | 6 | M3 | Must | 04/01 → 05/01 | MB5 (#166), MB4 (#165) | `docs/accessibility/` : outil, écrans, corrigé, non corrigé et pourquoi |
| MB8 (#204) | 3e langue sur les deux clients | Guillaume | 3 | M3 | Could | **ne tient pas** | W10 (#163), MB6 (#167) | Parcours complet dans la 3e langue |

### E11. Exploitation et sécurité : SYS-HEALTH, SYS-SECRETS, SEC-DEPS, SYS-BACKUP

Features additionnelles d'exploitation et leurs preuves. Porteur : Lucas.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| H1 (#133) | SYS-HEALTH : endpoint de santé par dépendance (BDD, OIDC, file), réponse en moins d'1 s | Guillaume | 4 | M3 | Must | 15/12 → 16/12 | S1 (#99), X1 (#111) | Base arrêtée : identifiée, statut en échec, réponse < 1 s, aucun secret |
| SS1 (#142) | SYS-SECRETS : scan des secrets du contenu et de l'historique en CI | Lucas | 1 | M3 | Must | 15/12 | F8 (#101) | Scan propre, ou secret historique documenté comme révoqué |
| SS2 (#169) | SYS-SECRETS : clone frais lancé depuis `.env.example`, aucun secret dans les logs d'un run | Lucas | 4 | M3 | Must | 15/12 → 16/12 | SS1 (#142), X5 (#136) | Scénario de l'évaluateur rejoué, grep des logs vide |
| DP1 (#144) | SEC-DEPS : scan des dépendances du serveur et des deux clients en CI, seuil bloquant | Thiago | 4 | M3 | Must | 29/12 → 30/12 | F8 (#101), F9 (#121), F10 (#131) | Une dépendance vulnérable connue bloque la PR |
| H2 (#168) | SYS-HEALTH : healthchecks du compose, démo arrêt de la BDD, `docs/features/SYS-HEALTH.md` | Guillaume | 3 | M3 | Must | 30/12 | H1 (#133) | Où observer chaque critère |
| SS3 (#170) | SYS-SECRETS : `docs/features/SYS-SECRETS.md` | Lucas | 2 | M3 | Must | 05/01 → 06/01 | SS2 (#169) | Où observer chaque critère |
| DP2 (#171) | SEC-DEPS : rapport accessible, findings acceptés justifiés, veille des vulnérabilités | Thiago | 3 | M3 | Must | 05/01 | DP1 (#144) | Le finding le plus grave est expliqué |
| B1 (#189) | SYS-BACKUP : sauvegardes horodatées planifiées hors du conteneur BDD | Lucas | 4 | M3 | Should | 06/01 → 07/01 | F2 (#94) | Une sauvegarde par période, stockée hors du conteneur |
| B2 (#190) | SYS-BACKUP : restauration en une commande, démo destruction puis restauration | Lucas | 4 | M3 | Should | 07/01 → 08/01 | B1 (#189) | Le produit repart sur les données précédentes |
| DP3 (#172) | SEC-DEPS : note de preuve `docs/security/SEC-DEPS.md` | Thiago | 3 | M3 | Must | 14/01 | DP2 (#171) | Au format de `area-security_evidence.pdf` |
| B3 (#191) | SYS-BACKUP : perte maximale, jetons dans les dumps, `docs/features/SYS-BACKUP.md` | Lucas | 2 | M3 | Should | 14/01 | B2 (#190), K3 (#141) | Perte maximale déduite du planning des sauvegardes |

### E12. Données personnelles et administration : SEC-GDPR, ENG-ADMIN

Features additionnelles Should côté utilisateur et support. Porteur : Orion.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| AD1 (#196) | ENG-ADMIN : rôle administrateur et zone d'administration protégée | Guillaume | 4 | M3 | Should | 05/01 → 06/01 | S3 (#104) | Un utilisateur normal est refusé |
| AD2 (#197) | ENG-ADMIN : désactiver un utilisateur ou un service, effets sur l'auth et les AREA | Guillaume | 6 | M3 | Should | 06/01 → 11/01 | AD1 (#196) | Utilisateur désactivé ne se connecte plus ; AREA du service désactivé ne se déclenchent plus |
| P1 (#192) | SEC-GDPR : inventaire des données personnelles (finalité, lieu, rétention) | Orion | 3 | M3 | Should | 11/01 → 12/01 | N2 (#96) | Inventaire commité |
| AD3 (#198) | ENG-ADMIN : inspection des AREA sans jetons, journal d'audit | Guillaume | 4 | M3 | Should | 11/01 → 12/01 | AD1 (#196) | Chaque action admin enregistre acteur et date |
| P3 (#194) | SEC-GDPR : suppression complète du compte, révocation des jetons délégués | Orion | 6 | M3 | Should | 14/01 → 15/01 | P1 (#192), K3 (#141) | Après suppression, la base ne contient que ce qui est documenté |
| P4 (#195) | SEC-GDPR : rétention des runs appliquée, sort des sauvegardes, note de preuve | Orion | 4 | M3 | Should | **ne tient pas** | P3 (#194), B1 (#189) | `docs/security/SEC-GDPR.md` au format du sujet |
| AD4 (#199) | ENG-ADMIN : écrans web d'administration, `docs/features/ENG-ADMIN.md` | Guillaume | 6 | M3 | Should | **ne tient pas** | AD2 (#197), AD3 (#198) | Où observer chaque critère |
| P2 (#193) | SEC-GDPR : export des données depuis le web, fichier lisible par machine | Orion | 4 | M3 | Should | **ne tient pas** | P1 (#192) | Export JSON téléchargé depuis le web |

### E13. Documentation, jalons et soutenance

Docs livrables, plan mis à jour, post-mortem, démos. Porteur : Orion.

| Clé | Tâche | Qui | h | Jalon | Case | Dates | Dépend de | Terminé quand |
|---|---|---|---|---|---|---|---|---|
| J1 (#126) | `docs/architecture/` v0 : modèle de workflow et sémantique d'échec | Orion | 2 | M2 | Must | 08/12 | D5 (#86), D10 (#91) | Le modèle et la sémantique d'échec sont décrits, avec renvoi aux ADR |
| J4 (#127) | Plan mis à jour et analyse des changements depuis M1 | Orion | 2 | M2 | Must | 10/12 | — | `planning/` : ce qui a changé, la preuve qui l'a fait changer, son coût |
| J5 (#138) | Révision de la sélection de features (dernière possible) et répétition de la démo M2 | Tous | 1 | M2 | Must | 12/12 | J4 (#127), X5 (#136) | Sélection confirmée ou modifiée dans `planning/moscow-features.md` |
| J6 (#185) | Rétrospective M2 | Tous | 1 | M3 | Must | 15/12 | J5 (#138) | Trois actions décidées, reportées dans le board |
| J8 (#182) | `docs/architecture/` complète : moteur, persistance, features et où les observer | Orion | 4 | M3 | Must | 05/01 | J1 (#126), N2 (#96) | Chaque critère d'acceptation a un endroit où l'observer |
| J11 (#183) | Workflow de démo finale (≥ 4 réactions) et enregistrement de secours | Thiago | 4 | M3 | Must | 05/01 → 06/01 | V7 (#153), V8 (#154) | Mail → issue → Discord → événement → réponse, enregistré en vidéo |
| J7 (#181) | README complet : installation, exploitation, API, commandes, endpoints, artefacts | Thiago | 4 | M3 | Must | 08/01 → 12/01 | F13 (#179) | Un membre qui ne l'a pas écrit lance tout en le suivant |
| J9 (#184) | Planning final réel : prévu contre réalisé | Orion | 3 | M3 | Must | 08/01 | — | Board, WBS et MoSCoW reflètent ce qui s'est passé |
| J10 (#187) | Post-mortem | Tous | 3 | M3 | Must | 12/01 | J9 (#184) | Ce qui a réussi, échoué, changé, quelle preuve, ce qu'on referait autrement |
| J12 (#188) | Présentation, démo live et répétition de la défense individuelle | Tous | 4 | M3 | Must | 13/01 | J11 (#183), D14 (#186) | Chaque membre défend une décision à laquelle il a contribué |

