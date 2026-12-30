# AREA

Suite logicielle inspirée d'IFTTT et de Zapier : un serveur d'application, un client web qui contient le builder de
workflows, et un client mobile Android.

Pour ajouter un Service, une Action ou une REAction, ou étendre les nœuds d'un workflow, voir
[HOWTOCONTRIBUTE.md](HOWTOCONTRIBUTE.md).

## Lancer le produit

Prérequis : Docker Engine 25 ou plus (les healthchecks utilisent `start_interval`), avec Compose v2.

```sh
cp .env.example .env
docker compose up -d --wait
```

`--wait` rend la main quand chaque service est prêt (healthcheck au vert). S'il manque une variable dans `.env`,
`docker compose` refuse de démarrer et la nomme.

Les valeurs de `.env.example` sont factices : elles suffisent pour essayer le produit sur sa machine. La base et les
connecteurs ne sont pas publiés ; l'API et le web le sont sur toutes les interfaces, donc joignables depuis le réseau
local dès le lancement. Pour tout autre usage, remplacer chaque valeur avant le premier démarrage : une fois la base
créée, changer un mot de passe dans `.env` ne suffit plus (voir « Changer un mot de passe »).

Sans application à soi chez GitHub et chez Discord, on peut s'inscrire, se connecter et enregistrer un workflow, mais
ni relier ces services (l'API répond `404`) ni activer un workflow qui les utilise (voir « Configuration »).

Un compte créé ne se connecte qu'après avoir ouvert le lien reçu par e-mail et redonné son mot de passe (ADR 0030). Avec
`.env.example`, cet e-mail arrive dans Mailpit, sur `http://localhost:8025`, et non dans la vraie boîte de l'adresse.

Une fois la stack lancée :

| Adresse ou fichier | Contenu |
| ------------------ | ------- |
| `http://localhost:4200` | client web, à ouvrir à cette adresse exacte : c'est `WEB_ORIGIN`, et depuis une autre (`127.0.0.1`, autre machine) la connexion répond `403` |
| `http://localhost:8080/api/` | préfixe des opérations de l'API (l'adresse seule répond `404`, `GET /api/me` répond `401` sans session) |
| `http://localhost:8080/api/docs/` | interface navigable de l'API (Swagger UI) |
| `http://localhost:8080/api/openapi.yaml` | description OpenAPI de l'API |
| `http://localhost:8025` | Mailpit, le serveur SMTP de développement : les e-mails de l'API, dont le lien de confirmation d'un compte. Aucun ne part vers l'extérieur, et la page n'est ouverte que depuis la machine |
| `http://localhost:8080/api/health` | état de chaque dépendance : `200` si les dépendances requises vont bien, `503` si l'une d'elles échoue (SYS-HEALTH, voir `docs/features/SYS-HEALTH.md`) |
| `artifacts/area.apk` | APK Android, à installer avec `adb install artifacts/area.apk`. Il joint cette stack par l'adresse IP locale du PC, `http://<IP du PC>:8080`, sur le même Wi-Fi (ADR 0024, voir `mobile/README.md`) |

`docker compose ps -a` montre l'état de chaque service : tous `Up` (`healthy` pour ceux qui ont un healthcheck), sauf
`migrate`, `Exited (0)` une fois les migrations jouées. `docker compose down` arrête la stack et garde les données
(voir « Base de données »).

`.env.example` décrit chaque variable que le compose lit dans `.env`, avec une valeur factice sans danger. Les lignes
commentées sont facultatives. Une PR qui ajoute une variable au compose l'ajoute aussi à `.env.example`, avec sa
description ; `deploy/check-env-example.sh` vérifie qu'aucune ne manque.

Après un run, **avant d'arrêter la stack**, cette commande vérifie qu'aucun secret n'apparaît dans les logs des
services (SYS-SECRETS) :

```bash
deploy/check-secret-logs.sh
```

Elle lit les logs des conteneurs qui existent encore : un `docker compose down`, ou un conteneur recréé, efface ce
qu'elle doit vérifier.

Elle y cherche :
- la valeur de chaque secret de `.env`, c'est-à-dire chaque variable dont le nom contient `PASSWORD`, `SECRET`,
  `TOKEN` ou `KEY`. La règle est écrite en tête de `.env.example` : un secret nommé autrement n'est pas cherché ;
- les secrets qui n'existent qu'à l'exécution, comme un mot de passe d'utilisateur, donnés dans un fichier en
  argument, une ligne `NOM=valeur` par secret ;
- la forme des jetons qu'aucun fichier ne contient : jetons GitHub, Discord et Google, JWT, en-tête `Bearer`, champ
  JSON de jeton (sauf `"[REDACTED]"`, que le serveur écrit exprès), chaîne de connexion avec mot de passe, hash de
  mot de passe.

Elle n'affiche que le nom de ce qu'elle trouve, jamais sa valeur.

