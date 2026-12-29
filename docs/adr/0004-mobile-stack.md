# 0004. Framework du client mobile Android

- **Statut :** Accepté le 2026-11-30 (PR #58 du dépôt de rendu) ; corrigé par l'ADR 0024 sur un point : le HTTP en clair
  n'est pas limité au build debug pour notre client HTTP (`dart:io`), que les manifestes Android ne contrôlent pas ;
  complété par l'ADR 0033 (scan des dépendances)
- **Date :** 2026-11-30
- **Décideurs :** Guillaume, Lucas, Orion, Thiago
- **Pourquoi un ADR :** le framework mobile fixe le langage, la chaîne de build de l'APK, le client OpenAPI, l'outil
  de traduction et les outils d'accessibilité du client. Le changer en cours de projet voudrait dire réécrire tout le
  client.

## Contexte

- Le client mobile liste les workflows, les active ou les désactive, et montre ce qu'ils ont fait. Il ne contient
  pas de builder, réservé au client web (sujet).
- Exigences du sujet pour le mobile : Android, adresse du serveur configurable, APK produit par le Docker Compose,
  WCAG niveau AA, au moins 2 langues sans chaîne d'interface en dur.
- Le client web et le client mobile reposent sur deux stacks différentes (#23). Le client web est en Angular.
- Toute la logique métier vit dans le serveur : le mobile ne fait que présenter et appeler l'API décrite en OpenAPI.

## Options envisagées

Trois spikes de 30 minutes (`spikes/react-native/SPIKE.md`, `spikes/flutter/SPIKE.md`,
`spikes/kotlin-compose/SPIKE.md`), puis une matrice de décision pondérée (`decision/matrix-mobile.md`, total sur
125). L'annexe de la matrice, avec les critères du backend, donne le même classement.

| Option | Matrice | Pour | Contre |
| ------ | ------- | ---- | ------ |
| Flutter (Dart) | 100 | deux dépendances, seule la permission INTERNET ; vérifications d'accessibilité automatiques dans les tests ; outil de traduction officiel | Dart nouveau pour l'équipe ; SDK et NDK lourds ; framework en transition (`material_ui`) |
| Kotlin + Jetpack Compose | 88 | natif Android, très peu de dépendances ; Lint bloque les traductions manquantes ; build le plus léger | critère 1 du spike non atteint ; aucun test écrit pendant le spike |
| React Native (TypeScript, Expo) | 81 | critère 1 atteint en ~15 minutes ; générateur OpenAPI TypeScript mûr | ~440 paquets npm ; permissions inutilisées par défaut ; HTTP en clair jusque dans le build release (vrai aussi pour Flutter, voir l'ADR 0024) |

## Décision

> Nous écrivons le client mobile Android en **Flutter**.

Raisons qui ont tranché (détail dans `decision/recommendation-mobile.md`) :
- **Sécurité côté client** (poids 5) : deux dépendances seulement, la seule permission INTERNET, et le HTTP en clair
  limité au build debug. Ce dernier point est faux pour notre client : les manifestes Android ne contrôlent pas
  `dart:io`, et c'est l'app qui limite le HTTP en clair (ADR 0024).
- **Tests** : seul framework à avoir produit des tests pendant le spike, dont l'appel réseau sans serveur
  (`MockClient`) et des vérifications d'accessibilité automatiques (`meetsGuideline`), précieuses pour le WCAG AA.

Options écartées, pour ce projet :
- **React Native** : ses réglages par défaut vont contre la sécurité, le critère le plus lourd, et chaque paquet npm
  est une dépendance de plus à surveiller (SEC-DEPS). Son principal atout, partager le langage et les bibliothèques
  avec un client web en React, ne joue pas : le client web est en Angular.
- **Kotlin + Jetpack Compose** : solide sur tous les critères techniques, mais le spike n'a pas atteint le critère 1.
  Nous n'avons aucune preuve que l'équipe peut prendre en main Compose dans les délais.

## Conséquences

- **Positives :**
  - peu de dépendances à surveiller, et un APK release qui ne demande que la permission INTERNET ;
  - vérifications d'accessibilité automatiques dans les tests, utiles pour l'audit WCAG AA ;
  - traduction officielle (`gen-l10n`) : une clé manquante est une erreur de compilation.
- **Négatives :**
  - **aucun code partagé avec le client web** (Angular, TypeScript). Nous générons les deux clients HTTP depuis la
    même spécification OpenAPI, et nous tenons les traductions dans une source unique, convertie en ARB par un
    script.
  - **chaîne d'outils lourde** : SDK Flutter (2,3 Go) et NDK (2 Go), dont le téléchargement automatique a échoué une
    fois. Nous figeons les versions de Flutter et du NDK dans l'image Docker de CI, avec un cache Gradle et pub.
  - **framework en transition** : `material_ui` vient de sortir du SDK, beaucoup de tutoriels sont obsolètes, et le
    code généré par `gen-l10n` utilise encore des classes dépréciées. Nous figeons la version de Flutter et ne la
    montons que dans une PR dédiée.
  - **Dart est nouveau pour l'équipe** : le spike Flutter a atteint sa cible en 30 minutes pile, freiné par les
    `Future` et `async` / `await`. Le générateur OpenAPI pour Dart est aussi moins utilisé que ses équivalents
    TypeScript ou Kotlin : nous le testons tôt, sur les premiers endpoints du MVP.
- **Neutres :**
  - générateur du client OpenAPI à choisir (`dart` ou `dart-dio`) ;
  - gestion de l'état de l'application à choisir ;
  - outil d'audit des dépendances : OSV-Scanner (ADR 0033), Flutter n'en fournissant pas.
