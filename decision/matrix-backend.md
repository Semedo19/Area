# Matrice de décision pondérée — backend

Options : les quatre technos des spikes backend, **C# / ASP.NET Core**, **Go**, **Ruby**, **Rust / axum**.
Preuves disponibles : `spikes/*/SPIKE.md` et `spikes/DISTANCE.md`.

## Procédure

1. **Critères et poids figés avant toute notation** (ce fichier).
2. **Chaque membre note la techno de son propre spike**, seul, sur les cinq critères.
3. **Mise en commun** dans le tableau ci-dessous.
4. **Conclusion** dans `decision/recommendation-backend.md` (250 à 300 mots).

**Écart à la procédure du sujet** : le sujet demande que chaque membre note **toutes** les options, puis qu'on
compare les matrices pour trouver les écarts de plus de 2 points. Ici, chaque techno n'a été notée que par la
personne qui l'a testée. C'est plus rapide, mais chaque note est une auto-évaluation, et on ne peut pas repérer
les critères sur lesquels deux membres ne jugent pas la même chose.

## Sens de l'échelle

- **Poids** : plus il est haut, plus le critère compte.
- **Note** de 1 à 5 : **5 = meilleur**, pour tous les critères. Pour Infra Cost, une note haute veut donc dire
  un coût **faible**.
- **Total** = somme des notes × poids. **Le total le plus haut gagne.**

| Note | Signification |
| ---- | ------------- |
| 5 | Excellent : fourni par la techno ou son framework principal, éprouvé. |
| 4 | Bon : bibliothèque mature et répandue, peu d'effort. |
| 3 | Correct : possible, avec un effort réel. |
| 2 | Faible : possible, mais coûteux ou fragile. |
| 1 | Mauvais : bloquant, ou tout est à construire. |

**Règle de preuve** : une note s'appuie sur le spike quand il mesure le critère (indiquer « spike »), sinon sur
la documentation ou l'écosystème (indiquer « doc »). On note la **techno**, pas seulement le code du spike :
par exemple, Ruby a été testé en socket brut, mais Rails et Sinatra existent.

## Critères

| # | Critère | Poids | Ce qu'on regarde |
| - | ------- | ----- | ---------------- |
| C1 | Infra Cost | 3 | Ressources nécessaires pour faire tourner le serveur et ses hooks : mémoire, taille de l'image Docker, services en plus (file de tâches, cache). |
| C2 | Development Time | 3 | Vitesse pour livrer le socle : temps mesuré dans le spike, bibliothèques disponibles pour OAuth2, OIDC, PostgreSQL et OpenAPI. |
| C3 | System Security | 5 | Sécurité mémoire et typage, bibliothèques d'authentification maintenues, audit des dépendances (SEC-DEPS), chiffrement (SEC-CRYPTO). |
| C4 | Simuler les flux de bout en bout et écrire des tests | 4 | Tests unitaires et HTTP, test de contrat OpenAPI, possibilité de rejouer un workflow complet en test. |
| C5 | Feeling personnel | 3 | Ressenti de chacun sur la techno : envie de l'utiliser, confiance pour la défendre en soutenance. |

**Total maximal** : 5 × (3 + 3 + 5 + 4 + 3) = **90**.

**Limite connue de C5** : chaque membre n'a fait qu'un seul spike. Le feeling personnel risque donc de favoriser
la techno de chacun. Pour le limiter, chacun note C5 après avoir lu les quatre `SPIKE.md` et `DISTANCE.md`, et
justifie sa note en une ligne. À la mise en commun, un écart sur C5 se lit d'abord comme ce biais.

## Résultats

Chaque colonne a été remplie par la personne qui a fait le spike de cette techno.

| Critère | Poids | C# note | C# total | Go note | Go total | Ruby note | Ruby total | Rust note | Rust total |
| ------- | ----- | ------- | -------- | ------- | -------- | --------- | ---------- | --------- | ---------- |
| C1 Infra Cost | 3 | 2 | 6 | 5 | 15 | 3 | 9 | 4 | 12 |
| C2 Development Time | 3 | 4 | 12 | 4 | 12 | 4 | 12 | 3 | 9 |
| C3 System Security | 5 | 3 | 15 | 4 | 20 | 4 | 20 | 5 | 25 |
| C4 Flux de bout en bout et tests | 4 | 4 | 16 | 5 | 20 | 5 | 20 | 5 | 20 |
| C5 Feeling personnel | 3 | 2 | 6 | 4 | 12 | 3 | 9 | 3 | 9 |
| **Total (sur 90)** | | | **55** | | **79** | | **69** | | **75** |


## Justification des notes

Chaque note s'appuie sur le `SPIKE.md` de la techno (« spike ») ou sur sa documentation et son écosystème
(« doc »). Les justifications de C#, Ruby et Rust sont rédigées à partir des comptes rendus : **à valider par
l'auteur de chaque note**.

### C# / ASP.NET Core — 55 / 90

