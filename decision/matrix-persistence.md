# Matrice de décision pondérée — persistance

> **Matrice individuelle de Lucas.** Le ticket #40 demande les matrices des quatre membres et l'analyse de leurs
> écarts. Ce fichier en est la première. Les notes de MongoDB ont été établies avec Orion, auteur de ce PoC.

Options : les trois bases des PoC persistance (#28), **PostgreSQL**, **MariaDB** et **MongoDB**.

Périmètre :
- **Versions** : chaque base tourne comme un service du Docker Compose, dans la version de son PoC : `postgres:17.6-alpine`, `mariadb:11.4.8` et `mongo:9.0.8`.
- **Hypothèse sur le backend** : la matrice backend (#39) n'est pas encore tranchée. Les notes qui dépendent du langage (pilotes, outils de migration) regardent donc les quatre candidats : C#, Go, Ruby et Rust.

## Sens de l'échelle

- **Poids** de 1 à 5 : plus il est haut, plus le critère compte.
- **Note** de 1 à 5 : **5 = meilleur**, pour tous les critères. Pour Infra Cost, une note haute veut donc dire un coût **faible**.
- **Total** = somme des notes × poids. **Le total le plus haut gagne.**

| Note | Signification |
| ---- | ------------- |
| 5 | Excellent : garanti par la base elle-même, éprouvé. |
| 4 | Bon : disponible avec un réglage ou un outil répandu, peu d'effort. |
| 3 | Correct : possible, avec un effort réel. |
| 2 | Faible : possible, mais coûteux ou fragile. |
| 1 | Mauvais : bloquant, ou tout est à construire. |

**Règle de preuve** : une note s'appuie sur le PoC quand il mesure le critère (« spike »), sinon sur la documentation ou l'écosystème (« doc »). On note la **base**, pas seulement le code minimal du PoC.

## Critères

| # | Critère | Poids | Ce qu'on regarde |
| - | ------- | ----- | ---------------- |
| C1 | Infra Cost | 3 | Ressources pour faire tourner la base dans Docker Compose : taille de l'image, services en plus (replica set), fonctionnalités réservées à une édition payante. |
| C2 | Development Time | 3 | Temps estimé dans le PoC pour atteindre la cible de #28, pilotes et outils de migration dans les langages backend candidats. |
| C3 | System Security | 5 | Utilisateur applicatif à moindres privilèges, résistance aux injections, chiffrement des connexions, stockage d'un jeton chiffré (SEC-CRYPTO). |
| C4 | Intégrité et contraintes | 4 | Ce que la base garantit seule, même si le serveur a un bug : clés étrangères, unicité pour dédupliquer les hooks, vérification de la structure du workflow, comportement à la suppression. |
| C5 | Feeling personnel | 3 | Ressenti sur la base : envie de l'utiliser, confiance pour la défendre en soutenance. |

**Total maximal** : 5 × (3 + 3 + 5 + 4 + 3) = **90**.

**Pourquoi ces poids** :
- **C3 à 5** : la base stocke les comptes et les jetons délégués des services tiers. Une fuite exposerait les comptes de tous les utilisateurs chez ces services. C'est le même poids que la sécurité dans la matrice backend.
- **C4 à 4** : la déduplication des hooks et la cohérence des workflows doivent tenir même si le serveur a un bug (#28 : « refusée par la base elle-même, pas par le code »).
- **C1, C2 et C5 à 3** : ils comptent, mais ne se paient qu'une fois ou restent atteignables avec les trois bases.

## Critères écartés

Ils ne départagent pas les trois options pour ce projet :
- **Simuler les flux et écrire des tests** : les trois bases se lancent en une commande Docker pour les tests. C4 le remplace (même poids que dans la matrice backend).
- **Performance** : quelques utilisateurs, workflows et événements, aucune charge où les écarts entre bases se verraient.
- **Montée en charge horizontale** : une seule instance de base suffit au produit et à la démo.
- **Sauvegarde et healthcheck** : chacune des trois fournit ses outils (`pg_dump`, `mariadb-dump`, `mongodump` ; `pg_isready`, `healthcheck.sh`, `ping`), voir « À noter » dans chaque `SPIKE.md`.

## Résultats

| Critère | Poids | PostgreSQL note | PostgreSQL total | MariaDB note | MariaDB total | MongoDB note | MongoDB total |
| ------- | ----- | --------------- | ---------------- | ------------ | ------------- | ------------ | ------------- |
| C1 Infra Cost | 3 | 4 | 12 | 4 | 12 | 3 | 9 |
| C2 Development Time | 3 | 4 | 12 | 4 | 12 | 1 | 3 |
| C3 System Security | 5 | 5 | 25 | 3 | 15 | 3 | 15 |
| C4 Intégrité et contraintes | 4 | 5 | 20 | 4 | 16 | 2 | 8 |
| C5 Feeling personnel | 3 | 3 | 9 | 4 | 12 | 1 | 3 |
| **Total (sur 90)** | | | **78** | | **67** | | **38** |

## Lecture des résultats

- **PostgreSQL arrive en tête (78)**, devant MariaDB (67). L'écart vient de la sécurité (C3) et de l'intégrité (C4) : les deux bases relationnelles sont proches ailleurs.
- **MongoDB est loin derrière (38)**, surtout sur le temps de développement (C2) et l'intégrité (C4) : pas de clé étrangère, et pas d'outil de migration identifié pour C#, Ruby et Rust.
- **Le classement ne dépend pas du feeling.** Sans C5, PostgreSQL obtient 69, MariaDB 55 et MongoDB 35 : l'ordre est le même.
- **La note C3 de MariaDB dépend d'un réglage.** Elle vient de l'utilisateur créé par l'image, qui reçoit `ALL PRIVILEGES`. Avec un utilisateur créé à la main et limité aux lectures et écritures, MariaDB pourrait monter à 4 en C3 et atteindre 72, toujours derrière PostgreSQL.

## Justification des notes

Les notes s'appuient sur les `SPIKE.md` des trois PoC (« spike ») ou sur la documentation (« doc »). Les faits cités sont détaillés en annexe.

### PostgreSQL — 78 / 90

- **Infra Cost, 4** (spike) : gratuit, un seul conteneur, image la plus légère des trois (278 Mo). Pas 5 : un serveur de base reste plus lourd qu'une base embarquée.
- **Development Time, 4** (spike + doc) : prérequis et critères 1 à 3 atteints dans la timebox, d'après les heures estimées. `psycopg` lit directement l'URL, et `RETURNING id` renvoie l'identifiant inséré. Les outils de migration des quatre langages candidats gèrent PostgreSQL. Pas 5 : l'utilisateur applicatif a demandé un script d'init et `ALTER DEFAULT PRIVILEGES`.
- **System Security, 5** (spike + doc) : depuis PostgreSQL 15, l'utilisateur applicatif ne peut pas créer de table (vérifié dans le PoC). Les requêtes sont paramétrées, et TLS est disponible.
- **Intégrité et contraintes, 5** (spike + doc) : clés étrangères, `UNIQUE` pour dédupliquer les hooks, `CHECK` sur la structure, et refus de supprimer un utilisateur qui a encore un workflow (observé en SQL). Les modifications de schéma sont transactionnelles.
- **Feeling personnel, 3** (spike) : avis neutre. La base est efficace une fois en place, mais la gestion des droits a été plus laborieuse que prévu.

### MariaDB — 67 / 90

- **Infra Cost, 4** (spike) : gratuit, un seul conteneur, image de taille comparable (327 Mo).
- **Development Time, 4** (spike + doc) : prérequis et critères 1 à 3 atteints dans la timebox, avec la mise en route la plus rapide (l'image crée l'utilisateur applicatif). Mais PyMySQL ne lit pas d'URL, l'identifiant passe par `lastrowid`, et un `UNIQUE` refuse une colonne `TEXT`.
- **System Security, 3** (spike) : l'utilisateur créé par l'image reçoit `ALL PRIVILEGES` sur la base, et peut créer et supprimer des tables (vérifié dans le PoC). Les moindres privilèges demandent de gérer les droits soi-même.
- **Intégrité et contraintes, 4** (spike + doc) : clés étrangères (InnoDB), `UNIQUE` et `CHECK` appliqués par la base, avec le même refus à la suppression (observé en SQL). Pas 5 : un `UNIQUE` sur `TEXT` exige une longueur de préfixe, et une modification de schéma ne s'annule pas par un `ROLLBACK`.
- **Feeling personnel, 4** (spike) : prise en main agréable, tout fonctionne vite avec les variables de l'image.

### MongoDB — 38 / 90

- **Infra Cost, 3** (spike + doc) : gratuit et un seul conteneur, mais c'est l'image la plus lourde (1,13 Go). Le chiffrement au repos est réservé à l'édition Enterprise, et les transactions comme la restauration à un instant précis exigent un replica set.
- **Development Time, 1** (spike + doc) : validateurs `$jsonSchema` délicats à écrire (`items` et `additionalItems`), pièges du pilote (`_id` ajouté au document inséré), et aucun outil de migration identifié pour C#, Ruby et Rust. Ce dernier point coûtera du temps sur tout le projet, alors que le PoC, d'après ses heures estimées, a atteint les quatre critères dans la timebox.
- **System Security, 3** (spike) : le rôle `readWrite` peut créer et supprimer des collections. Une valeur reçue sous forme d'objet devient un opérateur (`{$ne: null}`) : il faut valider les types à la frontière.
- **Intégrité et contraintes, 2** (spike) : la base applique les validateurs et l'index unique, mais n'a aucune clé étrangère. Supprimer un utilisateur laisse son workflow orphelin, et le nettoyage revient au serveur.
- **Feeling personnel, 1** (spike) : ressenti défavorable. Le modèle document s'éloigne de la structure relationnelle des workflows.

## Annexe — faits relevés

### C1 — Infra Cost

| | PostgreSQL | MariaDB | MongoDB |
| - | ---------- | ------- | ------- |
| Image du PoC | `postgres:17.6-alpine`, 278 Mo | `mariadb:11.4.8`, 327 Mo | `mongo:9.0.8`, 1,13 Go |
| Service en plus | Aucun | Aucun | Replica set pour les transactions et la restauration à un instant précis |
| Réservé à une édition payante | Rien de ce qui sert au projet | Rien de ce qui sert au projet | Chiffrement au repos du moteur de stockage (Enterprise) |

### C2 — Development Time

| | PostgreSQL | MariaDB | MongoDB |
| - | ---------- | ------- | ------- |
| Critères atteints à 30 min (estimé) | Prérequis + 1 à 3 | Prérequis + 1 à 3 | Prérequis + 1 à 4 |
| Pilote Python du PoC | `psycopg`, lit l'URL, `RETURNING` | PyMySQL, URL à découper, `lastrowid` | PyMongo |
| Migrations (C#, Go, Ruby, Rust) | EF Core, golang-migrate ou goose, ActiveRecord, `sqlx migrate` | EF Core, golang-migrate ou goose, ActiveRecord, `sqlx migrate` | golang-migrate ; rien d'identifié pour C#, Ruby et Rust |

### C3 — System Security

| | PostgreSQL | MariaDB | MongoDB |
| - | ---------- | ------- | ------- |
| Utilisateur applicatif | Ne peut pas créer de table (défaut depuis PostgreSQL 15) | `ALL PRIVILEGES` sur la base s'il est créé par l'image | Rôle `readWrite` : peut créer et supprimer des collections |
| Injection | Requêtes paramétrées | Requêtes paramétrées | Pas de paramètres au sens SQL : un objet reçu devient un opérateur (`$ne`) |
| TLS | Disponible, non activé dans le PoC | Disponible, non activé dans le PoC | Disponible, non activé dans le PoC |
| Jeton chiffré (SEC-CRYPTO) | `BYTEA` | `VARBINARY` / `BLOB` | `binData` |

### C4 — Intégrité et contraintes

| | PostgreSQL | MariaDB | MongoDB |
| - | ---------- | ------- | ------- |
| Clés étrangères | Oui | Oui (InnoDB) | Non |
| Unicité (déduplication des hooks) | `UNIQUE` | `UNIQUE` (pas sur `TEXT` sans préfixe) | Index unique |
| Vérification de structure | `CHECK` | `CHECK` | Validateur `$jsonSchema` |
| Suppression d'un utilisateur qui a un workflow | Refusée par défaut (observé) | Refusée par défaut (observé) | Acceptée, workflow orphelin (observé) |
| Modification de schéma annulable par `ROLLBACK` | Oui | Non | Sans objet |

## Sources

- PoC : `spikes/postgresql/SPIKE.md` (#32), `spikes/mariadb/SPIKE.md` (#33), `spikes/mongodb/SPIKE.md` (#34), cible commune #28
- Tailles d'image : mesurées avec `docker image ls` le 30/11/2026
- PostgreSQL 15, droit `CREATE` retiré sur le schéma `public` : https://www.postgresql.org/docs/release/15.0/
- Image MariaDB, variables `MARIADB_USER` et `MARIADB_PASSWORD` : https://hub.docker.com/_/mariadb
- MongoDB, chiffrement au repos : https://www.mongodb.com/docs/manual/core/security-encryption-at-rest/
