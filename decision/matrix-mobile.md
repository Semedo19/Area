# Matrice de décision pondérée — client mobile (critères du front)

Options : **React Native (TypeScript, Expo)**, **Flutter (Dart)**, **Kotlin + Jetpack Compose**. Preuves :
`spikes/react-native/SPIKE.md`, `spikes/flutter/SPIKE.md`, `spikes/kotlin-compose/SPIKE.md`.

Cette version reprend les **7 critères et les poids de la matrice web**, pour que les deux clients soient choisis
sur la même base. La première version, avec les critères du backend, est conservée en annexe, en fin de
document.

## Sens de l'échelle

- **Poids** : plus il est haut, plus le critère compte.
- **Note** de 1 à 5 : **5 = meilleur**.
- **Total** = somme des notes × poids. **Le total le plus haut gagne.**

## Critères

| # | Critère | Poids | Ce qu'on regarde pour le mobile |
| - | ------- | ----- | ------------------------------- |
| C1 | Sécurité côté client | 5 | Dépendances à surveiller et outils d'audit, permissions demandées par défaut, HTTP en clair limité au debug, échappement des données affichées. |
| C2 | Builder de workflows | 5 | Le builder est **web uniquement** (sujet). Pour le mobile, on évalue son équivalent : les écrans de **suivi des workflows** (liste, activation / désactivation, historique d'exécution). |
| C3 | Accessibilité WCAG AA | 3 | Propriétés d'accessibilité, vérifications automatiques, outils d'audit. |
| C4 | Internationalisation | 3 | Outil officiel ou non, détection des traductions manquantes, bascule de langue dans l'app. |
| C5 | Contrat OpenAPI | 3 | Maturité du générateur de client, intégration au build, partage possible avec le client web. |
| C6 | Tests | 3 | Tests de l'appel réseau sans serveur, tests d'écran, outils fournis. |
| C7 | Prise en main | 3 | Temps pour atteindre le critère 1 du spike, difficulté du langage, état de la documentation. |

**Total maximal** : 5 × (5 + 5 + 3 + 3 + 3 + 3 + 3) = **125**.

## Résultats

| Critère | Poids | React Native note | React Native total | Flutter note | Flutter total | Kotlin note | Kotlin total |
| ------- | ----- | ----------------- | ------------------ | ------------ | ------------- | ----------- | ------------ |
| C1 Sécurité côté client | 5 | 2 | 10 | 4 | 20 | 4 | 20 |
| C2 Builder de workflows (suivi sur mobile) | 5 | 4 | 20 | 4 | 20 | 4 | 20 |
| C3 Accessibilité WCAG AA | 3 | 3 | 9 | 5 | 15 | 4 | 12 |
| C4 Internationalisation | 3 | 3 | 9 | 4 | 12 | 4 | 12 |
| C5 Contrat OpenAPI | 3 | 4 | 12 | 3 | 9 | 4 | 12 |
| C6 Tests | 3 | 3 | 9 | 5 | 15 | 3 | 9 |
| C7 Prise en main | 3 | 4 | 12 | 3 | 9 | 1 | 3 |
| **Total (sur 125)** | | | **81** | | **100** | | **88** |

## Justification des notes

### React Native — 81 / 125

- **C1 Sécurité, 2** (spike) : ~440 paquets npm à surveiller, des permissions inutilisées demandées par défaut
  (`SYSTEM_ALERT_WINDOW`, stockage, vibration), et le HTTP en clair autorisé via `expo-build-properties` s'applique
  aussi au build release. `npm audit` existe (3 vulnérabilités modérées, dans un outil de build).
- **C2 Suivi des workflows, 4** (doc) : `FlatList`, interrupteurs et navigation disponibles, écosystème React très
  large. Pas 5, faute de composants Material complets fournis d'office. Non mesuré dans le spike.
- **C3 Accessibilité, 3** (doc) : propriétés intégrées (`accessibilityRole`, `accessibilityLiveRegion`…), mais aucune
  vérification automatique fournie par le framework : il faut ajouter `eslint-plugin-react-native-a11y` et tester à
  la main.
- **C4 Internationalisation, 3** (doc) : i18next et `expo-localization` fonctionnent bien, mais rien n'est officiel et
  une traduction manquante ne se voit qu'à l'écran.
- **C5 Contrat OpenAPI, 4** (doc) : `openapi-typescript` + `openapi-fetch` sont mûrs, et les types TypeScript générés
  peuvent être partagés avec le client web, quel que soit son framework.
- **C6 Tests, 3** (doc) : `@testing-library/react-native` permet de tester l'écran, mais rien n'est fourni par le
  framework et aucun test n'a été écrit pendant le spike.
- **C7 Prise en main, 4** (spike) : critère 1 atteint en ~15 minutes, mais avec une expérience préalable de React
  Native : ce temps ne mesure pas ce que vivrait un débutant. La mise en forme (`StyleSheet`) a été le principal
  frein.

### Flutter — 100 / 125

- **C1 Sécurité, 4** (spike) : deux dépendances seulement (`http`, `material_ui`), seule la permission INTERNET, HTTP
  en clair limité au debug. Pas 5, faute d'audit de vulnérabilités intégré (OSV-Scanner à ajouter).
- **C2 Suivi des workflows, 4** (doc) : `ListView`, interrupteurs et composants Material fournis. Pas 5, parce que
  `material_ui` vient de sortir du SDK et que sa documentation est en transition. Non mesuré dans le spike.
- **C3 Accessibilité, 5** (spike) : seul framework avec des vérifications d'accessibilité automatiques dans les tests
  (`meetsGuideline` : zones tactiles, libellés, contraste), et l'écran du PoC les passe.
- **C4 Internationalisation, 4** (doc + constaté) : outil officiel (`gen-l10n`), une clé manquante est une erreur de
  compilation. Pas 5, parce que le fichier généré en Flutter 3.50 utilise encore des classes dépréciées.
- **C5 Contrat OpenAPI, 3** (doc) : générateurs `dart` et `dart-dio`, moins utilisés que leurs équivalents TypeScript
  ou Kotlin, et aucun partage possible avec le client web.
- **C6 Tests, 5** (spike) : 4 tests passent, dont l'appel réseau testé sans serveur avec `MockClient` (status reçu,
  serveur injoignable, erreur HTTP).
