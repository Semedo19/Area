# Spike — Rust + axum

| | |
|---|---|
| Membre | Orion |
| Date | 2026-11-24 |
| Timebox | 30 min, durée imposée |
| Expérience préalable | Très peu en Rust, aucune en programmation réseau avec Rust |
| Versions | Rust 1.100.0 (édition 2024), axum 0.8.9, tokio 1.54.1, serde_json 1.0.154 |

## Cible

État au moment où le timer a sonné.

| Critère | Atteint |
|---|---|
| Serveur sur le port 8080 | oui |
| `GET /ping` répond exactement `{"status":"ok"}` | oui |
| Port lu depuis une variable d'environnement | oui |

## Où j'en étais quand le temps s'est écoulé

Les trois critères étaient atteints : le serveur axum lisait son port dans la variable d'environnement `PORT` et répondait `{"status":"ok"}` sur `GET /ping`.

## Ce qui a pris le plus de temps

L'installation du framework axum : environ 15 minutes sur les 30, parce que je n'avais pas bien compris la documentation d'installation.

## Ce qu'il faudrait pour aller plus loin

<!-- à remplir -->

## Modifications après la timebox

Ces changements ne comptent pas dans la distance parcourue.

- Écoute sur `0.0.0.0` au lieu de `127.0.0.1`, pour que le serveur soit joignable depuis un conteneur Docker.
- `main` renvoie un `Result` : les erreurs (port invalide, port déjà pris) sont remontées avec `?` au lieu de `.unwrap()`.
- Une valeur invalide de `PORT` arrête le serveur avec un message explicite, au lieu de retomber sur 8080.
- Retrait des dépendances `shuttle-runtime` et `shuttle-axum`, inutilisées.
