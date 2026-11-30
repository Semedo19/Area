# Recommandation — client mobile

## Stack choisie

Le client mobile Android est écrit en **Flutter (Dart)**. Il arrive premier des deux matrices
([matrix-mobile.md](matrix-mobile.md) : 100 / 125, devant Kotlin + Compose à 88 et React Native à 81 ;
même classement avec les critères du backend, en annexe).

## Les deux critères qui ont décidé

- **Sécurité côté client** (poids 5) : deux dépendances seulement, la seule permission INTERNET et le HTTP en clair
  limité au build debug. React Native embarque ~440 paquets npm, des permissions inutilisées et du HTTP en clair
  jusque dans le release : c'est l'écart le plus lourd de la matrice.
- **Tests** : Flutter est le seul à avoir produit des tests pendant le spike, dont l'appel réseau sans serveur
  (`MockClient`) et des vérifications d'accessibilité automatiques, précieuses pour le WCAG AA exigé.

## Compromis accepté

Flutter ne partage aucun code avec le client web, et sa chaîne d'outils est lourde : SDK Flutter (2,3 Go), NDK
(2 Go) dont le téléchargement a échoué une fois, et un framework en transition (`material_ui`).

Pour y survivre :
- générer les deux clients depuis la même spécification OpenAPI, sans client HTTP écrit à la main ;
- tenir les traductions dans une source unique, convertie en ARB par un script ;
- figer les versions de Flutter et du NDK dans l'image Docker de CI, avec un cache Gradle et pub.

## Désaccord dans l'équipe

Une partie de l'équipe voulait React pour le web et React Native pour le mobile : un seul langage, et les mêmes
bibliothèques de part et d'autre. Nous avons tranché en faveur de la sécurité, le critère le plus lourd : Angular
pour le web, et Flutter pour le mobile, qui obtient le meilleur score de la matrice.
