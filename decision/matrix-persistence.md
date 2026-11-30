# Matrice de décision — Persistance (Lucas)

Évaluation de **PostgreSQL**, **MariaDB** et **MongoDB** comme base de données du serveur AREA, à partir des PoC `spikes/postgresql/`, `spikes/mariadb/` et `spikes/mongodb/`.

Notes de 1 à 5 : une note haute est toujours meilleure pour le projet. Pour l'Infra Cost, 5 veut dire bon marché.

## PostgreSQL

| Critère | Poids | Note | Total | Justification |
|---|---|---|---|---|
| Infra Cost | 3 | 4 | 12 | Gratuit, un seul conteneur dans Docker Compose, et l'image `postgres:17.6-alpine` reste légère (278 Mo). |
| Development Time | 3 | 4 | 12 | Schéma et client simples (`psycopg` lit directement l'URL, `RETURNING id`), mais la mise en route de l'utilisateur applicatif a demandé un script d'init. |
| System Security | 5 | 5 | 25 | Moindres privilèges par défaut (l'utilisateur applicatif ne peut pas créer de table depuis PostgreSQL 15), contraintes vérifiées par la base, TLS disponible. |
| Intégrité et contraintes | 4 | 5 | 20 | La base garantit seule la structure : clés étrangères, `UNIQUE` pour dédupliquer les hooks, `CHECK`, et refus de supprimer un utilisateur qui a encore un workflow. |
| Feeling personnel | 3 | 3 | 9 | Avis neutre : efficace une fois en place, mais la gestion des droits a été plus laborieuse que prévu. |
| **Total** | **18** | | **78 / 90** | |

## MariaDB

| Critère | Poids | Note | Total | Justification |
|---|---|---|---|---|
| Infra Cost | 3 | 4 | 12 | Gratuit, un seul conteneur dans Docker Compose, image `mariadb:11.4.8` de taille comparable (327 Mo). |
| Development Time | 3 | 4 | 12 | Mise en route plus rapide (l'image crée l'utilisateur applicatif), mais PyMySQL ne lit pas d'URL, l'identifiant passe par `lastrowid`, et `UNIQUE` refuse une colonne `TEXT`. |
| System Security | 5 | 3 | 15 | L'utilisateur créé par l'image reçoit `ALL PRIVILEGES` sur la base : il faut gérer les droits soi-même pour avoir des moindres privilèges. |
| Intégrité et contraintes | 4 | 4 | 16 | Clés étrangères (InnoDB), `UNIQUE` et `CHECK` appliqués par la base, avec le même refus de supprimer un utilisateur qui a un workflow, mais un `UNIQUE` sur une colonne `TEXT` exige une longueur de préfixe, et une modification de schéma ne peut pas être annulée par un `ROLLBACK`. |
| Feeling personnel | 3 | 4 | 12 | Prise en main agréable : tout fonctionne vite avec les variables de l'image. |
| **Total** | **18** | | **67 / 90** | |

## MongoDB

| Critère | Poids | Note | Total | Justification |
|---|---|---|---|---|
| Infra Cost | 3 | 3 | 9 | Gratuit et un seul conteneur, mais le chiffrement au repos est réservé à l'édition Enterprise, et les transactions comme la restauration à un instant précis exigent un replica set. |
| Development Time | 3 | 1 | 3 | Validateurs `$jsonSchema` délicats à écrire (`items` et `additionalItems`), pièges du pilote (`_id` ajouté au document inséré), et pas d'outil de migration identifié pour C#, Ruby et Rust. |
| System Security | 5 | 3 | 15 | Le rôle `readWrite` permet de créer et de supprimer des collections, et une valeur reçue sous forme d'objet devient un opérateur (`{$ne: null}`) : il faut valider les types à la frontière. |
| Intégrité et contraintes | 4 | 2 | 8 | Validateurs et index unique appliqués par la base, mais aucune clé étrangère : supprimer un utilisateur laisse son workflow orphelin. |
| Feeling personnel | 3 | 1 | 3 | Ressenti défavorable : le modèle document s'éloigne de la structure relationnelle des workflows. |
| **Total** | **18** | | **38 / 90** | |
