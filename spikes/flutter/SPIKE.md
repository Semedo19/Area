# Spike Flutter (Dart)

Périmètre réduit au critère 1 de la cible commune : un écran appelle `GET /ping` et affiche le status, ou une erreur
lisible. Les critères 2 à 4 (adresse configurable, deux langues, APK) sont hors périmètre.

## DURÉE

- **Temps passé :** 30 minutes, cible atteinte au moment où le timer a sonné
- **Timebox prévue :** 30 minutes

## OÙ J'EN ÉTAIS

- ✅ **Critère 1 atteint :** l'écran appelle `GET /ping` et affiche le status reçu, ou une erreur lisible si le
  serveur ne répond pas.

## CE QUI A PRIS LE PLUS DE TEMPS

- **Comprendre la syntaxe de Dart :** en particulier les `Future` (et `async` / `await`) pour l'appel réseau, et la
  façon dont Flutter construit l'écran.

## INSTALLATION

Sur une timebox de 30 minutes, l'installation pèse lourd. Mesuré sur la machine :

| Étape | Taille | Durée |
| ----- | ------ | ----- |
| JDK 17 (Temurin) + outils Android en ligne de commande | ~470 Mo | ~3 min |
| SDK Android de base (plateforme 35, build-tools 35, platform-tools) | ~310 Mo | ~4 min |
| **SDK Flutter 3.50.1** (archive ~1 Go, téléchargée puis décompressée) | 2,3 Go | **~18 min** |
| `flutter create` + `flutter pub get` | ~0,7 Go (cache pub) | < 1 min |
| Premier build : **échec** au téléchargement automatique du NDK 28.2, interrompu | — | 17 min perdues |
| Installation manuelle du NDK 28.2 (`sdkmanager`) | ~2 Go | ~8 min |
| Premier build de l'APK debug, qui télécharge aussi Gradle 9.5 et la plateforme 36 | cache Gradle | ~15 min |
| Builds suivants (tout en cache) | — | 1 à 2 min |

Flutter demande **son propre NDK** (28.2), différent de celui de React Native (27.1) : avec les deux, ça fait deux
NDK de ~2 Go.

## POUR ALLER PLUS LOIN

- **Critères 2 à 4 :** adresse configurable (`shared_preferences`), deux langues (`gen-l10n`), APK.
- **Client OpenAPI :** générer le client HTTP depuis la spec.

## À NOTER POUR LE DOC DE SÉLECTION FRONT

- **Accessibilité (WCAG AA) :** widget `Semantics` pour les lecteurs d'écran. Point fort : `flutter_test` fournit des
  vérifications automatiques dans les tests de widgets (`meetsGuideline` avec `androidTapTargetGuideline`,
  `labeledTapTargetGuideline`, `textContrastGuideline`), et l'écran du PoC les passe. Contrôle manuel avec TalkBack
  et Accessibility Scanner.
- **i18n :** officiel et intégré (`flutter_localizations` + `gen-l10n`). Fichiers ARB, et une classe typée générée :
  une clé manquante est une erreur de compilation. En Flutter 3.50, le fichier généré utilise encore des classes
  dépréciées (2 avertissements à l'analyse).
- **Testabilité :** `package:http/testing.dart` fournit un faux client (`MockClient`) pour tester les réponses et les
  erreurs du serveur sans réseau.
- **Client OpenAPI :** `openapi-generator` (générateurs `dart`, `dart-dio`) ou le paquet `openapi_generator`
  (`build_runner`). Pas de partage possible avec un client web en TypeScript.
- **Sécurité :** pas d'équivalent intégré à `npm audit` : `dart pub outdated` (dépendances directes à jour) et un outil
  externe comme OSV-Scanner sur `pubspec.lock`. `Text` affiche du texte brut, pas d'injection HTML par défaut. Deux
  dépendances seulement (`http`, `material_ui`), et l'APK release ne demande que la permission INTERNET.
- **Build dans Docker :** image avec le SDK Flutter, le SDK Android et le NDK (par exemple
  `ghcr.io/cirruslabs/flutter`), puis `flutter build apk`. Image lourde (SDK Flutter 2,3 Go + NDK ~2 Go). APK release
  de 42 Mo (3 architectures), debug de 156 Mo.
- **Framework en transition :** depuis Flutter 3.47, Material et Cupertino sortent du SDK (`material_ui`,
  `cupertino_ui`) et `package:flutter/material.dart` est déprécié. Beaucoup de tutoriels en ligne ne sont plus à jour.
- **Pièges :** le manifeste principal généré par `flutter create` ne déclare pas la permission INTERNET (seuls debug
  et profile l'ont), donc l'APK release ne peut pas appeler le serveur sans l'ajouter. Le téléchargement automatique
  du NDK peut échouer : l'installer avec `sdkmanager --install "ndk;28.2.13676358"`. Depuis l'émulateur, la machine
  hôte est `10.0.2.2` ; sur un vrai téléphone, l'IP locale du PC. HTTP en clair à autoriser dans le manifeste debug
  seulement.