- **Infra Cost, 2** (doc) : le runtime .NET demande plus de mémoire au démarrage qu'un binaire natif, et une image
  Docker ASP.NET pèse de l'ordre de 200 Mo. En microservices, ce coût se multiplie par le nombre de services.
- **Development Time, 4** (spike) : cible atteinte en ~10 minutes, le plus rapide des quatre. `dotnet new web`
  génère un serveur prêt à lancer, et le framework fournit OIDC, OAuth2 et OpenAPI. Pas 5, parce que la
  configuration en plusieurs couches a coûté l'essentiel du spike (`ASPNETCORE_URLS` prioritaire sur
  `ASPNETCORE_HTTP_PORTS`).
- **System Security, 3** (spike + doc) : langage typé et sûr en mémoire, bibliothèques d'authentification mûres et
  audit des dépendances fourni (`dotnet list package --vulnerable`). Mais la configuration en couches peut écraser un
  réglage sans prévenir : le port est resté sur 5099 malgré la variable d'environnement, et un réglage de sécurité
  pourrait être ignoré de la même façon.
- **Flux de bout en bout et tests, 4** (doc) : xUnit et `WebApplicationFactory` lancent l'API en mémoire pour la
  tester de bout en bout. Pas 5, parce que le style « script » de `Program.cs` utilisé dans le spike devra être
  restructuré pour isoler la logique à tester.
- **Feeling personnel, 2** (spike) : le code obtenu reste très « Python-like » (script dans `Program.cs`, objet
  anonyme renvoyé à la volée), loin des conventions C# attendues, et la logique de configuration a été déroutante.

### Go — 79 / 90

- **Infra Cost, 5** (spike + doc) : un binaire statique, une image Docker de quelques Mo, peu de mémoire, et aucun
  service en plus pour les tâches de fond (goroutines).
- **Development Time, 4** (spike) : cible atteinte en ~15 minutes, perdues surtout à l'installation. Langage simple,
  mais l'OpenAPI passe par un outil externe et il y a plus de code à écrire à la main qu'avec un framework complet.
- **System Security, 4** (doc) : langage sûr en mémoire et typé, audit des dépendances fourni (`govulncheck`). Moins
  de briques d'authentification intégrées qu'un framework complet.
- **Flux de bout en bout et tests, 5** (doc) : `testing` et `net/http/httptest` dans la bibliothèque standard, sans
  dépendance.
- **Feeling personnel, 4** (spike) : langage simple, bibliothèque standard suffisante pour un serveur HTTP, `gofmt`
  et `go vet` fournis. Le seul moment pénible a été l'installation et le `PATH`, pas le code.

### Ruby — 69 / 90

- **Infra Cost, 3** (spike + doc) : le spike n'a aucune dépendance (module `socket` de la bibliothèque standard),
  mais Ruby est interprété et consomme plus de mémoire par processus qu'un binaire natif. Les tâches de fond
  demandent en général un service en plus (Sidekiq et Redis).
- **Development Time, 4** (spike) : cible atteinte en ~20 minutes grâce à un tutoriel bien écrit, et le découpage en
  classes (`HttpServer`, `Router`, `HttpResponse`) est venu naturellement. Le temps perdu vient du protocole HTTP
  écrit à la main, que Sinatra ou Rails éviteraient.
- **System Security, 4** (doc) : langage sûr en mémoire, `bundler-audit` pour les dépendances, et des frameworks aux
  protections par défaut (échappement, CSRF). Pas 5 à cause du typage dynamique, qui laisse passer des erreurs
  jusqu'à l'exécution.
- **Flux de bout en bout et tests, 5** (spike + doc) : RSpec, Minitest et rack-test sont des références, et le test
  fait partie de la culture Ruby. Le découpage du spike en classes séparées se teste facilement.
- **Feeling personnel, 3** (spike) : langage agréable et lisible, mais une bonne partie du temps est passée sur des
  détails réseau (`\r\n`, `Content-Length`, statuts) plutôt que sur le langage lui-même.

### Rust / axum — 75 / 90

- **Infra Cost, 4** (doc) : binaire natif, très peu de mémoire, image Docker légère. Pas 5, parce que la compilation
  est longue et coûtera du temps de CI pour chaque service.
- **Development Time, 3** (spike) : cible atteinte dans la timebox, mais ~15 minutes sur 30 perdues à installer axum.
  Le borrow checker et la compilation lente ralentissent une équipe qui découvre le langage.
- **System Security, 5** (doc) : sécurité mémoire garantie à la compilation, typage strict, `cargo audit`. Les
  corrections faites après la timebox (erreurs remontées avec `Result` au lieu de `.unwrap()`) montrent que le
  langage pousse à traiter chaque cas d'erreur.
- **Flux de bout en bout et tests, 5** (doc) : `cargo test` intégré, et un routeur axum se teste sans lancer de vrai
  serveur (`tower::ServiceExt::oneshot`).
- **Feeling personnel, 3** (spike) : très peu d'expérience préalable en Rust, et une documentation d'installation
  mal comprise au départ, mais la cible a été atteinte à temps.
