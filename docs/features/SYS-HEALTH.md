# SYS-HEALTH : vérifications de santé

« Dites-moi quelle dépendance est en panne. »

Décision : ADR 0026. Code : `server/internal/health`, `server/internal/api/health.go`, `server/cmd/api/healthcheck.go`.
Tickets : #67 (endpoint), #102 (compose, démonstration, cette page).

## 1. Critères et où les observer

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Un endpoint HTTP lisible par une machine rapporte chaque dépendance séparément : au moins la base, les fournisseurs d'authentification tiers et ce qui fait tourner les hooks | `GET /api/health` (§3.1) : `database`, `connectors`, `hooks`, `oidc`, toujours dans cet ordre ; contrat `contracts/openapi.yaml`, schéma `Health` | fait ; `oidc` demande un client Google configuré (§3.5) |
| L'échec d'une dépendance requise fait échouer la réponse | `503` dès qu'une entrée requise est `failing` (§3.2 à §3.4) | fait |
| L'évaluateur arrête le conteneur de la base et la voit identifiée | `docker compose stop db`, puis `GET /api/health` : `database` en `failing` (§3.2) | fait |
| Les vérifications sont bornées : la réponse arrive en moins d'une seconde, même si une dépendance est injoignable | 300 ms par vérification, toutes en parallèle : base figée, réponse en 0,30 s (§3.3) | fait |
| Aucun secret, aucune chaîne de connexion ni trace d'erreur n'est exposé | la réponse ne porte qu'un code fixe (`unreachable`, `timeout`, `no_worker`) ; la cause va dans les journaux (§4) | fait |

Les tests le couvrent aussi : `server/internal/health` (délai, parallélisme, codes, résultat gardé, journaux),
`server/internal/api/health_test.go` (base arrêtée, aucun secret dans la réponse), `server/internal/database/health_test.go`
(les vérifications avec le rôle de l'API, sur une vraie base), `server/cmd/api/healthcheck_test.go` (healthcheck du compose).

## 2. Ce qui est vérifié

| Entrée | Vérification | Requise |
| ------ | ------------ | ------- |
| `database` | `SELECT 1` avec le rôle de l'API | oui |
| `connectors` | l'opération interne `getHealth` des connecteurs, avec le jeton de l'API (ADR 0022) | oui |
| `hooks` | un bail de leader River encore valide (`expires_at > now()`, heure de la base) : au moins un worker tourne | oui |
| `oidc` | relit le document de découverte du fournisseur (`OIDC_ISSUER`) ; `not_configured` sans les variables `OIDC_*` | oui, dès qu'il est configuré |

GitHub et Discord ne sont pas vérifiés : ils donnent un accès délégué en OAuth2, pas une authentification (ADR 0008).
Le résultat est gardé 2 s : un flot d'appels anonymes coûte au plus une vérification toutes les 2 s.

## 3. Démonstration

Sur la stack du compose (`docker compose up -d --wait`). Les sorties ci-dessous ont été relevées le 21/12/2026, sur une
stack lancée avec `.env.example`. Attendre 2 s entre deux appels, à cause du résultat gardé.

```bash
curl -s -w '\nHTTP %{http_code} en %{time_total} s\n' http://localhost:8080/api/health
```

### 3.1 Tout va bien

```json
{"dependencies":[{"duration_ms":0,"name":"database","required":true,"state":"ok"},{"duration_ms":0,"name":"connectors","required":true,"state":"ok"},{"duration_ms":1,"name":"hooks","required":true,"state":"ok"},{"duration_ms":0,"name":"oidc","required":false,"state":"not_configured"}]}
HTTP 200 en 0.002615 s
```

### 3.2 Base arrêtée

```bash
docker compose stop db
```

```json
{"dependencies":[{"duration_ms":2,"failure":"unreachable","name":"database","required":true,"state":"failing"},{"duration_ms":0,"name":"connectors","required":true,"state":"ok"},{"duration_ms":2,"failure":"unreachable","name":"hooks","required":true,"state":"failing"},{"duration_ms":0,"name":"oidc","required":false,"state":"not_configured"}]}
HTTP 503 en 0.003175 s
```

`hooks` échoue aussi : il lit le bail du worker dans la base, et ne peut plus rien affirmer. `database` est la cause.
Après `docker compose start db`, la réponse revient à `200` en 3 s.

### 3.3 Base qui ne répond plus

```bash
docker compose pause db      # puis docker compose unpause db
```

```json
{"dependencies":[{"duration_ms":301,"failure":"timeout","name":"database","required":true,"state":"failing"},{"duration_ms":0,"name":"connectors","required":true,"state":"ok"},{"duration_ms":300,"failure":"timeout","name":"hooks","required":true,"state":"failing"},{"duration_ms":0,"name":"oidc","required":false,"state":"not_configured"}]}
HTTP 503 en 0.302032 s
```

La base accepte la connexion sans répondre : chaque vérification s'arrête à 300 ms, et la réponse arrive en 0,30 s.
Un pool de connexions de l'API saturé donnerait le même `timeout` alors que PostgreSQL va bien : l'API ne pourrait
alors pas servir non plus.

### 3.4 Plus aucun worker

```bash
docker compose stop worker   # puis docker compose start worker
```

```json
{"dependencies":[{"duration_ms":0,"name":"database","required":true,"state":"ok"},{"duration_ms":0,"name":"connectors","required":true,"state":"ok"},{"duration_ms":0,"failure":"no_worker","name":"hooks","required":true,"state":"failing"},{"duration_ms":0,"name":"oidc","required":false,"state":"not_configured"}]}
HTTP 503 en 0.001309 s
```

Un arrêt propre libère le bail : `no_worker` dès l'appel suivant. Un worker tué (`docker kill`) garde son bail
jusqu'à son échéance : `no_worker` est apparu au bout de 14 s, sous les 15 s prévues par l'ADR 0026. Relancé, le
worker reprend le bail en 2 s.

### 3.5 Fournisseur OIDC

`.env.example` laisse les variables `OIDC_*` vides, d'où `not_configured` plus haut. Avec elles (README,
« Configuration »), `oidc` devient une dépendance requise. Extraits relevés le 29/12/2026, services lancés hors du
compose, avec `OIDC_ISSUER=https://accounts.google.com`, puis avec un émetteur injoignable :

