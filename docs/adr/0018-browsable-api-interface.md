# 0018. Interface navigable de l'API : Swagger UI embarqué dans le serveur

- **Statut :** Accepté le 2026-12-09 (#175) ; complété par l'ADR 0033 (scan de Swagger UI)
- **Date :** 2026-12-08
- **Décideurs :** Lucas (proposition, #36), à valider par Orion (serveur, ADR 0015), Thiago (image Docker, #34) et
  Guillaume (client web)
- **Pourquoi un ADR :** l'ADR 0006 renvoie ce choix à #36 (« interface navigable à choisir »). C'est l'interface que
  l'évaluateur ouvre en premier pour vérifier que l'API est décrite, et elle fixe ce que le serveur embarque, ce qu'il
  télécharge à la génération et ce que le navigateur charge.
- **Relations :** cet ADR **précise l'ADR 0006** (interface navigable) et applique l'ADR 0011 (code généré jamais
  commité) et l'ADR 0015 (routes hors contrat sur le `ServeMux` de l'API).

## Contexte

- Le sujet exige que le serveur serve sa description OpenAPI **et** une interface navigable, qui couvre chaque
  endpoint appelé par les clients, réponses d'erreur comprises.
- Le contrat est `contracts/openapi.yaml` (ADR 0006, #163). Toutes les routes de l'API sont sous `/api`, et le serveur
  du client web transmet `/api/*` à l'API sur la même origine.
- La session web est un cookie `SameSite=Strict`, et toute requête du web qui modifie des données doit porter un
  en-tête `Origin` autorisé (ADR 0008).
- La démo finale peut se faire sur un réseau instable, et l'évaluateur peut demander de rejouer n'importe quel appel en
  direct.
- Le serveur est en Go, sans dépendance de rendu HTML. Le code généré n'est jamais commité (ADR 0011).

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Swagger UI, téléchargé à la génération et embarqué dans le binaire** | « Try it out » : chaque appel se rejoue depuis la page ; aucune requête vers un tiers ; marche hors ligne ; politique de sécurité stricte (`script-src 'self'`) ; version suivie par un lockfile npm que Dependabot voit | 1,8 Mo de JavaScript et 0,2 Mo de CSS tiers dans le binaire ; le premier `go generate` demande le réseau |
| Swagger UI, fichiers commités dans le dépôt | `go generate` sans réseau ; fichiers relus en PR | environ 2 Mo de fichiers minifiés dans l'historique à chaque montée de version, que personne ne relit vraiment ; aucune alerte de vulnérabilité sans lockfile |
| Module Go qui embarque Swagger UI (par exemple `swaggest/swgui`) | version dans `go.mod`, vue par Dependabot et `govulncheck` ; rien à télécharger hors des modules | on dépend d'un tiers qui reconditionne Swagger UI, avec son retard sur les versions officielles et sa propre page de démarrage |
| Swagger UI chargé depuis un CDN (jsDelivr, version figée, SRI) | rien dans le dépôt ni dans le binaire | le navigateur appelle un tiers à chaque ouverture ; la page ne marche plus sans Internet ; la politique de sécurité doit autoriser ce domaine |
| Redoc | documentation en lecture seule très lisible, un seul fichier JavaScript | pas d'appel depuis la page : chaque démonstration demande `curl` ou un client |
| Description seule (`/api/openapi.yaml`), sans interface | aucune dépendance | ne remplit pas l'exigence du sujet |

## Décision

> Le service API sert la description, `contracts/openapi.yaml` copié tel quel, sur **`GET /api/openapi.yaml`**, et
> **Swagger UI** sur **`GET /api/docs/`**. Les fichiers de Swagger UI viennent d'une **version figée, vérifiée par son
> empreinte d'intégrité npm**, et sont **embarqués dans le binaire** : la page ne charge rien depuis un autre site.

- **La version vit dans `internal/apidocs/package.json` et son `package-lock.json`**, commités. Ils ne sont jamais
  installés : ils ne servent qu'à figer la version, pour que Dependabot la voie, donne ses alertes et propose ses
  montées (écosystème npm sur ce dossier, #158). Le lockfile cite aussi `@scarf/scarf`, une dépendance de télémétrie de
  `swagger-ui-dist`, qui n'est jamais installée ni exécutée.
- `go generate ./...`, dans `server/`, lance `internal/apidocs/gen_assets.go` :
  - il lit dans le lockfile l'URL et l'empreinte SHA-512 de `swagger-ui-dist` (5.36.0), télécharge l'archive, vérifie
    son empreinte, et n'en garde que `swagger-ui-bundle.js`, `swagger-ui.css` et les fichiers de licence (Apache-2.0) ;
  - il note l'empreinte dans un fichier témoin, et ne retélécharge pas tant qu'elle ne change pas : seul le premier
    `go generate`, ou une montée de version, demande le réseau ;
  - il copie ensuite `contracts/openapi.yaml` dans `internal/apidocs/`. Si le téléchargement échoue, rien n'est copié.
- Ces fichiers ne sont jamais commités (`.gitignore`), comme le code généré (ADR 0011). `//go:embed` les intègre au
  binaire en les nommant un par un : sans `go generate`, ou après une génération incomplète, le service ne compile pas,
  exactement comme sans le code généré du contrat.
- La page `ui/index.html` et son script de démarrage `ui/init.js` sont à nous et commités. Aucun script n'est inline.
- Les réponses de `/api/docs/` portent une politique de sécurité stricte : `default-src 'none'; script-src 'self'`,
  `connect-src 'self'`, et `style-src 'self' 'unsafe-inline'`, que Swagger UI demande pour ses attributs de style.
- Ces deux routes ne sont pas des opérations du contrat : aucun client ne les appelle (ADR 0015). Elles s'enregistrent
  à la main sur le `ServeMux` de l'API, à côté des opérations générées.
- Monter Swagger UI : accepter la PR de Dependabot, ou lancer
  `npm install --package-lock-only --ignore-scripts swagger-ui-dist@<version>` dans `internal/apidocs/`, puis
  `go generate ./...`.

### Deux usages de « Try it out »

L'API refuse une écriture par cookie dont l'en-tête `Origin` n'est pas dans sa liste, et une requête qui porte à la fois
le cookie et `Authorization` (ADR 0008, contrat). La liste n'est **pas élargie** à l'origine de l'API : la page sert
de deux façons, qui gardent ces règles.

| Page ouverte par | Session | Ce qui marche |
| ---------------- | ------- | ------------- |
| l'adresse du client web, qui transmet `/api/*` (`/api/docs/` sur la même origine) | le cookie de `POST /auth/session` | tout, comme depuis le client web : l'`Origin` est celle du web |
| le port de l'API (`http://localhost:8080/api/docs/`) | un jeton de `POST /auth/token`, donné au bouton *Authorize* (bearer) | tout ce que fait le mobile ; une écriture par cookie y reçoit `403 origin_not_allowed`, puisque l'`Origin` est celle de l'API |

Piège de démo : un cookie ne dépend pas du port. Un cookie posé par `localhost:4200` part aussi vers `localhost:8080`.
Avec un jeton donné à *Authorize* sur le port de l'API, la requête porte alors les deux, et reçoit
`400 invalid_request`.
Il faut donc se déconnecter du web (`DELETE /api/auth/session`), ou utiliser une fenêtre de navigation privée.

Raisons qui ont tranché :
- **Démontrable en direct** : « Try it out » rejoue chaque appel depuis la page, avec la session du web (par
  l'adresse du web) ou celle du mobile (bearer, sur le port de l'API), sans élargir les règles de l'ADR 0008.
- **Aucun tiers au moment de la démo** : la page marche sans Internet, et la politique de sécurité n'autorise que le
  serveur lui-même.
- **Une seule source** : la description servie est le contrat, octet pour octet, et un test le vérifie.

### Preuve

Vérifié sur #36 :
- `GET /api/openapi.yaml` renvoie `contracts/openapi.yaml` à l'octet près (test `TestDescriptionIsTheContract`) ;
- `GET /api/docs/` affiche les 24 opérations du contrat, sans aucune erreur dans la console du navigateur avec la
  politique de sécurité ci-dessus ;
- un appel lancé depuis la page atteint l'API et reçoit la réponse du contrat ;
- une empreinte d'intégrité fausse arrête `go generate` (`integrity mismatch`), sans écrire aucun fichier de
  Swagger UI ;
- un second `go generate`, lancé sans réseau, réussit grâce au fichier témoin ;
- un fichier de Swagger UI manquant empêche la compilation (`pattern ui/swagger-ui-bundle.js: no matching files found`).

Options écartées, pour ce projet :
- **CDN** : il conviendrait à une documentation publique hébergée en ligne. Ici, la démo et la soutenance ne doivent
  pas dépendre d'un tiers, et la politique de sécurité resterait plus large.
- **Fichiers commités** : ils conviendraient à un dépôt qui doit se générer hors ligne. Ici, le réseau n'est demandé
  qu'une fois grâce au fichier témoin, et 2 Mo de code minifié dans l'historique à chaque version n'apporteraient
  aucune relecture réelle ni aucune alerte de vulnérabilité.
- **Module Go qui reconditionne Swagger UI** : il conviendrait si aucun outil ne voyait la version d'un fichier npm.
  Ici, le lockfile donne déjà les alertes et les montées par Dependabot, sans dépendre du rythme d'un tiers.
- **Redoc** : il conviendrait à une documentation à lire. Ici, l'évaluateur veut voir des appels rejoués.
- **Description seule** : elle ne remplit pas l'exigence du sujet.

## Conséquences

- **Positives :**
  - l'interface est disponible partout où l'API tourne, sans configuration, hors ligne compris ;
  - la description servie ne peut pas diverger du contrat ;
  - le navigateur ne charge que des fichiers du serveur.
- **Négatives :**
  - **du JavaScript tiers dans le binaire** (1,8 Mo de JavaScript, 0,2 Mo de CSS). Il est figé et vérifié ;
    `govulncheck` ne le voit pas, mais OSV-Scanner le vérifie par le lockfile (ADR 0033). Sa montée de version est
    manuelle tant que Dependabot ne suit pas l'écosystème npm de `server/internal/apidocs` (#158).
  - **le premier `go generate` demande le réseau**, pour télécharger Swagger UI, en plus des modules Go. L'image Docker
    du serveur (#34) et la CI serveur (#35) lancent `go generate ./...` avant de compiler.
  - **deux usages de « Try it out » à connaître** (cookie par l'adresse du web, bearer sur le port de l'API), et le
    piège du cookie qui suit l'utilisateur d'un port à l'autre.
  - **`style-src 'unsafe-inline'`** sur `/api/docs/` seulement : Swagger UI pose des attributs de style. Les scripts
    restent limités au serveur.
  - **l'interface est publique**, comme la description : elle ne montre rien de plus que le contrat, déjà dans le
    dépôt. Un appel depuis la page passe par les mêmes contrôles qu'un appel d'un client.
- **Neutres :**
  - la page de l'interface est en anglais, comme les messages techniques de l'API ; les textes de la description sont
    ceux du contrat ;
  - service `api` dans le compose et commande `go generate` dans son image : #34.
