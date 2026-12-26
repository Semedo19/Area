# 0011. Arborescence du monorepo, lint, format et tests par zone

- **Statut :** Accepté le 2026-12-07 (#145) ; précisé par l'ADR 0014 (migrations jouées avec le rôle `area_migrator`) et
  par l'ADR 0017 (`cmd/migrate` et goose retenus)
- **Date :** 2026-12-06
- **Décideurs :** Thiago (proposition), à valider par Orion (serveur), Guillaume (client web) et Lucas (client mobile)
- **Pourquoi un ADR :** l'arborescence fixe les chemins utilisés par les Dockerfiles, le Docker Compose, la CI, les
  générateurs et les imports. Les outils de lint et de format s'appliquent à chaque contribution : changer de formateur
  plus tard reformate tout le code, et changer de linter fait apparaître d'un coup des centaines d'avertissements.

## Contexte

- Le serveur est en Go (ADR 0001), découpé en quatre services (API, planificateur, worker, connecteurs) dans **un seul
  module Go**, avec un exécutable par service (ADR 0005). Toutes les migrations sont au même endroit, et elles passent
  par un compte dédié, chaque service n'ayant qu'un rôle limité (ADR 0005). Ce compte est le rôle `area_migrator`, et
  non un administrateur (ADR 0014).
- Le client web est en Angular (ADR 0003), le client mobile en Flutter, donc en Dart (ADR 0004).
- Le contrat OpenAPI est écrit en premier. Le serveur en est généré par `oapi-codegen`, les clients par
  `openapi-generator`, et le code généré n'est jamais modifié à la main (ADR 0006). Il y a deux contrats : le contrat
  public, lu par le serveur et les deux clients, et le contrat interne des connecteurs, lu par le serveur seul
  (ADR 0005). L'ADR 0006 laisse à celui-ci l'emplacement des contrats et le choix de versionner ou non le code généré.
- Le sujet impose que tout le produit se construise et se lance avec Docker Compose, sans fixer l'emplacement des
  fichiers. Il impose aussi lint, tests et build sur chaque contribution, avec un échec visible sur la PR (M2).
- L'ADR 0001 impose `go vet`, `govulncheck` et les tests avec `-race` en CI. L'ADR 0003 prévoit d'ajouter ESLint au
  client web. La sécurité pèse le plus dans nos matrices, et SEC-DEPS demande de surveiller chaque dépendance.
- Les chemins `spikes/`, `decision/`, `planning/` et `docs/adr/` sont imposés par le bootstrap.
- Équipe de 4, débutante en Go, en Angular et en Dart. Les membres travaillent sous Windows, macOS et Linux.

## Options envisagées

### Docker Compose et Dockerfiles

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`compose.yaml` à la racine**, `deploy/` pour le reste | `docker compose up` marche depuis la racine, comme l'évaluateur le tapera ; chemins simples vers chaque zone | un fichier de plus à la racine |
| `compose.yaml` dans `deploy/` | tout le déploiement au même endroit | `docker compose -f deploy/compose.yaml up` ; un `docker compose up` à la racine échoue ; chemins en `../` dans les builds |
| **Un Dockerfile par zone** | chaque zone construit son image sans toucher aux autres ; convention la plus courante | une zone qui lit le contrat doit recevoir `contracts/` en plus de son dossier |
| Tous les Dockerfiles dans `deploy/` | un seul dossier à relire | chaque zone dépend d'un dossier commun pour sa propre image, d'où des conflits entre sessions |

### Emplacement des contrats

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Contrat public dans `contracts/` à la racine** | frontière commune, rangée hors de toute zone ; les trois zones y accèdent de la même façon | les builds Docker doivent recevoir `contracts/` en plus de leur dossier |
| Contrat public dans `server/` | rangé à côté de son implémentation | les clients vont lire un fichier dans la zone du serveur, alors qu'ils le consomment avant que le serveur existe |
| Contrat interne dans `contracts/`, avec le public | un seul dossier de contrats | les clients voient un fichier qui ne les concerne pas |
| **Contrat interne dans `server/contracts/`** | rangé là où il sert ; `contracts/` ne contient que ce que les clients consomment | deux emplacements à vérifier ; risque de le modifier sans PR dédiée |

### Migrations

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`server/migrations/`** | incluses dans le binaire par `//go:embed` : ni copie dans l'image ni volume, et jamais de binaire avec les mauvaises migrations | aucun, sauf à vouloir les jouer sans Go |
| Dossier neutre (`deploy/` ou `db/` à la racine) | montre que la base est partagée par les quatre services | `//go:embed` ne lit pas au-dessus du module : copie ou volume, avec un risque de décalage entre code et schéma |

### Code généré depuis les contrats

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Commité, et la CI vérifie qu'il est à jour | `go build` et `ng build` marchent juste après un clone ; le relecteur voit l'effet d'un changement de contrat | gros diffs sur les PR de contrat ; une étape de CI de plus pour détecter un oubli de régénération |
| **Non commité, généré automatiquement avant chaque build** | le dépôt ne contient que du code écrit par l'équipe ; le code généré ne peut pas être en retard sur le contrat | l'éditeur signale des erreurs tant qu'on n'a pas généré ; Flutter n'a pas de point d'accroche avant le build |
| Mixte : Go commité, clients générés (le choix du spike `spikes/openapi/`) | `go build` direct, clients légers | deux règles à retenir pour une même question |
| **Dans un dossier `generated/` par zone** | même nom partout ; séparé du code écrit à la main, donc régénérable sans risque | côté Go, les types portent le nom du paquet (`publicapi.Workflow`) |
| À côté du code qui l'utilise (`api.gen.go`) | types sans préfixe côté Go | fichiers générés et écrits à la main mélangés ; un nom différent par zone |

### Organisation de `server/internal/`

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Par couche (`handlers/`, `services/`, `repositories/`, `models/`) | familier pour qui vient d'un framework MVC | une fonctionnalité touche tous les dossiers ; cycles d'imports fréquents, que Go refuse de compiler |
| **Par service et par domaine** | une fonctionnalité reste dans son paquet ; la structure reflète l'ADR 0005 ; style recommandé en Go | il faut décider où va le code partagé, avec le risque d'un paquet fourre-tout |
| Rien de fixé, chaque tâche crée ses paquets | rien n'est figé avant d'avoir du code | quatre débutants, quatre styles : une structure incohérente, coûteuse à reprendre |

### Lint du serveur Go

| Option | Pour | Contre |
| ------ | ---- | ------ |
| `go vet` seul | officiel, rien à installer | ne voit ni les erreurs ignorées, ni les failles de sécurité, ni les ressources non fermées |
| `go vet` et `staticcheck` | code mort et bugs subtils, sans configuration | toujours rien sur les erreurs ignorées ni sur la sécurité |
| **`golangci-lint`** | un seul outil pour les deux précédents et des linters ciblés : erreurs ignorées (`errcheck`), sécurité (`gosec`), corps HTTP et résultats SQL non fermés | un fichier de configuration à tenir ; des faux positifs ; ses auteurs déconseillent `go install` |

### Format du client web

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Prettier** | formate le TypeScript, les templates HTML Angular et le SCSS ; presque rien à régler, donc aucun débat de style | style imposé ; certains templates mis en forme de façon peu lisible ; une montée de version peut reformater beaucoup de lignes |
| ESLint avec `@stylistic` | un seul outil pour le lint et le format ; configuration en quelques lignes | ne formate ni les templates HTML ni le SCSS ; signale les longues lignes sans les couper |
| `.editorconfig` seul | aucun outil | ne règle que l'indentation et les fins de ligne : les PR se remplissent de changements de forme |

### Lint des contrats

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Redocly CLI** | déjà utilisé dans le spike de l'ADR 0006 ; règles `recommended` sans configuration ; règles maison ; assemble un contrat découpé en plusieurs fichiers | outil Node ; une partie de sa documentation décrit l'offre payante |
| Spectral | le plus configurable ; un jeu de règles OWASP pour la sécurité des API | jamais testé par l'équipe ; règles OWASP bavardes, à trier et à justifier ; pas d'assemblage multi-fichiers |
| Aucun lint | rien à installer | un contrat invalide n'est détecté que quand un générateur échoue ; rien ne signale un endpoint sans réponse d'erreur |

## Décision

> Le dépôt suit l'arborescence ci-dessous : `compose.yaml` à la racine, un Dockerfile par zone, le contrat public dans
> `contracts/` et le contrat interne dans `server/contracts/`, les migrations dans `server/migrations/`. Le code
> généré depuis les contrats **n'est pas commité** : il est généré automatiquement avant chaque build, dans un dossier
> `generated/` de chaque zone. Le serveur est vérifié par **`golangci-lint`**, le client web par **`angular-eslint`** et formaté par
> **Prettier**, le client mobile par les outils officiels de Dart et Flutter, et les contrats par **Redocly CLI**.

### Arborescence

```
compose.yaml                lance tout le produit (docker compose up)
redocly.yaml                règles du lint des deux contrats
.editorconfig               indentation par type de fichier
.gitattributes              fins de ligne LF pour tous les fichiers texte
contracts/
  openapi.yaml              contrat public, partagé par le serveur et les clients (ADR 0006)
server/                     un seul module Go (go.mod)
  Dockerfile
  .golangci.yml
  contracts/connectors.yaml contrat interne des connecteurs, lu par le serveur seul (ADR 0005)
  cmd/api/                  un exécutable par service (ADR 0005)
  cmd/scheduler/
  cmd/worker/
  cmd/connectors/
  internal/                 code privé du module, organisé par service et par domaine
  internal/generated/       code généré, non commité
  migrations/               toutes les migrations SQL (ADR 0005)
web/                        projet Angular CLI
  Dockerfile
  src/generated/api/        client généré, non commité
mobile/                     projet Flutter
  Dockerfile
  generated/area_api/       client généré, paquet Dart, non commité
  tool/generate.sh
deploy/                     ce que le compose utilise sans être du code : init de PostgreSQL, puis déploiement continu
docs/  spikes/  decision/  planning/  .github/
```

Règles :
- **Docker** : chaque zone qui lit le contrat public reçoit `contracts/` comme contexte de build supplémentaire
  (`additional_contexts` dans `compose.yaml`), sans quoi son Dockerfile ne voit que son propre dossier. Le script
  d'init de PostgreSQL, qui crée un rôle par service (ADR 0005, #28), va dans `deploy/` ;
- **contrats** : les dossiers s'appellent `contracts/`, et non `api/`, pour ne pas confondre une description d'API
  avec le code du service API (`server/cmd/api/`). Le contrat interne suit les mêmes règles que le public, bien qu'il
  soit rangé dans le serveur : PR dédiée avant le code, lint, relecture. Le serveur sert le contrat public tel
  qu'`oapi-codegen` l'inclut dans le code généré (option `embedded-spec`) ;
- **migrations** : incluses dans le binaire par `//go:embed`. Aucun service ne pouvant modifier le schéma avec son
  rôle limité, un exécutable dédié, `cmd/migrate`, les joue avec le rôle `area_migrator` avant les autres services.
  L'ADR 0017 a retenu cette piste, avec goose comme outil de migration, et l'ADR 0014 a créé le rôle
  `area_migrator` ;
- **`server/internal/`** : un paquet par service (`api`, `scheduler`, `worker`, `connectors`, avec un sous-paquet par
  service tiers), et un paquet par domaine pour le code partagé par plusieurs services (par exemple `config`, `store`,
  `workflow`). Pas de paquet `utils` ni `common` : chaque paquet porte le nom d'un domaine. Les paquets sont créés par
  les tâches qui en ont besoin, à commencer par le squelette du serveur (#33). Chaque `cmd/<service>/main.go` ne fait
  qu'assembler : lire la configuration, ouvrir la base, lancer son paquet.

### Code généré

| Zone | Emplacement | Contrat | Déclenchement |
| ---- | ----------- | ------- | ------------- |
| Serveur | `server/internal/generated/publicapi/` | `contracts/openapi.yaml` | `go generate ./...` : `oapi-codegen` est déclaré comme outil dans `server/go.mod` (`go get -tool`), sans installation ; lancé par le Dockerfile et la CI |
| Serveur | `server/internal/generated/connectorsapi/` | `server/contracts/connectors.yaml` | idem |
| Web | `web/src/generated/api/` | `contracts/openapi.yaml` | `openapi-generator` 7.28.0 par Docker (ADR 0006), dans les scripts `prestart` et `prebuild` de `package.json` : `npm start` et `npm run build` génèrent seuls |
| Mobile | `mobile/generated/area_api/` | `contracts/openapi.yaml` | `openapi-generator` 7.28.0 par Docker, lancé à la main par `mobile/tool/generate.sh`, et par le Dockerfile et la CI |

- Le web et le mobile diffèrent parce que les générateurs diffèrent. Le client TypeScript est un ensemble de fichiers
  compilés avec l'application : il va dans `src/`, comme tout le code Angular, et un alias `@api` dans
  `tsconfig.json` évite les longs chemins relatifs. Le client Dart est un paquet complet, avec son `pubspec.yaml` :
  l'application en dépend par un chemin local, et il se range à côté de `lib/`, pas dedans.
- Le `.gitignore` liste les quatre dossiers explicitement, plutôt qu'une règle `generated/` qui ignorerait un jour un
  dossier légitime.
- Le code généré est exclu du lint et du format : `golangci-lint` ignore seul les fichiers marqués « Code generated »,
  le web l'exclut de Prettier et d'ESLint, le mobile de `analysis_options.yaml`.

### Outils par zone

| Zone | Format | Lint | Tests |
| ---- | ------ | ---- | ----- |
| Serveur | `golangci-lint fmt` (`gofmt`, `goimports`) | `golangci-lint run` | `go test -race ./...` |
| Web | Prettier, version exacte figée | `ng lint` (`angular-eslint`) | `ng test` (lanceur par défaut de la CLI, Vitest) |
| Mobile | `dart format` | `flutter analyze` (`flutter_lints`) | `flutter test` |
| Contrats | — | `redocly lint`, version figée, sur les deux contrats | test de conformité côté serveur (ADR 0006) |

Réglages :
- `golangci-lint` v2, version figée en CI. Linters : le jeu `standard` (`errcheck`, `govet`, `ineffassign`,
  `staticcheck`, `unused`), plus `gosec`, `bodyclose`, `noctx`, `sqlclosecheck`, `rowserrcheck` et `nolintlint`.
  Toute exception `//nolint` nomme le linter visé et donne sa raison, ce que `nolintlint` vérifie ;
- `angular-eslint` avec ses règles recommandées pour le TypeScript, les templates **et l'accessibilité des
  templates** (image sans `alt`, champ sans libellé, clic sans équivalent clavier, attribut ARIA invalide). Aucune
  règle de style n'est activée dans ESLint, pour ne pas contredire Prettier ;
- Redocly avec le jeu `recommended`, plus une règle maison qui exige `additionalProperties: false` sur les objets de
  réponse (ADR 0006). Mis à jour avec le contrat v0 (#163, #165) : jeu `recommended-strict`, où chaque règle est une
  erreur, et `--lint-config=error`, qui fait aussi échouer une faute dans `redocly.yaml`. Sinon, un endpoint sans
  réponse d'erreur, ou une règle désactivée par une faute de frappe, passait la CI. `redocly.yaml`, à la racine, déclare les deux contrats : une seule commande les vérifie ;
- `govulncheck` reste une étape séparée : il ne vérifie pas le code mais les dépendances (SEC-DEPS).

Raisons qui ont tranché :
- **Une défense sans surprise** : `docker compose up` depuis la racine lance tout le produit.
- **Des zones autonomes** : chaque zone a son Dockerfile et son code généré, et une fonctionnalité du serveur reste
  dans son paquet. Les PR restent petites et dans leur zone.
- **Sécurité** : `errcheck` et `gosec` attrapent les erreurs les plus probables d'une équipe débutante en Go (erreur
  ignorée sur un `Commit`, SQL concaténé, requête vers une URL variable), et les règles d'accessibilité
  d'`angular-eslint` préparent l'audit WCAG AA.
- **Un code généré jamais en retard** : il est régénéré à chaque build, sans vérification à ajouter en CI.
- **Des outils déjà vus** : Redocly et `oapi-codegen` ont tourné dans le spike de l'ADR 0006.

Options écartées, pour ce projet :
- **`compose.yaml` dans `deploy/`** : un évaluateur qui tape `docker compose up` à la racine obtiendrait une erreur.
- **Dockerfiles dans `deploy/`** : chaque zone dépendrait d'un dossier commun, déjà à fort risque de conflit.
- **Contrat public dans `server/`** : il appartient aux trois zones, et les clients le lisent avant que le serveur
  existe. Le contrat interne, lui, ne sert qu'au serveur : il y reste.
- **Migrations dans un dossier neutre** : les quatre services sont déjà dans `server/`, et `//go:embed` exige que les
  migrations y soient.
- **Code généré commité** : son principal atout, compiler sans installer de générateur, tombe dès que la génération
  est automatique. Il ne reste alors que de gros diffs sur les PR de contrat.
- **Code généré mixte**, ou **à côté du code écrit à la main** : deux règles pour la même question, ou des fichiers
  générés mélangés à notre code.
- **`internal/` par couche** : chaque fonctionnalité toucherait tous les dossiers, avec des cycles d'imports.
  **Rien de fixé** : une structure incohérente au bout de quelques semaines.
- **`go vet` seul, ou avec `staticcheck`** : aucun des deux ne voit les erreurs ignorées ni les failles de sécurité.
- **ESLint `@stylistic`** : aussi rapide à configurer que Prettier, mais une grande partie du client web, les
  templates HTML et le SCSS, resterait sans format.
- **Spectral** : son jeu de règles OWASP est un vrai atout, mais il faudrait prendre en main un outil de plus et
  trier ses règles. Nous pouvons le lancer ponctuellement en audit, sans l'imposer à chaque PR.

### Preuve

Pas de PoC dédié : la décision ne lève pas d'incertitude technique. Le lint Redocly et la génération par
`oapi-codegen` et `openapi-generator` ont tourné dans le spike de l'ADR 0006 (`spikes/openapi/`). Chaque commande du
tableau ci-dessus doit tourner sans erreur dès que sa zone existe : celles du serveur sur le squelette du monorepo
(#27), celles du web, du mobile et des contrats sur leurs propres squelettes (#53, #62) et sur le premier contrat (#32).

## Conséquences

- **Positives :**
  - `docker compose up` depuis la racine lance tout le produit ;
  - le dépôt ne contient que du code écrit par l'équipe, et le code généré correspond toujours au contrat ;
  - chaque zone construit son image et génère son client sans toucher aux autres ;
  - les erreurs ignorées, les ressources non fermées et les failles évidentes sont signalées dès la PR ;
  - aucun débat de style en revue : les formateurs décident ;
  - les problèmes d'accessibilité des templates sont signalés avant l'audit.
- **Négatives :**
  - **après un clone, l'éditeur signale des erreurs** (types générés inconnus) tant qu'on n'a pas généré, et côté
    mobile, **`flutter pub get` échoue** tant que le paquet `area_api` n'existe pas. Le README donne la commande de
    génération de chaque zone comme première étape.
  - **génération manuelle côté mobile**, faute de point d'accroche avant le build dans Flutter. Un oubli donne un
    client en retard sur le contrat en local, pas en CI.
  - **Docker requis pour générer les clients** web et mobile, en plus de Node et de Flutter.
  - **builds Docker moins simples** : chaque zone qui lit le contrat public doit recevoir `contracts/` par
    `additional_contexts`. Un oubli donne une erreur « fichier introuvable » au build.
  - **deux emplacements de contrats** : le contrat interne, rangé dans le serveur, peut être modifié plus légèrement
    que le public. La règle de PR dédiée s'applique aux deux, et `redocly.yaml` les déclare tous les deux.
  - **`golangci-lint` à installer à part**, en binaire ou par Docker, et des **faux positifs**, surtout avec `gosec`.
    Chaque exception est justifiée par écrit, ce qui doit rester défendable en soutenance.
  - **style imposé par Prettier**, avec des templates HTML parfois peu lisibles, et des montées de version qui
    reformatent. Nous figeons sa version exacte et ne la montons que dans une PR dédiée.
  - **`go test -race` demande un compilateur C sous Windows** (cgo). Sans lui, on lance `go test ./...` en local, et
    la CI sous Linux garde `-race`.
- **Neutres :**
  - l'organisation de `server/internal/` n'est fixée que dans son principe ; les paquets naissent avec les tâches,
    à commencer par #33 ;
  - chaque membre active le formatage à l'enregistrement dans son éditeur, sinon la CI échoue pour un simple
    espace. `HOWTOCONTRIBUTE.md` le documente ;
  - `.gitattributes` force les fins de ligne LF : sans lui, `core.autocrlf` sous Windows ferait échouer Prettier et
    `gofmt` sur des fichiers que personne n'a modifiés ;
  - pas de lint des Dockerfiles ni des fichiers Markdown pour l'instant ;
  - Spectral et son jeu de règles OWASP restent une piste d'audit ponctuel avant M3.
