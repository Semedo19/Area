# Recommandation — serveur d'application

## Stack choisie

Les services du serveur sont écrits en **Go**. Il arrive premier de la matrice ([matrix-backend.md](matrix-backend.md) :
79 / 90), devant Rust (75), Ruby (69) et C# (55).

L'écart avec Rust est faible : sans le feeling personnel, Go et Rust sont à 67 contre 66. Le choix repose donc sur
les critères où ils diffèrent, pas sur le total seul.

## Les deux critères qui ont décidé

- **Infra Cost** : binaire statique, image Docker de quelques Mo, et goroutines pour les hooks sans service en plus.
  En microservices, ce coût se multiplie par le nombre de services, et la compilation longue de Rust se répète pour
  chacun en CI.
- **Development Time** : cible du spike atteinte en ~15 minutes avec la seule bibliothèque standard, quand Rust a
  perdu la moitié de sa timebox à installer axum. Pour une équipe débutante, ce rythme compte.

## Compromis accepté

Go est moins strict que Rust sur la sécurité (4 contre 5) : pas de garantie à la compilation contre les accès
concurrents, et pas de framework complet pour l'authentification ni pour l'OpenAPI.

Pour y survivre :
- `govulncheck`, `go vet` et les tests avec `-race` dans la CI, à chaque contribution (SEC-DEPS) ;
- un contrat OpenAPI écrit en premier, dont le code serveur est généré (`oapi-codegen`) ;
- des bibliothèques éprouvées pour OAuth2 et OIDC (`golang.org/x/oauth2`, `go-oidc`), et la bibliothèque standard
  pour le chiffrement des jetons (SEC-CRYPTO).

## Désaccord dans l'équipe

Une partie du code avait déjà été écrite en Rust, et certains voulaient garder Rust partout. Go l'a emporté sur les
critères décisifs. Les microservices permettent de conserver cette partie en Rust : elle ne parle aux services Go
que par HTTP, via le contrat OpenAPI.
