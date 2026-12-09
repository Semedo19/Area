# Architecture

Documentation technique du serveur. Le sujet lui demande de couvrir le modèle de workflow et la sémantique d'échec,
le modèle de persistance et les structures importantes, les features additionnelles retenues avec l'endroit où
observer chaque critère d'acceptation, et les décisions d'architecture.

Les décisions se prennent dans les ADR (`docs/adr/`). Ces pages les rassemblent par sujet, pour suivre un workflow de
bout en bout sans relire chaque ADR. En cas d'écart, l'ADR et le contrat (`contracts/openapi.yaml`) font foi : la page
est à corriger.

Les endpoints sont écrits tels qu'on les appelle, sous `/api` (`servers` du contrat) : `POST /api/workflows` correspond
au chemin `/workflows` du contrat.

| Page | Contenu | État |
| ---- | ------- | ---- |
| [Modèle de workflow](workflow-model.md) | structure, identifiants et key paths, types, condition, validation à l'enregistrement, cycle de vie, données entre nœuds | v0, 09/12 |
| [Sémantique d'échec](failure-semantics.md) | classement des erreurs, nouvel essai, dead letter, jeton refusé, rejeu, statuts d'un run | v0, 09/12 |
| [Modèle de persistance](persistence-model.md) | tables, contraintes, cascades, droits par service | v0, 09/12 |
| Moteur et features additionnelles | file de travail, planificateur, worker ; critères d'acceptation et où les observer | à venir (#116) |

## Vue d'ensemble

Le serveur est découpé en quatre services Go qui partagent une base PostgreSQL, avec un rôle PostgreSQL par service
(ADR 0005). Le travail passe du planificateur au worker par une file River, stockée dans la même base (ADR 0010).

```mermaid
flowchart LR
  clients["Clients web et mobile"] -->|"HTTP (OpenAPI)"| api["API"]
  api -->|"catalogue, abonnements"| conn["Connecteurs"]
  sched["Planificateur"] -->|"polling des Actions"| conn
  worker["Worker"] -->|"REActions"| conn
  conn --> ext["Services tiers"]
  api --> db[("PostgreSQL<br/>et file River")]
  sched --> db
  worker --> db
```

| Service | Rôle dans un workflow |
| ------- | --------------------- |
| API | enregistre, valide, active et désactive les workflows ; sert les runs ; rejoue un run en échec |
| Planificateur | interroge chaque surveillance, enregistre les occurrences, crée les runs et leurs tâches River |
| Worker | exécute un run nœud par nœud et enregistre chaque étape |
| Connecteurs | déclarent le catalogue, détiennent les jetons, appellent les services et classent leurs erreurs |
