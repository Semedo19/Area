# AREA

Suite logicielle inspirée d'IFTTT et de Zapier : un serveur d'application, un client web qui contient le builder de
workflows, et un client mobile Android.

## Lancer le produit

Prérequis : Docker avec Compose v2.

```sh
cp .env.example .env    # puis remplacer chaque valeur
docker compose up -d --wait
```

`--wait` rend la main quand chaque service est prêt (healthcheck au vert). S'il manque une variable dans `.env`,
`docker compose` refuse de démarrer et la nomme.

Pour l'instant, le compose ne lance que la base de données.

## Base de données

PostgreSQL 17 (ADR 0002), dans le service `db`. Le port n'est pas publié : les services y accèdent par le réseau
interne du compose.

Les données vivent dans le volume nommé `pgdata` : `docker compose down` les garde, `docker compose down -v` les
efface définitivement.

### Comptes

Au premier démarrage seulement, quand le volume est vide, `deploy/postgres/initdb/50-roles.sh` crée les comptes
(ADR 0005) :

| Compte | Usage | Droits |
| ------ | ----- | ------ |
| `area_admin` (`POSTGRES_USER`) | script d'init, maintenance | superutilisateur |
| `area_migrator` | migrations | se connecter, créer des tables |
| `area_api`, `area_scheduler`, `area_worker`, `area_connectors` | un par service | se connecter, rien d'autre |

Aucun service ne peut créer de table, même temporaire. Chaque migration donne aux services les droits sur ses tables
(`GRANT`), et seulement ceux dont ils ont besoin.

Vérifier qu'un service ne peut pas créer de table (doit échouer avec `permission denied for schema public`) :

```sh
docker compose exec -e PGPASSWORD=<DB_API_PASSWORD> db psql -h db -U area_api -d area -c "CREATE TABLE t (id int)"
```

`-h db` passe par le réseau, comme le feront les services : le mot de passe est alors vérifié.

### Changer un mot de passe

Modifier `.env` après le premier démarrage ne change rien en base. Changer d'abord le mot de passe en base, puis le
reporter dans `.env` :

```sh
docker compose exec db psql -U area_admin -d area -c "ALTER ROLE area_api PASSWORD 'nouveau-mot-de-passe'"
```

La commande reste dans l'historique du terminal : l'effacer ensuite sur une machine partagée.

### Repartir de zéro

Pour rejouer le script d'init après l'avoir modifié, ou après avoir changé `.env`, en local et en perdant les
données :

```sh
docker compose down -v
docker compose up -d --wait
```
