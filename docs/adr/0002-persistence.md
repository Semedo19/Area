# 0002. Base de données du serveur d'application

- **Statut :** Accepté le 2026-11-30 (PR #61 du dépôt de rendu) ; modifié par l'ADR 0010 (contraintes de déduplication des hooks) et par l'ADR 0014 (compte
  des migrations, droits donnés par chaque migration) ; ses points ouverts sont tranchés par l'ADR 0005 (base
  partagée) et l'ADR 0017 (pilote et outil de migration)
- **Date :** 2026-11-30
- **Décideurs :** Guillaume, Lucas, Orion, Thiago
- **Pourquoi un ADR :** le schéma, les migrations, le pilote, les sauvegardes et le Docker Compose dépendent de la
  base. Elle porte aussi les données les plus sensibles du produit : les comptes et les jetons délégués des services
  tiers. La changer en cours de projet voudrait dire réécrire toute la couche de persistance et migrer les données.

## Contexte

- Le serveur stocke des utilisateurs, leurs jetons OAuth2 délégués (pour que les hooks tournent sans utilisateur
  connecté), des workflows (un trigger puis N réactions, dans l'ordre, sans maximum encodé) et les événements
  détectés par les hooks.
- Une même occurrence ne doit jamais être traitée deux fois : la base doit refuser elle-même un doublon.
- Tout le produit tourne sous Docker Compose.
- Le serveur est écrit en Go, en microservices (ADR 0001). Le pilote et l'outil de migration seront donc des
  bibliothèques Go.
- Fonctionnalités additionnelles retenues qui touchent la base : SEC-CRYPTO, SYS-BACKUP, SYS-HEALTH, ENG-ASYNC (voir
  `planning/moscow-features.md`).
- Personne dans l'équipe n'a livré de projet avec l'une des bases candidates.

## Options envisagées

Trois PoC de 30 minutes sur une cible commune (#28) : schéma, workflow à 5 réactions relu dans l'ordre, doublon
refusé par la base, intégrité à la suppression d'un utilisateur. Puis une matrice de décision pondérée
(`decision/matrix-persistence.md`, total sur 90). La matrice a été notée avant que le backend soit tranché : les
pilotes et les outils de migration y sont regardés pour les quatre langages alors candidats.

| Option | Matrice | Pour | Contre |
| ------ | ------- | ---- | ------ |
| PostgreSQL 17 | 78 | moindres privilèges par défaut depuis PostgreSQL 15 ; clés étrangères, `UNIQUE`, `CHECK` ; DDL transactionnel | utilisateur applicatif à créer par un script d'init ; critère 4 du PoC non atteint dans la timebox |
| MariaDB 11.4 | 67 | même modèle relationnel ; mise en route la plus rapide des trois PoC | l'utilisateur créé par l'image reçoit tous les droits ; `UNIQUE` sur `TEXT` avec préfixe ; DDL non transactionnel |
| MongoDB | 38 | un workflow tient dans un seul document, ordre des nœuds compris ; seul PoC à atteindre les 4 critères | pas de clé étrangère ; pas de transaction multi-documents sans replica set ; injection d'opérateurs ; image de 1,13 Go |

## Décision

> Le serveur stocke ses données dans **PostgreSQL 17**, service du Docker Compose avec un volume nommé.

Raisons qui ont tranché (détail dans `decision/recommendation-persistence.md`) :
- **Sécurité** (poids 5) : depuis PostgreSQL 15, l'utilisateur applicatif ne peut pas créer de table. Les moindres
  privilèges sont le comportement par défaut. 10 points d'écart sur chacune des deux autres options.
- **Intégrité et contraintes** (poids 4) : clés étrangères, `UNIQUE` pour dédupliquer les événements des hooks,
  `CHECK` sur la structure. Une donnée incohérente est refusée par la base même si le serveur a un bug.

Mise en œuvre :
- des rôles à moindres privilèges, un par service (ADR 0005), créés au premier démarrage par un script d'init, qui
  ne peuvent que lire et écrire des lignes ; les migrations passent par le rôle dédié `area_migrator`, et non par un
  compte administrateur comme prévu d'abord (ADR 0014) ;
- des contraintes `UNIQUE` pour dédupliquer les événements des hooks. Le `UNIQUE (service, external_id)` prévu ici
  est remplacé par celles de l'ADR 0010, sur les tables `watch`, `occurrence` et `run` ;
- jetons délégués chiffrés côté application dans une colonne `BYTEA`, avec une clé hors de la base (SEC-CRYPTO).

Options écartées, pour ce projet :
- **MariaDB** : l'alternative la plus proche, mais l'utilisateur applicatif créé par l'image reçoit tous les droits
  sur la base et peut créer ou supprimer des tables. Obtenir les moindres privilèges demanderait de gérer les droits
  à la main, sur le critère le plus lourd. Une modification de schéma ne s'annule pas non plus par un `ROLLBACK`.
  Pour un projet qui pèse moins la sécurité, elle conviendrait.
- **MongoDB** : son modèle document colle au workflow, mais sans clé étrangère, supprimer un utilisateur laisse ses
  workflows orphelins, et le serveur devrait garantir seul ce que les bases relationnelles garantissent. Sans
  replica set, la suppression d'un compte, qui touche plusieurs collections, peut s'arrêter au milieu. Une valeur
  reçue sous forme d'objet devient un opérateur (`$ne`), ce qui oblige à valider chaque type à la frontière.

## Conséquences

- **Positives :**
  - intégrité garantie par la base, indépendamment des bugs du serveur ;
  - moindres privilèges par défaut pour l'utilisateur applicatif ;
  - `pg_dump` et `pg_restore` pour la sauvegarde (SYS-BACKUP), `pg_isready` pour le healthcheck du compose
    (SYS-HEALTH) ;
  - `SELECT … FOR UPDATE SKIP LOCKED` permet à plusieurs workers de se partager une file stockée en base : c'est
    ce que fait River, retenu pour ENG-ASYNC (ADR 0010).
- **Négatives :**
  - **mise en route plus lourde des rôles** : un script d'init qui les crée, puis un `GRANT` dans chaque migration
    qui crée une table (ADR 0014). `ALTER DEFAULT PRIVILEGES`, prévu d'abord, est abandonné : il ne sait ni limiter
    les droits par table ni cacher une colonne. Le script ne tourne qu'au premier démarrage : changer le mot de passe
    dans `.env` ne change rien en base. Nous versionnons le script avec le compose, et documentons le changement de
    mot de passe par `ALTER ROLE` dans le README.
  - **schéma rigide** : chaque changement de structure demande une migration, là où MongoDB aurait absorbé un champ
    de plus. Les paramètres des nœuds, de forme variable d'un type à l'autre, vont dans une colonne `JSONB` : leur
    validation revient au serveur, à partir du catalogue, et pas à la base.
  - **suppression bloquée par défaut** : avec les clés étrangères, supprimer un utilisateur qui possède des
    workflows est refusé. Pour chaque relation, nous choisissons explicitement entre la cascade et une suppression
    dans l'ordre par le serveur.
- **Neutres :**
  - pilote Go et outil de migration : `pgx` v5 et goose v3, retenus par l'ADR 0017 ;
  - une base partagée par les services, avec un rôle chacun, retenue par l'ADR 0005 ;
  - cycle de vie des données à la suppression de compte, question laissée au groupe par le sujet.