- **C7 Prise en main, 3** (spike) : critère 1 atteint en 30 minutes pile, en découvrant Dart. Les `Future` et
  `async` / `await` ont été le principal frein, et beaucoup de tutoriels sont obsolètes depuis le passage à
  `material_ui`.

### Kotlin + Jetpack Compose — 88 / 125

- **C1 Sécurité, 4** (spike + doc) : très peu de dépendances (AndroidX et Compose, maintenus par Google), seule la
  permission INTERNET, HTTP en clair limité au debug, Lint signale les dépendances dépassées. Pas 5, faute d'audit
  de vulnérabilités intégré.
- **C2 Suivi des workflows, 4** (doc) : `LazyColumn`, `Switch` et composants Material 3 fournis. Non mesuré dans le
  spike.
- **C3 Accessibilité, 4** (doc) : modificateur `semantics`, règles d'accessibilité dans Lint, Accessibility Test
  Framework activable dans les tests UI. Pas 5, faute de l'avoir vu tourner dans le spike.
- **C4 Internationalisation, 4** (constaté) : système natif d'Android, et Lint bloque le build quand une chaîne n'est
  pas traduite. Pas 5, parce que la bascule dans l'app impose une `AppCompatActivity` et un thème AppCompat.
- **C5 Contrat OpenAPI, 4** (doc) : générateur `kotlin` d'`openapi-generator` mûr, intégré au build par un plugin
  Gradle. Aucun partage possible avec le client web.
