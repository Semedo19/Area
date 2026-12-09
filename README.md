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

Pour l'instant, le compose lance la base de données et construit l'APK Android du client mobile.

| Service | Résultat |
| ------- | -------- |
| `db` | PostgreSQL, joignable par les autres services du compose (voir « Base de données ») |
| `mobile` | `artifacts/area.apk`, à installer avec `adb install artifacts/area.apk` (voir `mobile/README.md`) |

La première construction de l'APK télécharge la chaîne Android (plusieurs Go) et prend une dizaine de minutes ; les
suivantes réutilisent le cache de Docker.

## Base de données

PostgreSQL 17 (ADR 0002), dans le service `db`. Le port n'est pas publié : les services y accèdent par le réseau
interne du compose. Pour le développement, voir « Joindre la base depuis la machine » plus bas.

Les données vivent dans le volume nommé `pgdata` : `docker compose down` les garde, `docker compose down -v` les
efface définitivement.

### Comptes

Au premier démarrage seulement, quand le volume est vide, `deploy/postgres/initdb/50-roles.sh` crée les comptes
(ADR 0005) :

| Compte | Usage | Droits |
| ------ | ----- | ------ |
| `area_admin` (`POSTGRES_USER`) | script d'init, maintenance | superutilisateur |
| `area_migrator` | migrations | se connecter, créer des tables, des schémas et des extensions *trusted* |
| `area_api`, `area_scheduler`, `area_worker`, `area_connectors` | un par service | se connecter, rien d'autre |

Aucun service ne peut créer de table, même temporaire, ni se connecter aux bases `postgres` et `template1` que crée
l'image. Chaque migration donne aux services les droits sur ses tables (`GRANT`), et seulement ceux dont ils ont
besoin. Une extension PostgreSQL (`citext`…) est créée par la migration qui en a besoin, pas par le script d'init :
ainsi une base existante la reçoit sans être effacée (ADR 0014).

Vérifier qu'un service ne peut pas créer de table (doit échouer avec `permission denied for schema public`) :

```sh
docker compose exec -e PGPASSWORD=<DB_API_PASSWORD> db psql -h db -U area_api -d area -c "CREATE TABLE t (id int)"
```

`-h db` passe par le réseau, comme le feront les services : le mot de passe est alors vérifié.

### Changer un mot de passe

Modifier `.env` après le premier démarrage ne change rien en base. Changer d'abord le mot de passe en base, puis le
reporter dans `.env` :

```sh
docker compose exec db psql -U area_admin -d area -c '\password area_api'
```

psql demande le nouveau mot de passe deux fois et n'envoie à la base que son empreinte SCRAM : le mot de passe en clair
n'apparaît ni dans l'historique du terminal, ni dans les logs de la base. Si la commande échoue, seule l'empreinte est
journalisée. Ne pas utiliser `ALTER ROLE … PASSWORD '…'` : en cas d'erreur, PostgreSQL journalise la requête
entière, mot de passe compris.

### Joindre la base depuis la machine

Pour lancer un service hors de Docker pendant le développement (`go run ./cmd/api`), `compose.dev.yaml` publie la
base sur `127.0.0.1:5432`, la boucle locale seulement : aucune autre machine du réseau ne peut s'y connecter.

```sh
docker compose -f compose.yaml -f compose.dev.yaml up -d --wait db
```

Le service se connecte alors à `localhost:5432` avec son propre compte. `docker compose up` sans `-f` ne charge pas
ce fichier : le produit lancé pour l'évaluation ne publie pas la base. Si un PostgreSQL installé sur la machine occupe
déjà le port 5432, l'arrêter le temps du développement.

### Repartir de zéro

Pour rejouer le script d'init après l'avoir modifié, ou après avoir changé `.env`, en local et en perdant les
données :

```sh
docker compose down -v
docker compose up -d --wait
```

## Serveur

Go, un module dans `server/` (ADR 0001, ADR 0011). Pour l'instant, seul le service API démarre. Toutes les opérations
du contrat sont montées sous `/api`, et répondent `500 internal_error` tant que leur fonctionnalité n'est pas écrite.

Le code généré depuis le contrat, la copie du contrat et les fichiers de Swagger UI ne sont pas commités :
`go generate ./...` les produit, après un clone et après chaque changement de `contracts/openapi.yaml`. Sans lui, le
serveur ne compile pas. Le premier lancement télécharge Swagger UI (réseau nécessaire) ; les suivants ne le
retéléchargent que si sa version change (`internal/apidocs/package-lock.json`, ADR 0018).

```sh
cd server
go generate ./...                    # code généré, description et Swagger UI
go run ./cmd/api                     # écoute sur le port 8080
PORT=9090 LOG_LEVEL=debug go run ./cmd/api
go test -race ./...
```

| Adresse | Contenu |
| ------- | ------- |
| `http://localhost:8080/api/docs/` | interface navigable de l'API, Swagger UI (ADR 0018) : se connecter par `POST /auth/token`, puis donner le jeton au bouton *Authorize* |
| `http://localhost:8080/api/openapi.yaml` | description de l'API, `contracts/openapi.yaml` tel quel |
| `http://localhost:8080/api/…` | opérations du contrat |

`-race` demande cgo, donc un compilateur C. Sous Windows sans gcc, lancer `go test ./...` ; la CI, sous Linux, garde
`-race` (ADR 0011).

### Configuration

Chaque service lit sa configuration dans ses variables d'environnement (ADR 0015). Une variable absente ou vide prend
sa valeur par défaut. Une valeur invalide arrête le service au démarrage, avec un message qui nomme chaque variable
en cause.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `PORT` | port HTTP, sur toutes les interfaces | 1 à 65535 | `8080` |
| `LOG_LEVEL` | niveau minimal des logs | `debug`, `info`, `warn`, `error` | `info` |

### Logs

Une ligne JSON par événement, sur la sortie standard. Chaque requête donne une ligne `request served` avec la
méthode, le motif de la route (`GET /workflows/{id}`), le statut et la durée, jamais le chemin réel, la query string
ni les en-têtes. Les attributs dont le nom désigne un secret (`password`, `token`, `cookie`…) sont remplacés par
`[REDACTED]` (ADR 0015).

```sh
go run ./cmd/api | jq 'select(.status >= 500)'
```
