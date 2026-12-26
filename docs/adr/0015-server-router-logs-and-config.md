# 0015. Routeur, journalisation et configuration du serveur

- **Statut :** Accepté le 2026-12-08 (#161) ; complété par l'ADR 0017 sur un point : les variables de la base, dont
  quatre sans valeur par défaut
- **Date :** 2026-12-07
- **Décideurs :** Orion (serveur, proposition), à valider par Thiago (serveur, CI) et Lucas (code généré, #36)
- **Pourquoi un ADR :** l'ADR 0001 laisse le routeur « à trancher ». Ce choix fixe le mode de génération
  d'`oapi-codegen` (#36) et la forme de chaque handler. Le format des logs et la lecture de la configuration
  s'appliquent aux quatre services, et SYS-SECRETS (#103) exige qu'aucun secret n'apparaisse dans les logs d'un run.
  Changer l'une de ces briques plus tard toucherait tous les services.
- **Relations :** cet ADR **tranche le choix du routeur** laissé ouvert par l'ADR 0001.

## Contexte

- Le serveur est en Go (ADR 0001) : quatre services dans un seul module (ADR 0005, ADR 0011). L'API et les connecteurs
  servent du HTTP. Le planificateur et le worker devront au moins exposer leur santé (SYS-HEALTH, #67).
- Le serveur est généré depuis le contrat par `oapi-codegen` (ADR 0006). Le PoC de l'ADR 0006 a utilisé ses modes
  `std-http-server` et `strict-server`, qui s'appuient sur le `http.ServeMux` de la bibliothèque standard.
- SEC-DEPS demande de surveiller chaque dépendance (`govulncheck`). Moins il y en a, moins il y a d'alertes à trier.
- Les secrets passent uniquement par des variables d'environnement (règle de sécurité de l'équipe), et le compose
  les transmet aux services de la même façon. SYS-SECRETS sera vérifié par un `grep` des logs d'un run complet.
- L'équipe est débutante en Go : chaque ligne doit pouvoir être expliquée en soutenance.

## Options envisagées

### Routeur

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`http.ServeMux`** (Go 1.22 et suivants) | aucune dépendance ; méthode et paramètres dans le motif (`GET /workflows/{id}`), 405 automatique ; mode `std-http-server` d'`oapi-codegen` déjà prouvé par le PoC de l'ADR 0006 | aucun middleware fourni : log par requête et reprise après panique à écrire ; pas de groupes de routes |
| chi | compatible `net/http` ; middlewares fournis (`RequestID`, `Recoverer`, `Timeout`) ; groupes de routes ; mode `chi-server` d'`oapi-codegen` | une dépendance de plus ; mode `chi-server` jamais testé par l'équipe |
| Gin ou Echo | framework complet : binding, validation, middlewares | types de handler propres au framework, loin de `net/http` et du mode testé ; plus de dépendances |

### Journalisation

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`log/slog`** | bibliothèque standard depuis Go 1.21 ; sortie JSON intégrée ; `LogValuer` pour masquer une valeur et `ReplaceAttr` pour filtrer chaque attribut | plus d'allocations que zerolog, sans effet à notre charge |
| zerolog | JSON sans allocation, le plus rapide | une dépendance ; API chaînée différente du reste de la bibliothèque standard ; masquage à écrire aussi |
| zap | rapide, très configurable | dépendance plus lourde ; deux API (`Logger` et `SugaredLogger`) à apprendre |

### Configuration

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Chargeur écrit à la main** (`os.LookupEnv`) | aucune dépendance ; valeur par défaut et validation lisibles au même endroit | un peu de code répété par variable |
| `caarlos0/env` | struct tags (`env`, `envDefault`, `required`), conversion des types | une dépendance ; la validation métier (plage du port) reste à écrire |
| viper ou koanf | fichiers, variables et options de ligne de commande | lourd, nombreuses dépendances transitives, pour des fichiers et des options que nous n'utilisons pas |

### Secrets dans les logs

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Type `secret.Value` et filtre sur les noms d'attributs** | deux protections indépendantes : la valeur typée n'est jamais imprimée, et un secret passé par erreur en chaîne brute sous une clé `password` ou `token` est masqué quand même | deux mécanismes à expliquer ; le filtre masque aussi des clés anodines (voir les conséquences) |
| Type seul | une seule règle | un secret passé en chaîne brute dans un log n'est pas rattrapé |
| Filtre seul | rien à typer | un secret logué sous une clé anodine, ou formaté par `fmt` dans une erreur, passe |

## Décision

> Le serveur route avec le **`http.ServeMux` de la bibliothèque standard**, journalise en JSON avec **`log/slog`**,
> lit sa configuration dans l'environnement avec un **chargeur écrit à la main**, et protège les secrets par un
> **type `secret.Value` et un filtre sur les noms d'attributs**. Aucune de ces briques n'ajoute de dépendance.

Règles :
- **routes** : chaque service HTTP enregistre ses routes sur un `*http.ServeMux`, puis l'enveloppe avec
  `httpserver.Wrap`. #36 génère le serveur en modes `std-http-server` et `strict-server`, et branche les handlers
  générés sur ce même mux ;
- **serveur** : `httpserver.Serve` fixe les délais de lecture et d'écriture (contre les clients lents) et, à l'arrêt
  (`SIGTERM` de `docker stop`, `Ctrl+C`), attend la fin des requêtes en cours pendant 8 s au plus, sous les 10 s que
  `docker stop` laisse avant de tuer le conteneur ;
- **log par requête** : méthode, motif de la route (`GET /workflows/{id}`, ou `unmatched` sans motif), statut et
  durée. **Jamais** le chemin réel, la query string, les en-têtes ni le corps : un chemin peut porter un jeton à usage
  unique, une query string un code OAuth2, et les en-têtes le cookie de session ;
- **logs** : `logging.New` écrit une ligne JSON par événement sur la sortie standard, que Docker collecte. Une
  panique dans un handler donne une réponse 500 et une ligne d'erreur avec la pile d'appels ;
- **configuration** : `config.Load` lit les variables, avec une valeur par défaut quand elles sont absentes ou vides.
  Une valeur invalide arrête le service au démarrage, avec toutes les erreurs dans le même message. Les premières
  variables sont `PORT` (8080 par défaut) et `LOG_LEVEL` (`debug`, `info`, `warn` ou `error`, `info` par défaut).
  L'ADR 0017 y ajoute les variables de la base : `DB_PORT` (5432 par défaut), et `DB_HOST`, `DB_NAME`, `DB_USER` et
  `DB_PASSWORD`, sans valeur par défaut, `DB_PASSWORD` en `secret.Value`. Absente ou vide, l'une de ces quatre
  arrête le service avec une erreur qui la nomme.
  Toute nouvelle variable est ajoutée à `config.Load`, à `.env.example` et au README, sauf les `DB_*` : le compose
  les fixe pour chaque service à partir des `DB_<ROLE>_PASSWORD` (ADR 0017) ;
- **secrets** : toute valeur secrète lue dans la configuration est un `secret.Value`. `fmt`, `encoding/json` et
  `log/slog` l'affichent `[REDACTED]`. Seul `Reveal()` rend la valeur, à l'endroit où elle sert (ouvrir une
  connexion), jamais pour l'afficher. Une erreur de configuration ne répète jamais une valeur secrète ;
- **filtre** : sans tenir compte de la casse, un attribut est masqué si sa clé, ou le nom d'un groupe qui le
  contient, contient `password`, `passwd`, `passphrase`, `secret`, `token`, `authorization`, `bearer`, `cookie`,
  `session`, `jwt`, `api_key`, `apikey`, `private_key`, `credential`, `signature`, `dsn`, `database_url` ou
  `connection_string`, ou si elle vaut exactement `code` (code OAuth2) ou `key`. Ces deux-là ne sont pas cherchés à
  l'intérieur d'une clé, sinon `status_code` serait masqué ;
- **codes d'erreur** : un code d'erreur du contrat (`ApiError.code`, `StepError.code`) se logue sous la clé
  `error_code`, jamais sous `code`, que le filtre masque ;
- **messages et erreurs** : une donnée variable va dans un attribut, jamais dans le texte du message
  (`logger.Info("login", "user_id", id)`, pas `"login of " + email`). Le filtre ne lit ni le message, ni le texte
  d'une erreur, ni les clés d'une map ou d'une struct loguée comme un seul attribut : un secret n'y entre jamais, et
  une erreur qui peut en contenir un (URL de connexion avec mot de passe) n'est pas loguée telle quelle.

Raisons qui ont tranché :
- **Aucune dépendance** pour ces trois briques, donc rien à surveiller pour SEC-DEPS.
- **Déjà prouvé** : le PoC de l'ADR 0006 a fait tourner `oapi-codegen` en mode `std-http-server` sur ce routeur.
- **Deux protections contre les fuites de secrets**, chacune testée, plutôt qu'une seule règle de relecture.

Options écartées, pour ce projet :
- **chi** : ses middlewares utiles ici se résument au log par requête et à la reprise après panique, une centaine de
  lignes avec les tests. Une dépendance et un mode de génération non testé coûtent plus que ces lignes.
- **Gin ou Echo** : leurs handlers ne sont pas des `http.Handler`, alors que le mode de génération testé et toute la
  bibliothèque standard en attendent.
- **zerolog et zap** : leur avantage, la vitesse, ne compte pas à notre charge. zap ajoute deux API à apprendre.
- **`caarlos0/env`** : il économise peu de code pour deux variables, et la validation métier resterait à écrire.
- **viper et koanf** : tout passe par l'environnement, leurs fichiers et options ne serviraient pas.
- **Type seul, filtre seul** : chacun laisse passer un cas que l'autre attrape.

### Ajouter une route

Un endpoint appelé par un client ne s'écrit jamais à la main avec `mux.HandleFunc` : il part du contrat (ADR 0006).
Les étapes ci-dessous valent depuis #36, qui a mis en place la génération ; les noms ci-dessous sont ceux du code généré
depuis `contracts/openapi.yaml`.

1. **Décrire l'endpoint dans le contrat**, dans une PR dédiée : `contracts/openapi.yaml` pour le contrat public,
   `server/contracts/connectors.yaml` pour le contrat interne des connecteurs. On y décrit le chemin, la méthode, les
   paramètres, le corps et chaque réponse, erreurs comprises. `redocly lint` doit passer, et les responsables des
   clients sont prévenus.
2. **Régénérer** depuis `server/` avec `go generate ./...` : le code va dans `internal/generated/`, qui n'est pas
   commité (ADR 0011). L'interface `StrictServerInterface` gagne une méthode par opération : tant qu'elle n'est pas
   implémentée, le serveur ne compile plus.
3. **Implémenter la méthode** dans le paquet du service (`internal/api` pour le contrat public), à la place de celle
   de `server.go`, qui répond `500 internal_error` tant que personne ne l'a écrite. Elle reçoit les paramètres déjà
   décodés, et ne peut renvoyer que les réponses déclarées dans le contrat : une réponse hors contrat ne compile pas.
   Une réponse partagée du contrat (`#/components/responses/NotFound`) s'écrit par son type `…JSONResponse`.

   ```go
   func (s *Server) GetWorkflow(ctx context.Context, req publicapi.GetWorkflowRequestObject) (publicapi.GetWorkflowResponseObject, error) {
       found, err := s.workflows.Find(ctx, req.WorkflowId)
       if errors.Is(err, workflow.ErrNotFound) {
           return publicapi.GetWorkflow404JSONResponse{NotFoundJSONResponse: publicapi.NotFoundJSONResponse{
               Code: publicapi.ApiErrorCodeNotFound, Message: "workflow not found",
           }}, nil
       }
       if err != nil {
           return nil, fmt.Errorf("get workflow: %w", err)
       }
       return publicapi.GetWorkflow200JSONResponse(toAPI(found)), nil
   }
   ```

4. **Ne rien enregistrer à la main** : `api.NewRouter` branche tous les handlers générés sur le `ServeMux`
   (`publicapi.HandlerWithOptions`, sous `BaseURL` `/api`, ajouté par #36). Le motif de la route, par exemple
   `GET /api/workflows/{workflow_id}`, vient du contrat, et c'est lui qu'écrit le log de requête. `httpserver.Wrap`
   enveloppe déjà le mux : la nouvelle route a son log, sa reprise après panique et ses délais sans ligne de plus.
5. **Tester** le succès et les erreurs importantes avec `net/http/httptest`, en passant par `api.NewRouter` pour
   éprouver aussi le routage. Le test de conformité (ADR 0006) vérifie que les réponses respectent le contrat.

Seul un endpoint qu'aucun client n'appelle peut s'enregistrer à la main sur le mux de `api.NewRouter`, avec un motif
qui porte la méthode (`mux.HandleFunc("GET /chemin", handler)`). Son existence se décide dans son propre ticket. Les
tests de `internal/httpserver/middleware_test.go` montrent ce mécanisme sur des routes de test.

### Preuve

Pas de PoC séparé : le squelette du serveur (#33) est la preuve, et ses tests tournent avec `go test -race ./...`
depuis `server/`.

| Vérification | Résultat | Test |
| ------------ | -------- | ---- |
| `secret.Value` avec tous les verbes de `fmt`, dans une erreur, en JSON, avec slog (JSON et texte) | jamais imprimé | `internal/secret/secret_test.go` |
| Clés sensibles, y compris en majuscules, dans un groupe, avec `With` et `WithGroup` ; `status_code` gardé | masquées | `internal/logging/logging_test.go` |
| Log d'une requête avec un jeton dans le chemin, un code dans la query, un cookie et un `Authorization` | aucun des quatre dans les logs | `internal/httpserver/middleware_test.go` |
| Panique dans un handler | réponse 500, une ligne d'erreur, une ligne de requête en 500 | idem |
| Arrêt pendant le service | retour sans erreur, ligne `server stopped` | `internal/httpserver/server_test.go` |
| `PORT=abc LOG_LEVEL=loud` | les deux erreurs dans un seul message, code de sortie 1 | `internal/config/config_test.go`, et à la main |

## Conséquences

- **Positives :**
  - aucune dépendance ajoutée au serveur ;
  - la même mécanique HTTP pour tous les services : délais, log par requête, reprise après panique, arrêt propre ;
  - des logs JSON, une ligne par événement, filtrables avec `jq` ou `grep` ;
  - une configuration invalide arrête le service au démarrage, au lieu d'une erreur plus tard en plein run.
- **Négatives :**
  - **les middlewares sont à nous** : le log par requête et la reprise après panique sont écrits, testés et maintenus
    par l'équipe. Chaque nouveau besoin transverse (identifiant de requête, CORS pour le client web, limite de débit)
    sera aussi du code à nous.
  - **le filtre masque trop** : une clé comme `token_count` ou `tokens_expire_at` est masquée, comme un code d'erreur
    logué sous `code`. Nous renommons la clé (`expires_at`, `error_code`) plutôt que d'affaiblir le filtre.
  - **le filtre ne lit ni les messages, ni les erreurs, ni l'intérieur d'une map ou d'une struct** :
    `logger.Info("password is " + p)` passe, comme une erreur de connexion qui recopie l'URL de la base. Ces règles se
    vérifient en relecture, aucun outil ne les contrôle.
  - **le log d'un 404 ne dit pas quelle URL a été demandée**, puisque le chemin réel n'est jamais écrit. Pour
    enquêter, il faut reproduire la requête.
  - **pas de groupes de routes** : appliquer un middleware à une partie des routes (authentification) se fait en
    enveloppant chaque handler, ou un sous-mux, à la main.
- **Neutres :**
  - réponses d'erreur hors des opérations, décidées par #36 : sous `/api`, une route inconnue, ou une méthode que le
    contrat ne déclare pas sur un chemin connu, répond `404 not_found` au format `ApiError`, pas le texte brut du
    `ServeMux` (donc un 404 plutôt qu'un 405, que le contrat ne déclare pas). Un paramètre ou un corps illisible
    répond `400 invalid_request`, qui nomme le paramètre sans recopier la valeur reçue. Hors de `/api`, le `ServeMux`
    garde ses 404 en texte brut ;
  - chaque service écoute sur `PORT`, 8080 par défaut. Dans le compose, chaque conteneur a le sien ; en local, deux
    services lancés en même temps demandent deux valeurs de `PORT` différentes ;
  - `LOG_LEVEL` accepte aussi les décalages de `slog` (`info+2`), sans effet gênant ;
  - le délai d'écriture (15 s) borne aussi la durée d'un handler : une réponse longue (flux, gros export) devra le
    repousser pour sa propre requête (`http.ResponseController`).
