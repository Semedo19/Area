# PoC persistance MariaDB

## DURÉE

- **Temps passé :** 30 minutes (timebox écoulée)
- **Timebox prévue :** 30 minutes

Heures **estimées** pour un développeur web qui découvre MariaDB en suivant la documentation et des tutoriels, comptées depuis le début du timer :

| Étape | Atteinte à |
|---|---|
| Prérequis : compose, volume nommé, `.env`, utilisateur applicatif | 0:06 |
| 1. Schéma | 0:11 |
| 2. Workflow de 5 réactions relu dans l'ordre | 0:23 |
| 3. Doublon refusé par la base | 0:27 |
| 4. Intégrité à la suppression | non atteint |

Le client reprend la structure de celui du PoC PostgreSQL (mêmes étapes, mêmes messages), adaptée au pilote PyMySQL. Le temps du critère 2 en est probablement un peu réduit.

## OÙ J'EN ÉTAIS

Le prérequis et trois critères sur quatre étaient atteints quand le timer a sonné :

- ✅ **Prérequis.**
  - MariaDB 11.4.8 tourne dans `docker-compose.yml` avec le volume nommé `mariadb-data`, et les données survivent à `docker compose down` puis `up`.
  - Les identifiants viennent de `.env`.
  - L'utilisateur applicatif `area_app` est créé directement par l'image, à partir de `MARIADB_USER` et `MARIADB_PASSWORD`, sans script d'init. Il est distinct de `root`.
- ✅ **1. Schéma.** `schema.sql` crée `users`, `workflows`, `nodes` et `events` (moteur InnoDB, clés étrangères). Il est appliqué par une commande `mariadb`.
- ✅ **2. Workflow.** `client.py` enregistre un trigger et 5 réactions, puis les relit dans l'ordre (`ORDER BY position`).
- ✅ **3. Déduplication.** `UNIQUE (service, external_id)` : le second insert lève `IntegrityError`.
- ❌ **4. Intégrité.** Pas eu le temps : au bout de 30 minutes, l'étape « supprimer l'utilisateur et afficher ce que la base fait de son workflow » n'était pas écrite dans le client.

Sortie du client :

```
OK connexion
OK user
OK workflow
OK ordre
OK doublon
```

## COMMANDES POUR TESTER

Depuis `spikes/mariadb/`, avec Docker et Python 3.

```bash
cp .env.example .env
docker compose up -d --wait
```

Appliquer le schéma (critère 1) :

```bash
docker compose exec -T db sh -c 'mariadb -u root -p"$MARIADB_ROOT_PASSWORD" "$MARIADB_DATABASE"' < schema.sql
```

Lancer le client (critères 2 et 3). Attendu : cinq lignes `OK` et un code de sortie 0.

```bash
python3 -m venv .venv && .venv/bin/pip install -r requirements.txt
set -a && . ./.env && set +a && .venv/bin/python client.py; echo "exit=$?"
```

Vérifier que les données survivent au redémarrage (prérequis). Le compte de nœuds ne change pas :

```bash
docker compose down && docker compose up -d --wait
docker compose exec -T db sh -c 'mariadb -u root -p"$MARIADB_ROOT_PASSWORD" "$MARIADB_DATABASE" -N -e "SELECT count(*) FROM nodes"'
```

Tout supprimer, volume compris :

```bash
docker compose down -v
```

## CE QUI A PRIS LE PLUS DE TEMPS

- **Le client Python.**
  - PyMySQL ne lit pas une URL de connexion : il a fallu découper `DATABASE_URL` avec `urllib.parse`.
  - L'identifiant inséré se récupère avec `cursor.lastrowid`, pas avec `RETURNING`.
  - Le doublon lève une `IntegrityError` générique (code 1062).
- **Le schéma.** Une colonne `TEXT` ne peut pas entrer dans un `UNIQUE` sans longueur de préfixe. Les colonnes de l'index d'unicité sont donc en `VARCHAR`.

À l'inverse, la mise en route a été plus rapide qu'avec PostgreSQL : l'image crée la base et l'utilisateur applicatif depuis l'environnement, et fournit `healthcheck.sh` pour le healthcheck du compose.

## POUR ALLER PLUS LOIN

- **Finir le critère 4 :** supprimer l'utilisateur depuis le client et afficher le résultat. Avec les clés étrangères InnoDB du schéma actuel, sans `ON DELETE`, MariaDB devrait refuser la suppression. `ON DELETE CASCADE` supprimerait le workflow et ses nœuds.
- **Contraintes sur les nœuds :** rien n'empêche aujourd'hui deux nœuds à la même position, ni un trigger ailleurs qu'en position 0 (`UNIQUE (workflow_id, position)` et un `CHECK` le feraient).

## À NOTER POUR LE DOC DE SÉLECTION PERSISTANCE

- **Sécurité :**
  - **Privilèges trop larges** : l'utilisateur créé par l'image reçoit `ALL PRIVILEGES` sur la base. Il peut donc créer et supprimer des tables, et ce n'est pas un utilisateur à moindres privilèges. Pour l'être, il faudrait le créer soi-même avec `GRANT SELECT, INSERT, UPDATE, DELETE`.
  - **Requêtes paramétrées** : le client les utilise (`%s`).
  - **Chiffrement des connexions** : pas de TLS dans le PoC, port publié seulement sur `127.0.0.1`.
- **Jeton tiers chiffré (SEC-CRYPTO) :** une colonne `VARBINARY` ou `BLOB` stockerait le jeton chiffré côté application, avec une clé hors de la base.
- **Migrations :**
  - Outils par langage backend : EF Core (C#), golang-migrate ou goose (Go), ActiveRecord (Ruby), `sqlx migrate` (Rust).
  - `migrate` (golang-migrate) gère MariaDB par son pilote `mysql`.
- **Sauvegarde et restauration (SYS-BACKUP) :** `mariadb-dump` et le client `mariadb`, fournis avec la base.
- **Healthcheck (SYS-HEALTH) :** `healthcheck.sh --connect --innodb_initialized`, fourni par l'image et utilisé dans le compose.
- **Un seul worker par ligne (ENG-ASYNC) :** `SELECT … FOR UPDATE SKIP LOCKED`, disponible depuis MariaDB 10.6.
