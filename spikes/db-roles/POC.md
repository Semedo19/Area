# PoC rôles et droits en base

Décision : `docs/adr/0014-database-roles-and-grants.md`. Pas de code à part : la preuve se rejoue sur le compose du
dépôt, avec des tables d'essai préfixées `poc_` que la dernière étape supprime.

## Limites

- Ce ne sont pas les vraies tables : leurs colonnes viendront des migrations (#29).
- Seul `area_api` est testé côté services. Les trois autres rôles sont créés par la même ligne du script d'init.
- Les tables de River ne sont pas testées.

## Lancer

Il faut Docker avec Compose v2 et un `.env` (voir le README). Chaque commande lit le mot de passe du rôle dans
l'environnement du conteneur : aucun mot de passe sur la ligne de commande. `-h db` passe par le réseau, comme le
feront les services, donc le mot de passe est vérifié.

```sh
docker compose up -d --wait
```

**1. Connexion hors de la base `area`** (refus attendu pour les deux) :

```sh
docker compose exec -T db sh -c 'PGPASSWORD="$DB_API_PASSWORD" psql -h db -U area_api -d postgres -c "SELECT 1"'
docker compose exec -T db sh -c 'PGPASSWORD="$DB_API_PASSWORD" psql -h db -U area_api -d template1 -c "SELECT 1"'
```

**2. `area_migrator` crée les tables d'essai et donne les droits**, comme le ferait une migration :

```sh
docker compose exec -T db sh -c 'PGPASSWORD="$DB_MIGRATOR_PASSWORD" psql -h db -U area_migrator -d area -X -q -v ON_ERROR_STOP=1' <<'SQL'
CREATE TABLE poc_subscription (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  service      text NOT NULL,
  access_token bytea
);
CREATE TABLE poc_identity (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, v text);
CREATE TABLE poc_serial   (id bigserial PRIMARY KEY, v text);
CREATE TABLE poc_no_grant (id int);
INSERT INTO poc_subscription (service, access_token) VALUES ('github', '\x00');

GRANT SELECT (id, service) ON poc_subscription TO area_api;
GRANT INSERT ON poc_identity, poc_serial TO area_api;
\echo tables et droits en place
SQL
```

**3. `area_api` essaie chaque cas.** Les erreurs sont attendues : chaque `\echo` annonce le résultat prévu.

```sh
docker compose exec -T db sh -c 'PGPASSWORD="$DB_API_PASSWORD" psql -h db -U area_api -d area -X -q 2>&1' <<'SQL'
\echo '-- créer une table : refusé'
CREATE TABLE t (id int);
\echo '-- créer une table temporaire : refusé'
CREATE TEMP TABLE t (id int);
\echo '-- lire une table sans GRANT : refusé'
SELECT * FROM poc_no_grant;
\echo '-- lire les colonnes accordées : accepté'
SELECT id IS NOT NULL AS id_lu, service FROM poc_subscription;
\echo '-- lire le jeton : refusé'
SELECT access_token FROM poc_subscription;
\echo '-- SELECT * : refusé'
SELECT * FROM poc_subscription;
\echo '-- INSERT, clé IDENTITY : accepté'
INSERT INTO poc_identity (v) VALUES ('a');
\echo '-- INSERT, clé serial : refusé sur la séquence'
INSERT INTO poc_serial (v) VALUES ('a');
\echo '-- créer une extension : refusé'
CREATE EXTENSION citext;
SQL
```

**4. Ce que `area_migrator` peut créer, et ce qu'il ne peut pas** :

```sh
docker compose exec -T db sh -c 'PGPASSWORD="$DB_MIGRATOR_PASSWORD" psql -h db -U area_migrator -d area -X -q 2>&1' <<'SQL'
\echo '-- extension citext (trusted) : accepté'
CREATE EXTENSION citext;
\echo '-- extension dblink (non trusted) : refusé'
CREATE EXTENSION dblink;
\echo '-- schéma : accepté (coût accepté par l ADR)'
CREATE SCHEMA poc_schema;
\echo '-- rôle : refusé'
CREATE ROLE poc_role;
\echo '-- base : refusé'
CREATE DATABASE poc_db;
SQL
```

**5. Nettoyage** :

```sh
docker compose exec -T db sh -c 'PGPASSWORD="$DB_MIGRATOR_PASSWORD" psql -h db -U area_migrator -d area -X -q' <<'SQL'
DROP TABLE poc_subscription, poc_identity, poc_serial, poc_no_grant;
DROP EXTENSION citext;
DROP SCHEMA poc_schema;
SQL
```

## Résultats

Date : 07/12/2026. Image `postgres:17.12-trixie`, base neuve (`docker compose down -v` avant).

| Test | Attendu | Obtenu |
| ---- | ------- | ------ |
| `area_api` se connecte à `postgres` / `template1` | refusé | `permission denied for database "postgres"` / `"template1"` |
| `area_migrator` crée des tables et donne des droits | accepté | `tables et droits en place` |
| `area_api` crée une table | refusé | `permission denied for schema public` |
| `area_api` crée une table temporaire | refusé | `permission denied to create temporary tables in database "area"` |
| `area_api` lit une table sans `GRANT` | refusé | `permission denied for table poc_no_grant` |
| `area_api` lit `id` et `service`, accordés par colonne | accepté | une ligne, `github` |
| `area_api` lit `access_token` | refusé | `permission denied for table poc_subscription` |
| `area_api` fait `SELECT *` | refusé | `permission denied for table poc_subscription` |
| `INSERT` avec le seul `GRANT INSERT`, clé `IDENTITY` | accepté | aucune erreur |
| `INSERT` avec le seul `GRANT INSERT`, clé `serial` | refusé | `permission denied for sequence poc_serial_id_seq` |
| `area_api` crée l'extension `citext` | refusé | `permission denied to create extension "citext"` (pas de `CREATE` sur la base) |
| `area_migrator` crée l'extension `citext` (*trusted*) | accepté | aucune erreur |
| `area_migrator` crée l'extension `dblink` (non *trusted*) | refusé | `Must be superuser to create this extension` |
| `area_migrator` crée un schéma | accepté | aucune erreur |
| `area_migrator` crée un rôle | refusé | `permission denied to create role` |
| `area_migrator` crée une base | refusé | `permission denied to create database` |

## Ce que j'en conclus

Un `GRANT` par colonne suffit à cacher les jetons à l'API : PostgreSQL refuse la colonne nommée et `SELECT *`, sans
code de notre côté. Le test `serial` montre pourquoi l'ADR écarte ce type pour nos tables : la table s'ouvre à
l'insertion, mais la séquence reste fermée, et l'oubli n'apparaît qu'à la première écriture. C'est aussi ce qui
attend les tables de River, qui en utilisent.

Le droit `CREATE` sur la base laisse `area_migrator` créer extensions *trusted* et schémas, mais pas de rôle ni de
base : une migration fautive peut encombrer `area`, pas toucher aux comptes ni au reste du serveur.