```json
{"duration_ms":54,"name":"oidc","required":true,"state":"ok"}
```

```json
{"failure":"unreachable","name":"oidc","required":true,"state":"failing"}
```

La première réponse était en `200`, la seconde, donnée ici sans sa durée, en `503`.

## 4. Healthcheck du compose et journaux

Le service `api` du compose a un healthcheck : `api healthcheck`, le programme de l'API lui-même, puisque son image
n'a ni shell ni client HTTP. Il appelle `/api/health` et accepte `200` et `503` : il dit que l'API sert, pas que ses
dépendances vont bien (ADR 0026). Une panne d'un service tiers ne fait donc pas échouer `docker compose up --wait`.

Base arrêtée, `docker compose ps api` affiche toujours `(healthy)` dans la colonne STATUS. La sortie du healthcheck
dit pourquoi : elle est dans le champ `Output` de chaque entrée de

```bash
docker inspect --format '{{json .State.Health.Log}}' "$(docker compose ps -q api)"
```

```text
health check: the API answered 503, a dependency fails: see GET /api/health
```

`docker compose ps -q api` donne l'identifiant du conteneur, quel que soit le nom du dossier du clone : le compose n'a
pas de `name:`, et le nom du conteneur en dépend (`area-api-1`, ou `g-yep-500-par-5-1-area-10-api-1` depuis le dépôt de
rendu).

Le healthcheck appelle `/api/health` toutes les 30 s : les vérifications tournent donc au moins une fois toutes les
30 s, même si personne n'appelle l'endpoint. Une panne est ainsi journalisée en 30 s au plus. Avec OIDC configuré, cela
fait aussi un appel au fournisseur toutes les 30 s.

La cause d'une panne n'est jamais dans la réponse : seulement dans les journaux de l'API (`docker compose logs api`),
une ligne quand une dépendance tombe, une quand elle revient, pas une par appel (extrait, sans l'horodatage, et l'erreur de
résolution que pgx répète une fois) :

```text
{"level":"WARN","msg":"health check failing","dependency":"database","failure":"unreachable","error":"query the database: failed to connect to `user=area_api database=area`: hostname resolving error: lookup db on 127.0.0.11:53: server misbehaving"}
{"level":"INFO","msg":"health check back","dependency":"database"}
```

Les journaux nomment le rôle et la base, jamais un mot de passe. Vérifié sur la même stack : aucun des secrets de
`.env.example` (`POSTGRES_PASSWORD`, `DB_API_PASSWORD`, `CONNECTORS_TOKEN_API`, `TOKEN_ENCRYPTION_KEY`) n'apparaît
dans les journaux de l'API après les quatre pannes ci-dessus.

## 5. Limites

- **`oidc` ne s'observe qu'avec un client Google configuré** : la stack de démonstration doit avoir ses variables
  `OIDC_*`, sinon l'entrée reste `not_configured`.
- **Le planificateur n'est pas vérifié directement** : arrêté, seuls ses journaux et `docker compose ps` le montrent
  (ADR 0026).
- **Seul `api` a un healthcheck dans le compose.** `getHealth` des connecteurs exige un jeton d'appelant (ADR 0022),
  et le worker et le planificateur n'ont pas de serveur HTTP : `docker compose up --wait` ne les attend que jusqu'à ce
  qu'ils tournent. Leur état se lit dans `/api/health`, par `connectors` et `hooks`, sauf pour le planificateur.
- **L'endpoint est public** : n'importe qui voit quelle dépendance est en panne, sans adresse ni version.
