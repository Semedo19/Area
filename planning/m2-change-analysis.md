# Analyse des changements depuis M1

Livrable M2 du sujet (`area-project.pdf`) : un plan mis à jour, et l'analyse écrite des changements qui comptent.
Pour chacun : ce qui a changé, la preuve qui l'a fait changer, et ce que ça coûte.

Le plan validé à M1 (30/11) est `planning/board-project.md`, calculé depuis `planning/tools/plan_data.py`. Il a été
révisé deux fois : le 03/12, puis à M2 le 14/12. Les tâches vivent dans le GitHub Project #5 de `Semedo19/Area`,
synchronisé avec le plan par `planning/tools/create_issues.py --sync`.

Sources des chiffres : les dates cibles du Project (celles de la révision du 03/12) et les dates de fermeture des
issues, relevées le 14/12. Nous ne mesurons pas les heures réellement passées : un retard se lit en jours, pas en
heures.

## 1. Résumé

| # | Changement | Date | Preuve | Coût |
|---|---|---|---|---|
| 1 | Travail sur `Semedo19/Area`, recopié vers le dépôt de rendu ; board recréé dans le Project #5 | 03/12 | impossible de protéger `main` sans droits d'administration sur le dépôt de rendu | une CI rouge sur `main` bloque le miroir pour tous les merges suivants |
| 2 | Zones échangées, deux clients à M2, 6 h par jour jusqu'à M2 | 03/12 | aucune tâche M2 commencée au 03/12 | week-ends de M2 pris, builder repoussé, Thiago sans marge |
| 3 | Le travail imprévu de M2 : 11 issues et 10 ADR hors du plan | 04/12 → 14/12 | issues fermées hors du découpage | retards d'un jour et demi en moyenne, aucune marge le jour de M2 |
| 4 | Douze tâches de revue reportées à M3 | 11/12 → 14/12 | issues ouvertes après le 03/12 | 28 h de plus à M3 |
| 5 | ENG-RETRY retirée, SEC-GDPR avant ENG-ADMIN | 14/12 | ENG-RETRY sans aucune heure planifiée | 2 points, plus de case Could |
| 6 | 20 h par semaine à M3, fêtes comprises | 14/12 | les Should ne tenaient pas avant le 15/01 | fêtes non allégées, Orion à 100 % et au travail les 24 et 31/12 |

## 2. Avant M2

### 2.1. Dépôt de travail et board