| Code de sortie | Sens |
|---|---|
| 0 | aucun secret trouvé |
| 1 | un secret trouvé, ou une valeur trop courte pour être cherchée (moins de 8 caractères) |
| 2 | rien n'a pu être vérifié : fichier illisible, `docker compose` en échec, aucun conteneur ou aucune ligne de log |

La preuve vaut pour le niveau de log utilisé. Avec `LOG_LEVEL=debug`, il faut la refaire.

Le job « Fresh clone » de la CI la lance sur chaque PR qui touche un service, le compose, `deploy/` ou
`.env.example` :
1. il part de `.env.example` inchangé et lance la stack sans le service `mobile` ;
2. il crée un compte, se fait refuser la connexion, ouvre le lien de l'e-mail reçu par Mailpit, se fait refuser ce lien
   une seconde fois, puis un mauvais mot de passe, ouvre une session, se fait refuser un mauvais jeton,
   puis se déconnecte ;
3. il lance la commande sur les logs, avec ces mots de passe et ces jetons en plus.

Pour l'instant, le compose lance la base de données, joue les migrations, sert l'API et le client web, lance les
connecteurs, le planificateur et le worker, et construit l'APK Android du client mobile.

| Service | Résultat |
| ------- | -------- |
| `db` | PostgreSQL, joignable par les autres services du compose (voir « Base de données ») |
| `migrate` | joue les migrations de `server/migrations/`, puis s'arrête (code 0) ; l'API ne démarre qu'après son succès (ADR 0017) |
| `api` | l'API et son interface navigable (adresses ci-dessus), publiée sur toutes les interfaces pour qu'un téléphone du même réseau la joigne (voir « Serveur ») |
| `mailpit` | serveur SMTP de développement : reçoit les e-mails de l'API et les montre (adresse ci-dessus), sans rien envoyer. Ils disparaissent à l'arrêt du conteneur (ADR 0030) |
| `connectors` | les connecteurs, seuls à appeler les services tiers et à déchiffrer les jetons délégués (ADR 0005). Leur API interne, sous `/internal`, n'est pas publiée sur l'hôte : l'API, le planificateur et le worker la joignent, chacun avec son propre jeton (ADR 0022). Au démarrage, l'API journalise `connectors reachable`, ou `connectors not reachable` avec la cause |
| `scheduler` | le planificateur : interroge les Actions toutes les `SCHEDULER_INTERVAL`, enregistre chaque élément une seule fois et crée ses runs (ADR 0010). Il interroge chaque Action à travers les connecteurs, avec la Subscription du propriétaire de la surveillance (#230) |
| `worker` | exécute les runs mis en file dans River, au plus `WORKER_MAX_RUNS` à la fois (ADR 0010) : il parcourt le workflow, confie chaque REAction aux connecteurs et enregistre chaque étape (`run_step`, ADR 0013). Un essai dure au plus 5 minutes. À l'arrêt, il laisse 8 s aux runs en cours pour finir, puis 3 s aux runs coupés pour enregistrer leur échec |
| `web` | le client web (adresse ci-dessus), servi par nginx, qui transmet `/api/` à l'API sur la même origine, comme le demande le cookie de session (ADR 0008 ; voir `web/README.md`) |
| `mobile` | construit `artifacts/area.apk` (ci-dessus ; voir `mobile/README.md`) |

La première construction de l'APK télécharge la chaîne Android (plusieurs Go) et prend une dizaine de minutes ; les
suivantes réutilisent le cache de Docker. Les ports 8080 (API), 4200 (client web) et 8025 (Mailpit) de la machine
doivent être libres.

Si une migration échoue, `docker compose up` sort en erreur et l'API reste arrêtée. La cause est dans
`docker compose logs migrate`.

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
base sur `127.0.0.1:5432` et le serveur SMTP de Mailpit sur `127.0.0.1:1025`, la boucle locale seulement : aucune autre
machine du réseau ne peut s'y connecter.

```sh
docker compose -f compose.yaml -f compose.dev.yaml up -d --wait db mailpit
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

Go, un module dans `server/` (ADR 0001, ADR 0011). Un exécutable par service dans `server/cmd/`, et une image par
service, construite par `server/Dockerfile` (une cible par service). Toutes les opérations
du contrat sont montées sous `/api`, et répondent `500 internal_error` tant que leur fonctionnalité n'est pas écrite.
Déjà écrites : l'inscription et la connexion locales, web et mobile, la déconnexion et `GET /me` (#37) ; la
confirmation d'un compte par e-mail et le renvoi du lien (#79, ADR 0030) ; la liaison
d'un service par OAuth2 et la liste des services reliés (`authorize`, `callback`, `complete`, `GET /subscriptions`,
#39, ADR 0016) ; la connexion par Google en OIDC, web et mobile (#80, ADR 0029). Toute opération que le contrat ne
déclare pas publique exige une session (ADR 0008) ; les mots de passe sont hachés par Argon2id (ADR 0020).

Le code généré depuis le contrat, la copie du contrat et les fichiers de Swagger UI ne sont pas commités :
`go generate ./...` les produit, après un clone et après chaque changement de `contracts/openapi.yaml` ou du contrat
interne des connecteurs, `server/contracts/connectors.yaml`. Sans lui, le serveur ne compile pas. Le premier lancement télécharge Swagger UI (réseau nécessaire) ; les suivants ne le
retéléchargent que si sa version change (`internal/apidocs/package-lock.json`, ADR 0018).

Hors de Docker, chaque service a besoin de la base (voir « Joindre la base depuis la machine ») et de son propre
rôle, avec les mots de passe de `.env`. Les lire dans `.env` évite de les taper, donc de les laisser dans
l'historique du terminal :

```sh
cd server
go generate ./...                    # code généré, description et Swagger UI
. ../.env                            # variables du shell, non exportées
export DB_HOST=localhost DB_NAME="$POSTGRES_DB"
DB_USER=area_migrator DB_PASSWORD="$DB_MIGRATOR_PASSWORD" go run ./cmd/migrate
export CONNECTORS_TOKEN_API CONNECTORS_TOKEN_SCHEDULER CONNECTORS_TOKEN_WORKER TOKEN_ENCRYPTION_KEY
DB_USER=area_connectors DB_PASSWORD="$DB_CONNECTORS_PASSWORD" PORT=8081 go run ./cmd/connectors &
export DB_USER=area_api DB_PASSWORD="$DB_API_PASSWORD"
export CONNECTORS_URL=http://localhost:8081/internal CONNECTORS_TOKEN="$CONNECTORS_TOKEN_API"
export API_PUBLIC_URL=http://localhost:8080 WEB_ORIGIN
export SMTP_HOST=localhost SMTP_PORT SMTP_TLS SMTP_FROM   # Mailpit, publié par compose.dev.yaml
go run ./cmd/api                     # écoute sur le port 8080
PORT=9090 LOG_LEVEL=debug go run ./cmd/api
go test -race ./...
```

L'API ne démarre pas sans `CONNECTORS_URL` ni `CONNECTORS_TOKEN`. Elle sert quand même si les connecteurs ne répondent
pas : elle le journalise au démarrage, et seules les opérations qui en ont besoin échouent.

Si le compose tourne déjà, son service `api` occupe le port 8080 : l'arrêter d'abord (`docker compose stop api`),
ou lancer l'API sur un autre port (`PORT=9090`).

| Adresse | Contenu |
| ------- | ------- |
| `http://localhost:8080/api/docs/` | interface navigable de l'API, Swagger UI (ADR 0018) : se connecter par `POST /auth/token`, puis donner le jeton au bouton *Authorize* |
| `http://localhost:8080/api/openapi.yaml` | description de l'API, `contracts/openapi.yaml` tel quel |
| `http://localhost:8080/api/…` | opérations du contrat |

`-race` demande cgo, donc un compilateur C. Sous Windows sans gcc, lancer `go test ./...` ; la CI, sous Linux, garde
`-race` (ADR 0011).

### Configuration

Chaque service lit sa configuration dans ses variables d'environnement (ADR 0015). Une variable absente ou vide prend
sa valeur par défaut ; sans valeur par défaut, elle arrête le service au démarrage. Une valeur invalide l'arrête
aussi. Le message nomme chaque variable en cause, jamais un mot de passe.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `PORT` | port HTTP, sur toutes les interfaces | 1 à 65535 | `8080` |
| `LOG_LEVEL` | niveau minimal des logs ; dans le compose, réglable dans `.env` pour `migrate`, `api`, `connectors`, `scheduler` et `worker` | `debug`, `info`, `warn`, `error` | `info` |
| `DB_HOST` | hôte de PostgreSQL | `db` dans le compose, `localhost` hors Docker | aucun |
| `DB_PORT` | port de PostgreSQL | 1 à 65535 | `5432` |
| `DB_NAME` | base | la valeur de `POSTGRES_DB` | aucun |
| `DB_USER` | rôle du service (ADR 0014) | `area_migrator`, `area_api`… | aucun |
| `DB_PASSWORD` | mot de passe de ce rôle, jamais affiché | celui de `.env` | aucun |
| `WORKER_MAX_RUNS` | worker seul : nombre de runs exécutés en même temps (ENG-ASYNC) | 1 à 10000 | aucun : le worker ne démarre pas sans elle |
| `SCHEDULER_INTERVAL` | planificateur seul : temps entre deux cycles d'interrogation | durée Go de `1s` à `24h` (`1m`) | aucun : le planificateur ne démarre pas sans elle |
| `SCHEDULER_POLL_MARGIN` | planificateur seul : ce que chaque interrogation relit avant le curseur (ADR 0010) | `0s` à `1h` | `1m` |
| `OCCURRENCE_RETENTION` | planificateur seul : durée pendant laquelle un élément reste en mémoire pour la déduplication ; un élément plus ancien est ignoré | `1h` à `8760h` | `720h` (30 jours) |
| `CONNECTORS_TOKEN_API`, `CONNECTORS_TOKEN_SCHEDULER`, `CONNECTORS_TOKEN_WORKER` | connecteurs seuls : jeton de chaque service qui les appelle (ADR 0022), jamais affiché | au moins 32 caractères, tous différents (`openssl rand -hex 32`) | aucun : les connecteurs ne démarrent pas sans eux |
| `TOKEN_ENCRYPTION_KEY` | connecteurs seuls : clé qui chiffre les jetons délégués en base (ADR 0027), jamais affichée | 32 octets en hexadécimal, soit 64 caractères (`openssl rand -hex 32`) | aucun : les connecteurs ne démarrent pas sans elle |
| `TOKEN_ENCRYPTION_KEY_PREVIOUS` | connecteurs seuls, pendant une rotation : la clé que `TOKEN_ENCRYPTION_KEY` remplace, qui déchiffre et ne chiffre pas (ADR 0031), jamais affichée | même format, différente de `TOKEN_ENCRYPTION_KEY` | aucune : une seule clé |
| `CONNECTORS_URL` | API, worker et planificateur : adresse de l'API interne des connecteurs | URL `http` ou `https`, sans utilisateur, requête ni fragment (`http://connectors:8080/internal` dans le compose) | aucune : ni l'API, ni le worker, ni le planificateur ne démarrent sans elle |
| `CONNECTORS_TOKEN` | API, worker et planificateur : le jeton du service auprès des connecteurs, jamais affiché | pour l'API, la valeur de `CONNECTORS_TOKEN_API` ; pour le worker, celle de `CONNECTORS_TOKEN_WORKER` ; pour le planificateur, celle de `CONNECTORS_TOKEN_SCHEDULER` | aucun : ni l'API, ni le worker, ni le planificateur ne démarrent sans lui |
| `API_PUBLIC_URL` | API : son adresse telle que les navigateurs et les services la joignent ; après leur page de consentement, les services renvoient le navigateur sur `<API_PUBLIC_URL>/api/subscriptions/<service>/callback` (ADR 0016) | `http://localhost:8080`, sans chemin ; l'adresse de la machine sur le réseau pour relier un service depuis un téléphone | aucune : l'API ne démarre pas sans elle |
| `WEB_ORIGIN` | API seule : origine du client web, la seule acceptée avec le cookie de session sur une requête qui modifie des données, connexion web comprise (ADR 0008), et adresse des liens de confirmation (ADR 0030) | `http://localhost:4200`, sans chemin ni `/` final | aucune : le web ne peut ni se connecter ni rien modifier, et aucun compte ne peut être confirmé |
| `TRUSTED_PROXIES` | API seule : réseaux des proxys placés devant elle, les seuls dont elle lit `X-Forwarded-For` pour connaître l'adresse du client (ADR 0032) | réseaux séparés par des virgules (`172.16.0.0/12,192.168.0.0/16`) | aucun hors du compose ; dans le compose, les réseaux privés |

Le compose fixe ces variables pour chaque service. Viennent de `.env` : le nom de la base (`POSTGRES_DB`), le mot de
passe du rôle, pour les connecteurs les trois jetons `CONNECTORS_TOKEN_*`, `TOKEN_ENCRYPTION_KEY` et, si elles sont réglées,
`TOKEN_ENCRYPTION_KEY_PREVIOUS`, `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `DISCORD_CLIENT_ID`, `DISCORD_CLIENT_SECRET`, `DISCORD_BOT_TOKEN`, `SPOTIFY_CLIENT_ID`, `SPOTIFY_CLIENT_SECRET`, `GOOGLE_CLIENT_ID` et `GOOGLE_CLIENT_SECRET`, pour l'API `WEB_ORIGIN`, `API_PUBLIC_URL`, son jeton
(`CONNECTORS_TOKEN_API`) et, si elles sont réglées, `OIDC_ISSUER`, `OIDC_CLIENT_ID` et `OIDC_CLIENT_SECRET`, `TRUSTED_PROXIES`, ainsi que les variables `SMTP_*`, pour le planificateur `SCHEDULER_INTERVAL`, son jeton (`CONNECTORS_TOKEN_SCHEDULER`) et, si elles sont réglées,
`SCHEDULER_POLL_MARGIN` et `OCCURRENCE_RETENTION`, pour le worker `WORKER_MAX_RUNS`, son jeton (`CONNECTORS_TOKEN_WORKER`) et, s'il est réglé, `LOG_LEVEL`.
Au démarrage, chaque service vérifie que la base répond, et s'arrête sinon.

Les jetons délégués des services sont chiffrés en base par AES-256-GCM, avec la clé `TOKEN_ENCRYPTION_KEY`, que seuls
les connecteurs reçoivent (SEC-CRYPTO, ADR 0027, preuve dans `docs/security/SEC-CRYPTO.md`) :

- **la générer une fois**, par `openssl rand -hex 32`, et la mettre dans `.env`. La valeur de `.env.example` est
  publique : elle ne protège rien hors de sa machine. Au démarrage, les connecteurs journalisent `delegated tokens
  encrypted at rest` avec `key_id`, l'identifiant de la clé, jamais la clé ;
- **la garder à part de la base**, jamais avec ses sauvegardes : une copie de la base sans la clé ne donne aucun jeton.
  La clé perdue, aucun jeton ne se relit, et chaque utilisateur doit relier ses services ;
- **ne pas la changer à la main** : un jeton chiffré par une autre clé fait échouer les runs en
  `connectors_unavailable`, et les connecteurs journalisent en `ERROR` la clé qui leur manque. Aucune Subscription
  n'est touchée, et le planificateur reprend seul une fois l'ancienne clé remise. Mais chaque run est réessayé
  pendant environ 6 minutes, puis part en dead letter (ADR 0013) : passé ce délai, il faut rejouer ces runs un par un.
  Pour la changer, faire une rotation ;
- **la remplacer par une rotation**, sans arrêter les workflows (ADR 0031) : l'ancienne clé passe dans
  `TOKEN_ENCRYPTION_KEY_PREVIOUS`, la nouvelle dans `TOKEN_ENCRYPTION_KEY`, les connecteurs redémarrent avec les deux
  (`docker compose up -d --wait connectors`), puis `docker compose run --rm --no-deps connectors rotate-token-key`
  rechiffre les jetons. L'ancienne se retire quand la commande sort en `0`, et les connecteurs redémarrent encore.
  Procédure complète : `docs/security/SEC-CRYPTO.md`, §5.2 ;
- **après la migration 00018**, les jetons écrits en clair avant elle sont effacés, et les Subscriptions qui en avaient
  passent « à reconnecter » : relier le service de nouveau depuis l'écran des services.

Le service des connecteurs est le seul à appeler des services tiers. Tous ses appels passent par le client de
`internal/outbound`, borné par trois délais ; le lint refuse le client par défaut de Go, qui n'en a aucun. Un délai
dépassé, chez nous ou chez le service (`408`), fait échouer le nœud en `timeout`, temporaire : le run sera réessayé
(ADR 0013). Ces variables sont facultatives, et commentées dans `.env.example`. Le compose les transmet au service
`connectors`.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `OUTBOUND_CONNECT_TIMEOUT` | connexion TCP, puis négociation TLS : chacune a ce délai, la phase de connexion peut donc durer le double | durée Go (`5s`, `1500ms`), de 1ms à 15 s | `5s` |
| `OUTBOUND_HEADER_TIMEOUT` | attente des en-têtes de la réponse, une fois la requête envoyée | idem, au plus `OUTBOUND_TIMEOUT` | `10s` |
| `OUTBOUND_TIMEOUT` | appel entier, lecture de la réponse comprise | idem | `15s` |

`OUTBOUND_TIMEOUT` vaut le délai d'écriture de notre propre serveur : le verrou tenu pendant le renouvellement d'un
jeton (ADR 0008) ne dure pas plus. Une réponse de plus de 5 Mio est refusée (`invalid_response`), pour qu'un service
ne puisse pas épuiser la mémoire.

GitHub se relie par une OAuth App qui ne demande que le scope `public_repo` (ADR 0019). Le jeton peut lire et écrire
dans tous les dépôts publics de l'utilisateur, code compris, et jamais dans un dépôt privé ; nos nœuds ne font que lire
et commenter des issues. L'app de l'équipe, « AREA », appartient pour l'instant au compte `Zerrias0` : elle sert à la
démo et au déploiement, dont l'adresse de retour s'ajoutera à la même app.

**Chaque membre crée sa propre app pour travailler en local**, avec son identifiant et son secret dans son `.env` : aucun
secret ne circule entre nous (SYS-SECRETS). Pour la créer : sur GitHub, *Settings > Developer settings > OAuth Apps >
New OAuth App*, avec l'adresse de retour (*Redirect URI*) `http://localhost:8080/api/subscriptions/github/callback`. Une
app accepte jusqu'à 10 adresses de retour. Laisser décochée *Allow wildcard matching*, qui enverrait le code à d'autres
adresses, et vérifier dans les réglages de l'app qu'elle l'est restée.

**Jetons sans expiration : seulement pour une app créée avant le 5 janvier 2027.** L'ADR 0019 compte sur un jeton qui
n'expire pas : il faut donc décocher *Expire user access tokens* à la création. Selon le changelog GitHub du 04/12/2026,
une app enregistrée à partir du 5 janvier 2027 n'a plus cette option : ses jetons d'accès durent 8 h. Les connecteurs
les renouvellent avec le jeton de renouvellement (ADR 0008, #271), mais ce renouvellement n'a pas encore été essayé
contre GitHub, et un jeton de renouvellement inutilisé pendant 6 mois oblige à relier GitHub à nouveau. Créer son app
avant cette date, et, pour passer l'app de l'équipe dans une organisation, la **transférer** (*Transfer ownership*)
plutôt qu'en créer une nouvelle.

Les deux valeurs vont dans `.env`, et le compose les transmet au service des connecteurs, le seul qui les lit : il construit l'adresse de consentement avec l'identifiant, puis échange le code de la liaison avec le secret
(ADR 0016). Sans elles, l'API répond `404` à une liaison de GitHub, comme pour un service inconnu.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `GITHUB_CLIENT_ID` | connecteurs seuls : identifiant de l'OAuth App GitHub | donné par GitHub | aucun : GitHub ne peut pas être relié |
| `GITHUB_CLIENT_SECRET` | connecteurs seuls : secret de l'OAuth App, jamais affiché ; à donner avec `GITHUB_CLIENT_ID` | donné par GitHub | aucun |

Discord se relie en ajoutant à son serveur le bot de l'application, partagé par tous les utilisateurs (ADR 0019).
L'utilisateur choisit le serveur sur la page de consentement de Discord, qui ne propose que ceux qu'il peut gérer. Le bot
y demande trois permissions : voir les salons, envoyer des messages et lire l'historique des messages. La Subscription
garde l'id de ce serveur, lu dans la réponse de Discord à l'échange du code, jamais dans l'adresse de retour. Le jeton
d'utilisateur que Discord donne aussi n'est pas gardé : les nœuds agissent avec le jeton du bot. Relier Discord à nouveau
remplace le serveur.

**Chaque membre crée sa propre application pour travailler en local**, comme pour GitHub. Sur
[discord.com/developers/applications](https://discord.com/developers/applications), *New Application*, puis :

- page *OAuth2* : ajouter l'adresse de retour `http://localhost:8080/api/subscriptions/discord/callback`, puis copier
  *Client ID* et *Client Secret* ;
- page *Bot* : copier le jeton (*Reset Token*), laisser coché *Public Bot*, sans quoi seul le propriétaire de
  l'application peut ajouter le bot, et activer *Message Content Intent*, sans quoi l'Action « nouveau message »
  publie un texte vide (#85).

**Garder au bot la permission « Lire l'historique des messages »**, sur le serveur et sur le salon surveillé. Sans elle,
Discord répond une liste vide au lieu d'un refus : l'Action « nouveau message » ne trouve rien, sans erreur, et les
messages postés entre-temps sont perdus.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `DISCORD_CLIENT_ID` | connecteurs seuls : identifiant de l'application Discord | donné par Discord | aucun : Discord ne peut pas être relié |
| `DISCORD_CLIENT_SECRET` | connecteurs seuls : secret de l'application, jamais affiché ; à donner avec `DISCORD_CLIENT_ID` | donné par Discord | aucun |
| `DISCORD_BOT_TOKEN` | connecteurs seuls : jeton du bot, jamais affiché ni gardé en base ; un préfixe `Bot ` et les espaces autour sont retirés | donné par Discord | aucun : chaque nœud Discord échoue |

Spotify se relie par OAuth2, comme GitHub (ADR 0016), avec trois scopes : `user-library-read` pour lire les titres
likés, `playlist-modify-public` et `playlist-modify-private` pour ajouter un titre à une playlist. Le jeton d'accès dure
1 h : les connecteurs le renouvellent (ADR 0008, #271). Le jeton de renouvellement expire 6 mois après le consentement,
sans prolongation : il faut alors relier Spotify à nouveau.

**L'app de l'équipe est celle de Lucas.** Spotify n'ouvre une app qu'à son propriétaire, qui doit avoir Premium, et à
5 autres comptes au plus, ajoutés dans *User Management* (*Personal tier*). Les 3 autres membres y prennent 3 places,
et il en reste 2, dont une pour l'évaluateur. Un membre qui a Premium peut créer sa propre app pour travailler en local,
sur [developer.spotify.com/dashboard](https://developer.spotify.com/dashboard), *Create app*, avec l'API *Web API*.

**Spotify ne vérifie cette liste qu'aux appels, pas au consentement.** Un compte absent de *User Management* relie donc
Spotify sans erreur, puis rien ne se déclenche : l'échec n'apparaît que dans les logs (`poll failed`). Ajouter chaque
compte avant de le relier, avec l'e-mail exact de son compte Spotify.

**Limite connue : le quota.** Spotify limite les appels de toutes les apps d'un même propriétaire, sans publier le
chiffre. Quota épuisé, la REAction échoue sans nouvel essai, mais le planificateur rappelle l'Action à chaque
`SCHEDULER_INTERVAL`, sans attendre le délai de `Retry-After`. Laisser tourner la stack une journée avant une démo.

**Spotify refuse `localhost` comme adresse de retour**, et `http` hors d'une adresse de bouclage. L'adresse à déclarer
est donc `http://127.0.0.1:8080/api/subscriptions/spotify/callback`, et relier Spotify demande
`API_PUBLIC_URL=http://127.0.0.1:8080`. Les autres adresses de retour changent alors de la même façon : ajouter
`http://127.0.0.1:8080/api/subscriptions/<service>/callback` aux apps GitHub et Discord, et
`http://127.0.0.1:8080/api/auth/oidc/callback` au client OAuth de Google, sans quoi la connexion Google échoue.
Depuis un téléphone, avec l'adresse de la machine sur le réseau, Spotify ne peut pas être relié : il faudrait du
`https`.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `SPOTIFY_CLIENT_ID` | connecteurs seuls : identifiant de l'app Spotify | donné par Spotify | aucun : Spotify ne peut pas être relié |
| `SPOTIFY_CLIENT_SECRET` | connecteurs seuls : secret de l'app, jamais affiché ; à donner avec `SPOTIFY_CLIENT_ID` | donné par Spotify | aucun |

Gmail se relie par OAuth2, comme Spotify (ADR 0016), avec deux scopes : `gmail.readonly`, qui lit les mails sans pouvoir
les modifier, et `gmail.send`, qui en envoie sans pouvoir en lire. Le scope plus étroit `gmail.metadata` interdit la
recherche, dont le filtre de l'Action a besoin. Le jeton d'accès dure 1 h, et les connecteurs le renouvellent (ADR 0008).
Les nœuds lisent l'expéditeur, l'objet, les premiers mots et la date d'un mail, jamais son corps.

**Google laisse l'utilisateur n'accorder qu'un des deux accès : la liaison est alors refusée.** Il faut relier Gmail en
cochant les deux. Un compte relié avant l'ajout de `gmail.send` continue de lire les mails, mais l'envoi échoue en
`forbidden` jusqu'à ce qu'il soit relié à nouveau. « Mes services » n'a pas de bouton pour un service déjà relié : retirer
d'abord l'accès d'AREA dans [son compte Google](https://myaccount.google.com/connections). Au prochain appel à Gmail, le
service passe à « À reconnecter », et le bouton apparaît.

**Un mail envoyé par AREA ne déclenche jamais `gmail.email_received`**, quel que soit le compte qui le reçoit. Sinon, deux
comptes qui se répondent automatiquement ne s'arrêteraient jamais : `Re: bug` correspond encore au filtre `subject:bug`.
L'envoi pose l'en-tête `X-AREA-Reaction`, que l'Action lit. Un workflow Gmail ne peut donc pas en lancer un autre par mail.

Google Calendar utilise le même client OAuth que Gmail, mais se relie à part, avec son propre consentement (ADR 0008) et un
seul scope : `calendar.events.owned`, qui lit et écrit les événements des agendas dont l'utilisateur est propriétaire. Un
agenda partagé par quelqu'un d'autre ne peut donc pas être utilisé. Retirer l'accès d'AREA dans son compte Google coupe les
deux services à la fois.

**`calendar.event_starting` se déclenche une fois par événement et par heure de début**, dès qu'il reste moins de N minutes.
Un événement déplacé se déclenche donc à nouveau. Les événements sur la journée entière, ceux que l'utilisateur a refusés et
ceux qu'AREA crée ne se déclenchent jamais : sinon, un workflow qui crée un événement à `{{ trigger.start }}` se
relancerait sans fin. `calendar.create_event` marque pour cela ses événements par la propriété privée `areaReaction`.
Désactiver puis réactiver le workflow pendant ces N minutes le relance pour le même événement.

**Chaque membre crée son propre client OAuth pour travailler en local**, sur
[console.cloud.google.com](https://console.cloud.google.com), dans un projet Google Cloud à part, distinct de celui de la
connexion OIDC (ADR 0008) :

- activer les API *Gmail API* et *Google Calendar API* ;
- écran de consentement : type *External*, scopes `https://www.googleapis.com/auth/gmail.readonly`,
  `https://www.googleapis.com/auth/gmail.send` et `https://www.googleapis.com/auth/calendar.events.owned`, et chaque
  compte Google à relier dans les utilisateurs de test (100 au plus) ;
- *Credentials* > *Create credentials* > *OAuth client ID*, type *Web application*, avec les adresses de retour
  `http://localhost:8080/api/subscriptions/gmail/callback` et
  `http://localhost:8080/api/subscriptions/calendar/callback`. Avec `API_PUBLIC_URL=http://127.0.0.1:8080`, que demande
  Spotify, ajouter aussi les deux mêmes adresses sur `http://127.0.0.1:8080`.

Google refuse une adresse de retour en `http` ou sur une adresse IP, sauf en local : depuis un téléphone, avec l'adresse
de la machine sur le réseau, Gmail et Google Calendar ne peuvent pas être reliés.

**L'app reste au statut *Testing* : l'accès expire 7 jours après le consentement.** La Subscription passe alors « à
reconnecter », et ses workflows sont en pause jusqu'à ce que l'utilisateur relie le service. Relier Gmail et
Google Calendar moins de 7 jours avant une démo.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `GOOGLE_CLIENT_ID` | connecteurs seuls : identifiant du client OAuth de Gmail et de Google Calendar, à ne pas confondre avec `OIDC_CLIENT_ID` | donné par Google | aucun : ni Gmail ni Google Calendar ne peuvent être reliés |
| `GOOGLE_CLIENT_SECRET` | connecteurs seuls : secret du client, jamais affiché ; à donner avec `GOOGLE_CLIENT_ID` | donné par Google | aucun |

La connexion par Google passe par OIDC, que l'API mène elle-même (ADR 0008, ADR 0029) : elle échange le code, vérifie
le jeton d'identité, puis jette les jetons de Google. Un compte est retrouvé par son identité Google, jamais par son
adresse : une identité inconnue dont l'adresse a déjà un compte local reçoit `409 email_already_registered`. Une
adresse que Google n'a pas vérifiée (`email_verified`) est refusée, en `400 oauth_exchange_failed`.

**Chaque membre crée son propre client OAuth pour travailler en local.** Dans un projet Google Cloud à part, distinct
de celui de Gmail et de Calendar, *APIs & Services* > *Credentials* > *Create credentials* > *OAuth client ID*, type
*Web application*, avec l'adresse de retour `http://localhost:8080/api/auth/oidc/callback` (`<API_PUBLIC_URL>` suivi de
`/api/auth/oidc/callback`). L'écran de consentement ne demande que `openid`, `email` et `profile`. Les trois valeurs
vont dans `.env`, et le compose les transmet à l'API seule. Sans elles, les quatre opérations `/auth/oidc/…` répondent
`404` et `GET /api/health` montre `oidc` à `not_configured`. Une fois réglées, la vérification `oidc` relit le
document de découverte de Google à chaque tour, et une panne de Google fait répondre `503` (ADR 0026).

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `OIDC_ISSUER` | API seule : émetteur du fournisseur, sous lequel se trouve son document de découverte | `https://accounts.google.com`, en `https` | aucun : pas de connexion OIDC |
| `OIDC_CLIENT_ID` | API seule : identifiant du client OAuth | donné par Google | aucun |
| `OIDC_CLIENT_SECRET` | API seule : secret du client OAuth, jamais affiché ; les trois variables vont ensemble, une ou deux sur trois empêchent l'API de démarrer | donné par Google | aucun |

L'API envoie elle-même le lien de confirmation d'un compte (ADR 0030), en français ou en anglais selon l'en-tête
`Accept-Language` de la requête. Le lien vaut 24 heures et ne sert qu'une fois, avec le mot de passe de
l'inscription ; un nouveau lien annule l'ancien. L'envoi part après la réponse, avec deux réessais si le serveur SMTP
est injoignable ou refuse pour un temps. Un échec définitif est journalisé en `ERROR` (`background task failed`), sans
l'adresse du destinataire : l'utilisateur demande alors un nouveau lien. Un envoi en cours quand l'API tombe est perdu
de la même façon.

Pour de vrais e-mails, remplacer dans `.env` les valeurs de Mailpit par celles d'un fournisseur SMTP : `SMTP_TLS=starttls`
sur le port 587, ou `implicit` sur le port 465, avec son identifiant et son mot de passe. Mailpit démarre quand même avec
la stack, sans rien recevoir.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `SMTP_HOST` | API seule : serveur SMTP | `mailpit` dans `.env.example` | aucun : l'API ne démarre pas sans lui |
| `SMTP_PORT` | API seule : port du serveur | 1 à 65535 ; `1025` pour Mailpit | `587` |
| `SMTP_TLS` | API seule : chiffrement de la connexion | `starttls`, exigé du serveur ; `implicit`, TLS dès la connexion ; `none`, pour Mailpit seulement | `starttls` |
| `SMTP_FROM` | API seule : expéditeur | adresse, avec ou sans nom (`AREA <no-reply@example.com>`) | aucun : l'API ne démarre pas sans lui |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | API seule : connexion au serveur ; à donner ensemble, refusés avec `SMTP_TLS=none`, mot de passe jamais affiché | donnés par le fournisseur | aucun |

### Limite des tentatives

Au-delà de ces seuils, l'API répond `429 too_many_requests` (ADR 0032) :

| Opérations | Par adresse du client | Par e-mail visé |
| ---------- | --------------------- | --------------- |
| connexion, web et mobile | 30 tentatives en 15 min | 100 mots de passe refusés en 15 min |
| inscription et renvoi du lien de confirmation | 10 appels en 1 h | 30 e-mails en 1 h |
| connexion OIDC | 60 appels en 15 min | aucun |

En local, tous les clients de la machine ont la même adresse et partagent ces limites. Les compteurs sont en mémoire :
`docker compose restart api` les remet à zéro.

Derrière un proxy, l'API ne connaît l'adresse du client que si le réseau du proxy est dans `TRUSTED_PROXIES`. Sinon,
tous les utilisateurs du web partagent une seule limite.

### Logs

Une ligne JSON par événement, sur la sortie standard. Chaque requête donne une ligne `request served` avec la
méthode, le motif de la route (`GET /workflows/{id}`), le statut et la durée, jamais le chemin réel, la query string
ni les en-têtes. Les attributs dont le nom désigne un secret (`password`, `token`, `cookie`…) sont remplacés par
`[REDACTED]` (ADR 0015).

```sh
go run ./cmd/api | jq 'select(.status >= 500)'
```
