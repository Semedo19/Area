# PoC persistance PostgreSQL

## DURÉE

- **Temps passé :** 30 minutes (timebox écoulée)
- **Timebox prévue :** 30 minutes

Heures **estimées** pour un développeur web qui découvre PostgreSQL en suivant la documentation et des tutoriels, comptées depuis le début du timer :

| Étape | Atteinte à |
|---|---|
| Prérequis : compose, volume nommé, `.env`, utilisateur applicatif | 0:10 |
| 1. Schéma | 0:14 |
| 2. Workflow de 5 réactions relu dans l'ordre | 0:25 |
| 3. Doublon refusé par la base | 0:29 |
| 4. Intégrité à la suppression | non atteint |

## OÙ J'EN ÉTAIS

Le prérequis et trois critères sur quatre étaient atteints quand le timer a sonné :

- ✅ **Prérequis.** PostgreSQL 17.6 tourne dans `docker-compose.yml` avec le volume nommé `pgdata`, et les données survivent à `docker compose down` puis `up`. Les identifiants viennent de `.env`. Le client se connecte avec `area_app`, créé par `initdb/01-app-user.sh` et distinct de l'admin `area_admin`.
- ✅ **1. Schéma.** `schema.sql` crée `users`, `workflows`, `nodes` et `events`. Il est appliqué par une commande `psql`.
- ✅ **2. Workflow.** `client.py` enregistre un trigger et 5 réactions, puis les relit dans l'ordre (`ORDER BY position`).
- ✅ **3. Déduplication.** `UNIQUE (service, external_id)` : le second insert lève `UniqueViolation`.
- ❌ **4. Intégrité.** Pas eu le temps : au bout de 30 minutes, l'étape « supprimer l'utilisateur et afficher ce que la base fait de son workflow » n'était pas écrite dans le client. Un commentaire la signale à la fin de `client.py`.

Sortie du client :

```
OK connexion
OK user
OK workflow
OK ordre
OK doublon
```

## COMMANDES POUR TESTER

Depuis `spikes/postgresql/`, avec Docker et Python 3.

```bash
cp .env.example .env
docker compose up -d --wait
```

Appliquer le schéma (critère 1) :

```bash
docker compose exec -T db sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < schema.sql
```

Lancer le client (critères 2 et 3). Attendu : cinq lignes `OK` et un code de sortie 0.

```bash
python3 -m venv .venv && .venv/bin/pip install -r requirements.txt
set -a && . ./.env && set +a && .venv/bin/python client.py; echo "exit=$?"
```

Vérifier que les données survivent au redémarrage (prérequis). Le compte de nœuds ne change pas :

```bash
docker compose down && docker compose up -d --wait
docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -tAc "SELECT count(*) FROM nodes"'
```

Tout supprimer, volume compris :

```bash
docker compose down -v
```

## CE QUI A PRIS LE PLUS DE TEMPS

- **Le client Python.** Il fallait découvrir `psycopg` (connexion, requêtes paramétrées avec `%s`, `RETURNING id`, exception `UniqueViolation`). C'est lui qui a mangé la fin de la timebox.
- **L'utilisateur applicatif.** Le script de `/docker-entrypoint-initdb.d` ne tourne qu'au premier démarrage, sur un volume vide. Les tables étant créées ensuite par l'admin, il faut `ALTER DEFAULT PRIVILEGES` pour que l'utilisateur applicatif puisse les lire et les écrire.
- **Le pilote Python :** `psycopg[binary]==3.2.9` n'existe pas pour Python 3.14, il a été épinglé en 3.3.9.

## POUR ALLER PLUS LOIN

- **Finir le critère 4 :** supprimer l'utilisateur depuis le client et afficher le résultat. Avec les clés étrangères du schéma actuel, sans `ON DELETE`, PostgreSQL devrait refuser la suppression. `ON DELETE CASCADE` supprimerait le workflow et ses nœuds.
- **Contraintes sur les nœuds :** rien n'empêche aujourd'hui deux nœuds à la même position, ni un trigger ailleurs qu'en position 0 (`UNIQUE (workflow_id, position)` et un `CHECK` le feraient).

## À NOTER POUR LE DOC DE SÉLECTION PERSISTANCE

- **Sécurité :** l'utilisateur applicatif ne peut pas créer de table (`permission denied for schema public`, comportement par défaut depuis PostgreSQL 15). Le client utilise des requêtes paramétrées. Les connexions ne sont pas chiffrées dans le PoC (pas de TLS, port publié seulement sur `127.0.0.1`).
- **Jeton tiers chiffré (SEC-CRYPTO) :** une colonne `BYTEA` stockerait le jeton chiffré côté application, avec une clé hors de la base.
- **Migrations :** EF Core (C#), golang-migrate ou goose (Go), ActiveRecord (Ruby), `sqlx migrate` (Rust). `migrate` (golang-migrate) gère PostgreSQL.
- **Sauvegarde et restauration (SYS-BACKUP) :** `pg_dump` et `pg_restore`, fournis avec la base.
- **Healthcheck (SYS-HEALTH) :** `pg_isready`, utilisé dans le compose.
- **Un seul worker par ligne (ENG-ASYNC) :** `SELECT … FOR UPDATE SKIP LOCKED`.