- **Ce qui a changé** : l'équipe travaille sur `Semedo19/Area`. À chaque push sur `main`, `.github/workflows/mirror.yml`
  recopie toutes les branches vers le dépôt de rendu (`EpitechPGE3-2026/G-YEP-500-PAR-5-1-area-10`). Le board de M1
  (Project 679 de l'organisation) est abandonné ; le découpage a été recréé le 03/12 dans le Project #5 de
  `Semedo19`, soit 136 issues (13 épopées, 123 tâches), avec leurs dépendances et leurs champs.
- **Pourquoi** : il fallait protéger la branche `main` (revue obligatoire, ni push forcé ni suppression), et
  personne dans l'équipe n'a les droits d'administration sur le dépôt de rendu. Sur `Semedo19/Area`, Thiago est
  administrateur : la protection y est en place (ruleset `protect-main`, actif depuis le 03/12, `planning/vcs-choice.md` sur `main`).
- **Ce que ça coûte** :
  - les issues et les PR restent sur `Semedo19/Area` : le dépôt de rendu n'a que l'historique git ;
  - depuis #159, le miroir attend que la CI de `main` soit verte. Une CI rouge bloque donc le dépôt de rendu pour
    tous les merges suivants, même sans rapport : le 12/12, #222 à #229 n'y sont arrivés qu'après deux heures,
    à cause d'un 429 de Maven Central dans la CI mobile ;
  - deux numérotations d'issues coexistent dans l'historique : celle du dépôt de rendu (jusqu'à M1) et celle de
    `Semedo19/Area`.

### 2.2. Révision du 03/12 : zones, périmètre et rythme

Détail dans `planning/board-project.md`, en tête.

- **Ce qui a changé** :
  - Guillaume prend le client web, Lucas le client mobile, Thiago la base, Docker, la CI, les connecteurs et le
    worker ; Orion garde le cœur du serveur ;
  - M2 doit livrer les deux clients avec un parcours utilisable ;
  - jusqu'à M2 : 6 h par jour de semaine, 2 h par jour de week-end, et Guillaume ne travaille ni le jeudi ni le
    vendredi.
- **Preuve** : au 03/12, aucune tâche de M2 n'avait commencé, alors que le plan en prévoyait dès le 01/12.
- **Ce que ça coûte** : M2 planifié à 95 % de la capacité (158 h pour 167 h), week-ends compris ; le builder v0
  repoussé au 15/12 ; l'intégration du 11/12 sans Guillaume ; Thiago sans marge sur M3.

## 3. Le bilan de M2

### 3.1. Ce qui était prévu est livré, avec un jour et demi de retard en moyenne

Les 54 tâches de M2 du plan sont fermées au 14/12, dont le builder v0 (W5), sorti de M2 le 03/12 et revenu dedans.

Retard à la fermeture, par rapport à la date cible du 03/12 (53 tâches qui en avaient une) :

| Retard | Tâches |
|---|---|
| en avance | 3 |
| à la date | 9 |
| 1 jour | 17 |
| 2 jours | 12 |
| 3 jours | 9 |
| 4 à 6 jours | 3 |

Moyenne : 1,5 jour ; médiane : 1 jour. Par membre, la moyenne va de 1,3 jour (Lucas, Orion) à 1,8 jour (Guillaume).

Le retard qui compte est celui du workflow de bout en bout (X5, #70) : prévu le 11/12, fermé le 14/12, le jour de
M2. Les tâches qui le bloquaient (exécuteur des runs, liaison OAuth2, API des workflows, REActions GitHub et
Discord) ont toutes fini le 12/12, un à deux jours après leur date cible. L'intégration et la répétition de la démo se
sont donc tassées sur les deux derniers jours.

- **Ce que ça coûte** : le plan disait déjà « aucune marge » pour M2, et c'est ce qui s'est passé. Le retard ne
  s'est pas accumulé au point de manquer M2, mais il a pris les week-ends et le jour de M2 lui-même.
- **Ce qu'on en tire pour M3** : les estimations de M3 viennent du découpage de M1 et n'ont pas été revues. Un
  retard d'un jour et demi par tâche, sur les 78 tâches qui restent, ne tient que grâce à la réserve des
  week-ends (section 5).

Une seule réaffectation : l'ADR du contrat API (D3, #18), prévu pour Lucas, a été pris par Guillaume le 04/12.

### 3.2. Le travail que le plan ne prévoyait pas

**Onze issues de M2 hors du découpage**, toutes fermées :

| Domaine | Issues | Pourquoi elles sont apparues |
|---|---|---|
| Connecteurs | #205, #214, #230 | L'ADR 0005 isole les connecteurs dans leur propre service, mais le plan n'avait aucune tâche pour l'API interne qui les relie à l'API, au planificateur et au worker (ADR 0022), ni pour donner à chaque nœud le client de la Subscription de son utilisateur. Le workflow de bout en bout en dépendait. |
| CI et miroir | #159, #169, #187, #231 | Le miroir conditionné à la CI, le lint des contrats, et deux pannes de cache de la CI mobile (429 de Maven Central) |
| Décisions | #156, #157, #185 | HTTP en clair sur l'APK (ADR 0024), source des traductions, renvois entre ADR |
| Serveur | #235 | Alignement sur le contrat (cookie effacé sur un `401`) |

**Dix ADR hors du plan.** Le plan de M1 prévoyait les ADR des questions du sujet (D2 à D10, soit neuf ADR) et le
choix des services (D11). En plus : 0014 (rôles en base), 0015 (routeur, logs, configuration), 0016 (liaison OAuth2
terminée par le client), 0017 (pilote et migrations), 0018 (interface de l'API), 0020 (hachage des mots de passe),
0021 (UI web), 0022 (API interne des connecteurs), 0023 (validation par les connecteurs) et 0024 (HTTP en clair sur
le mobile).

- **Preuve** : ces issues et ces ADR sont tous apparus en faisant, en général à la revue d'une PR. Aucun ne vient d'un
  changement du sujet.
- **Ce que ça coûte** : ce travail a été absorbé dans les mêmes jours que les tâches prévues, d'où les retards de
  3.1. On ne peut pas le chiffrer en heures.
- **Ce qu'on en tire** : notre découpage prévoyait les décisions demandées par le sujet, pas celles qu'impose notre
  propre architecture. Le découpage en services (ADR 0005) a coûté une API interne entière que personne n'avait
  planifiée.

### 3.3. Ce que M2 laisse ouvert

- **La revue a produit du travail pour M3.** Douze issues ouvertes depuis le 03/12, en général pour ne pas annuler
  les approbations d'une PR avant M2 : #158, #168, #196, #197, #210, #216, #217, #221, #239, #240, #242 et #245.
  Elles entrent dans le plan sous des clés à elles, pour 28 h estimées le 14/12, à confirmer par leur porteur.
- **#250** (détail d'un workflow sur le mobile), ouverte le 14/12 pour le jalon M2, hors du plan.
- **L'historique des runs** n'a pas encore d'écran : les runs s'observent en base (X6, MB3 et W7 sont à M3, comme
  prévu).

## 4. Révision du 14/12

### 4.1. Sélection des features

Décidée en équipe le 14/12, détaillée dans `planning/moscow-features.md` (section 6, sur `main`).

- **Ce qui a changé** : ENG-RETRY (Could) sort de la sélection ; SEC-GDPR passe avant ENG-ADMIN ; des heures en
  plus pour finir les Should.
- **Preuve** : au plan du 03/12, ENG-RETRY n'avait aucune heure avant le 15/01, SEC-GDPR en manquait 8 et ENG-ADMIN 6.
  Une feature incomplète compte 0.
- **Ce que ça coûte** : 2 points (19 → 17, le seuil D ≥ 8 reste tenu par les Must seules) ; plus de case Could ;
  une REAction peut être exécutée deux fois après un délai dépassé, comme l'ADR 0013 l'accepte sans ENG-RETRY.

### 4.2. Capacité de M3

- **Ce qui a changé** : 20 h par semaine pour chacun, fêtes comprises, au lieu de la moitié du 21/12 au 01/01.
  Les week-ends ne sont plus planifiés : ils servent de réserve. Guillaume travaille du lundi au mercredi, 20 h au
  lieu de 18 h. Le 25/12 et le 01/01 restent chômés pour tous, les 24 et 31/12 pour Lucas et Thiago seulement.
  Orion travaille ces deux jours : sans eux, il lui manquait 8 h, et trois tâches de SEC-GDPR (P2, P4, P5)
  passaient après le 15/01. Redistribuer ces tâches ne suffisait pas : elles attendent l'inventaire de SEC-GDPR
  (P1), qu'Orion ne peut faire qu'après ses Must.
- **Preuve** : avec la capacité du 03/12, les Should de M3 ne tenaient pas avant le 15/01 (4.1).
- **Ce que ça coûte** : sur M3, 16 h de plus pour Orion, 8 h pour Lucas et Thiago, 27 h pour Guillaume, prises
  sur les fêtes.

| Membre | Capacité M3 au 03/12 | Au 14/12 |
|---|---|---|
| Orion | 72 h | 88 h |
| Guillaume | 66 h | 93 h |
| Lucas | 72 h | 80 h |
| Thiago | 72 h | 80 h |

Ces heures couvrent les 8 h et 6 h décidées pour SEC-GDPR et ENG-ADMIN à la révision de la sélection.

## 5. Le plan de M3 qui en résulte

Recalculé le 14/12 par `planning/tools/schedule.py` : chaque tâche de M3 tient avant le 15/01. Le détail, tâche par
tâche, est dans `planning/board-project.md` (sections 7, 8 et 10).

| Membre | Capacité | Planifié | Marge | Dernière Must | Dernière Should |
|---|---|---|---|---|---|
| Orion | 88 h | 88 h | 0 h | 08/01 | 15/01 |
| Guillaume | 93 h | 72 h | 21 h | 29/12 | 05/01 |
| Lucas | 80 h | 72 h | 8 h | 05/01 | 12/01 |
| Thiago | 80 h | 76 h | 4 h | 14/01 | — |

Les risques, et la parade prévue :
- **Orion n'a aucune marge** : il prend sur ses week-ends ; au-delà, Guillaume reprend la partie web de l'export
  de SEC-GDPR (P2).
- **Les estimations de M3 n'ont pas été revues** (3.1) : un retard d'un jour et demi par tâche se rattrape sur les
  week-ends, pas sur les dates du plan.
- **Du travail imprévu va encore arriver** (3.2) : à M2, il est venu surtout des revues et de l'architecture des
  connecteurs. Il entre dans le plan à chaque révision, et la limite Need review du board le rend visible.
- **L'app GitHub de l'équipe doit exister avant le 05/01** (D15, #210) : GitHub ne donne plus de jeton sans
  expiration aux apps créées après, et l'ADR 0019 en dépend.