- **C6 Tests, 3** (doc) : outils de test UI Compose disponibles, mais aucun test écrit pendant le spike.
- **C7 Prise en main, 1** (spike) : critère 1 non atteint. En 10 minutes, seulement une page d'accueil, sans savoir
  par où commencer pour l'appel au serveur.

## Lecture

- **Flutter arrive en tête (100)**, porté par l'accessibilité et les tests, les deux seuls critères où un spike a
  apporté une preuve directe.
- **Kotlin (88)** est solide sur tous les critères techniques, mais sa prise en main (1) reflète un spike qui n'a
  pas abouti.
- **React Native (81)** est pénalisé par la sécurité, le critère le plus lourd. Son atout, partager TypeScript avec
  le client web, ne joue qu'à moitié : le partage complet (client OpenAPI, traductions) suppose un client web en
  React.
- **C2 ne départage pas** : les trois technos fournissent les écrans de suivi dont le mobile a besoin, et aucun
  spike ne les a mesurés.

## Annexe — première version (critères du backend)

### Procédure

Mêmes critères et mêmes poids que la matrice backend ([matrix-backend.md](matrix-backend.md)), **sans le feeling personnel**. Les
trois spikes mobiles ont été faits par une seule personne, qui note les trois options.

### Sens de l'échelle

- **Poids** : plus il est haut, plus le critère compte.
- **Note** de 1 à 5 : **5 = meilleur**, pour tous les critères. Pour Infra Cost, une note haute veut donc dire un
  coût **faible**.
- **Total** = somme des notes × poids. **Le total le plus haut gagne.**

| Note | Signification |
| ---- | ------------- |
| 5 | Excellent : fourni par la techno ou son framework principal, éprouvé. |
| 4 | Bon : bibliothèque mature et répandue, peu d'effort. |
| 3 | Correct : possible, avec un effort réel. |
| 2 | Faible : possible, mais coûteux ou fragile. |
| 1 | Mauvais : bloquant, ou tout est à construire. |

### Critères

| # | Critère | Poids | Ce qu'on regarde pour le mobile |
| - | ------- | ----- | ------------------------------- |
| C1 | Infra Cost | 3 | Ce qu'il faut pour produire l'APK : SDK et NDK à installer, poids de l'image Docker de build, durée du premier build en CI, taille de l'APK. |
| C2 | Development Time | 3 | Temps pour atteindre le critère 1 dans le spike, difficulté du langage pour l'équipe, état de la documentation. |
| C3 | System Security | 5 | Nombre de dépendances à surveiller, outils d'audit, permissions demandées par défaut, HTTP en clair limité au debug, échappement des données affichées. |
| C4 | Simulation E2E et tests | 4 | Tests de l'appel réseau sans serveur, tests d'accessibilité automatiques (WCAG AA exigé), outils de test fournis. |

**Total maximal** : 5 × (3 + 3 + 5 + 4) = **75**.

### Résultats

| Critère | Poids | React Native note | React Native total | Flutter note | Flutter total | Kotlin note | Kotlin total |
| ------- | ----- | ----------------- | ------------------ | ------------ | ------------- | ----------- | ------------ |
| C1 Infra Cost | 3 | 2 | 6 | 3 | 9 | 5 | 15 |
| C2 Development Time | 3 | 4 | 12 | 3 | 9 | 1 | 3 |
| C3 System Security | 5 | 2 | 10 | 4 | 20 | 4 | 20 |
| C4 Simulation E2E et tests | 4 | 3 | 12 | 5 | 20 | 3 | 12 |
| **Total (sur 75)** | | | **40** | | **58** | | **50** |

### Justification des notes

#### React Native — 40 / 75

- **Infra Cost, 2** (spike) : le build demande Node, un JDK, le SDK Android **et le NDK** (2 Go). Premier build en
  34 minutes (compilation C++ pour 4 architectures), APK release de 64 Mo.
