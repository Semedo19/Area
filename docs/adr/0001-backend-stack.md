# 0001. Langage du serveur d'application

- **Statut :** Proposé ; ses trois points laissés ouverts sont tranchés par l'ADR 0006 (contrat écrit en premier),
  l'ADR 0015 (routeur) et l'ADR 0017 (pilote PostgreSQL)
- **Date :** 2026-11-30
- **Décideurs :** Guillaume, Lucas, Orion, Thiago
- **Pourquoi un ADR :** le langage du serveur conditionne tous les services, les bibliothèques (OAuth2, OIDC,
  PostgreSQL, OpenAPI), la CI et les images Docker. Le changer en cours de projet voudrait dire tout réécrire.

## Contexte

- Le serveur d'application porte toute la logique métier : comptes, OAuth2 et OIDC, moteur de workflow, hooks qui
  tournent sans client ouvert, description OpenAPI servie.
- Architecture en **microservices**, retenue par l'équipe. Elle sera justifiée dans un ADR dédié, numéroté à partir
  de 0005 (voir #44). Chaque service est un conteneur de plus dans le Docker Compose, et une étape de plus dans la
  CI.
- Fonctionnalités additionnelles retenues qui touchent le serveur : ENG-ASYNC (worker séparé), ENG-EXT,
  SEC-CRYPTO, SEC-DEPS, SYS-HEALTH (voir `planning/moscow-features.md`).
- Équipe de 4, tous débutants sur les technos comparées. Environ 7 semaines entre M1 (30/11) et M3 (18/01).

## Options envisagées

Quatre spikes de 30 minutes (`spikes/*/SPIKE.md`, comparés dans `spikes/DISTANCE.md`), puis une matrice de décision
pondérée (`decision/matrix-backend.md`, total sur 90).

| Option | Matrice | Pour | Contre |
| ------ | ------- | ---- | ------ |
| Go | 79 | binaire statique et image Docker de quelques Mo ; goroutines pour les hooks ; tests HTTP dans la bibliothèque standard | OpenAPI via un outil externe ; plus de code à écrire qu'avec un framework complet |
| Rust / axum | 75 | sécurité mémoire garantie à la compilation ; binaire natif léger | ~15 min sur 30 perdues à l'installation d'axum ; compilation longue, répétée pour chaque service en CI |
| Ruby | 69 | lisible ; écosystème de test très mûr (RSpec, rack-test) | spike en socket brut, une requête à la fois ; tâches de fond via Sidekiq et Redis |
| C# / ASP.NET Core | 55 | cible atteinte en ~10 min ; OIDC, OAuth2 et OpenAPI fournis par le framework | runtime lourd (~200 Mo par image), multiplié par le nombre de services ; configuration en couches déroutante |

## Décision

> Nous écrivons les services du serveur en **Go**.

Raisons qui ont tranché (détail dans `decision/recommendation-backend.md`) :
- **Coût d'infrastructure** : un binaire statique et une image de quelques Mo par service. En microservices, ce
  coût se multiplie par le nombre de services.
- **Temps de développement** : cible du spike atteinte en ~15 minutes avec la seule bibliothèque standard, sans
  framework à installer.
- **Hooks sans service en plus** : les goroutines suffisent pour le polling et les tâches de fond.

L'écart avec Rust est faible : sans le feeling personnel, Go et Rust sont à 67 contre 66. Le choix repose sur les
critères ci-dessus, où Go est devant.

Options écartées, pour ce projet :
- **Rust** : le plus sûr (5 contre 4), mais une équipe débutante sur sept semaines ne peut pas payer la
  courbe d'apprentissage et une compilation longue répétée pour chaque service en CI.
- **Ruby** : un service en plus (Sidekiq et Redis) pour les tâches de fond qu'exigent les hooks et ENG-ASYNC, et un
  typage dynamique qui laisse passer des erreurs jusqu'à l'exécution.
- **C#** : le framework le plus complet, mais une image d'environ 200 Mo par service, multipliée par le nombre de
  services, et une configuration en couches qui a écrasé un réglage sans prévenir pendant le spike.

## Conséquences

- **Positives :**
  - images Docker légères et démarrage rapide de chaque service ;
  - les hooks et le worker (ENG-ASYNC) tournent avec des goroutines, sans file de tâches externe imposée par le
    langage ;
  - tests HTTP et audit des dépendances (`govulncheck`) fournis par l'outillage officiel.
- **Négatives :**
  - **sécurité moins garantie qu'avec Rust** : aucune protection à la compilation contre les accès concurrents.
    Nous ajoutons `go vet`, `govulncheck` et les tests avec `-race` dans la CI, à chaque contribution (SEC-DEPS).
  - **pas de framework complet** pour l'authentification ni pour l'OpenAPI : plus de code à écrire et à relire.
    Nous utilisons `golang.org/x/oauth2`, `go-oidc` et un code serveur généré depuis le contrat (`oapi-codegen`).
- **Neutres :**
  - routeur : le `http.ServeMux` de la bibliothèque standard, retenu par l'ADR 0015 ;
  - contrat OpenAPI écrit en premier (spec-first), confirmé par l'ADR 0006 ;
  - accès à PostgreSQL : le pilote `pgx` v5, retenu par l'ADR 0017.