- **Development Time, 4** (spike) : critère 1 atteint en ~15 minutes, le plus rapide des trois. Pas 5, parce que ce
  temps tient beaucoup à une expérience préalable de React Native : il ne mesure pas ce que vivrait un débutant. La
  mise en forme (`StyleSheet`, pas de vrai CSS) a été le principal frein.
- **System Security, 2** (spike) : ~440 paquets npm à surveiller, des permissions inutilisées demandées par défaut
  (`SYSTEM_ALERT_WINDOW`, stockage, vibration), et le HTTP en clair autorisé via `expo-build-properties` s'applique
  aussi au build release. `npm audit` existe et ne signale que 3 vulnérabilités modérées dans un outil de build.
- **Simulation E2E et tests, 3** (doc) : `@testing-library/react-native` permet de tester l'écran et
  `eslint-plugin-react-native-a11y` de linter l'accessibilité, mais rien n'est fourni par le framework et aucun test
  n'a été écrit pendant le spike.

#### Flutter — 58 / 75

- **Infra Cost, 3** (spike) : SDK Flutter (2,3 Go) et un NDK à part (2 Go), dont le téléchargement automatique a
  échoué une fois. Mais premier build en ~15 minutes et APK release de 42 Mo, plus léger que React Native.
- **Development Time, 3** (spike) : critère 1 atteint en 30 minutes pile, en découvrant Dart. Les `Future` et
  `async` / `await` ont été le principal frein, et le framework est en transition (`material_ui` remplace
  `package:flutter/material.dart`), ce qui rend beaucoup de tutoriels obsolètes.
- **System Security, 4** (spike) : deux dépendances seulement (`http`, `material_ui`), l'APK release ne demande que
  la permission INTERNET, et le HTTP en clair est limité au build debug. Pas 5, parce qu'aucun audit de
  vulnérabilités n'est intégré (`dart pub outdated` ne liste que les versions, il faut un outil externe comme
  OSV-Scanner).
- **Simulation E2E et tests, 5** (spike) : 4 tests passent, dont l'appel réseau testé sans serveur avec `MockClient`
  (status reçu, serveur injoignable, erreur HTTP) et les vérifications d'accessibilité automatiques de `flutter_test`
  (zones tactiles, libellés, contraste).

#### Kotlin + Jetpack Compose — 50 / 75

- **Infra Cost, 5** (spike) : pas de NDK, ni Node, ni SDK Flutter. Premier build en ~9 minutes, APK d'environ 8 Mo :
  la pile la plus légère des trois.
- **Development Time, 1** (spike) : critère 1 non atteint. En 10 minutes, seulement une page d'accueil, sans savoir
  par où commencer pour l'appel au serveur.
- **System Security, 4** (spike + doc) : très peu de dépendances (AndroidX et Compose, maintenus par Google), seule
  la permission INTERNET, HTTP en clair limité au debug, et Lint signale les dépendances dépassées. Pas 5, faute
  d'audit de vulnérabilités intégré (OWASP Dependency-Check ou Dependabot à ajouter).
- **Simulation E2E et tests, 3** (doc) : Android Lint contient des règles d'accessibilité et les tests UI Compose
  peuvent activer l'Accessibility Test Framework, mais aucun test n'a été écrit pendant le spike.

### Lecture

- **Flutter arrive en tête (58)** grâce aux deux critères les plus lourds : la sécurité et surtout les tests, où il est
  le seul à avoir des vérifications d'accessibilité automatiques, un point clé pour le WCAG AA exigé.
- **Kotlin (50)** est le meilleur sur l'infrastructure, mais sa note de temps de développement (1) reflète un spike
  qui n'a pas abouti.
- **React Native (40)** est pénalisé par son build lourd et ses réglages par défaut côté sécurité. Son atout
  principal n'est mesuré par aucun critère : si le client web est en React, les deux clients partagent le même
  langage, le même client OpenAPI et les mêmes bibliothèques de traduction.
