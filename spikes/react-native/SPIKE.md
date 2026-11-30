# Spike React Native (TypeScript, Expo)

Périmètre réduit au critère 1 de la cible commune : un écran appelle `GET /ping` et affiche le status, ou une erreur
lisible. Les critères 2 à 4 (adresse configurable, deux langues, APK) sont hors périmètre.

## DURÉE

- **Temps passé :** ~15 minutes
- **Timebox prévue :** 30 minutes
- **Expérience préalable :** je connaissais déjà très bien React Native, ce qui explique en partie la rapidité.

## OÙ J'EN ÉTAIS

- ✅ **Critère 1 atteint :** l'écran appelle `GET /ping` et affiche le status reçu, ou une erreur lisible si le
  serveur ne répond pas.

## CE QUI A PRIS LE PLUS DE TEMPS

- **La partie CSS :** la mise en forme de l'écran. En React Native, le style ne passe pas par de vrais fichiers CSS
  mais par des objets `StyleSheet` (propriétés en camelCase, Flexbox en colonne par défaut, pas de cascade).

## INSTALLATION

Sur une timebox de 30 minutes, l'installation pèse lourd. Mesuré sur la machine :

| Étape | Taille | Durée |
| ----- | ------ | ----- |
| JDK 17 (Temurin) + outils Android en ligne de commande | ~470 Mo | ~3 min |
| SDK Android de base (plateforme 35, build-tools 35, platform-tools) | ~310 Mo | ~4 min |
| `npm install` | ~410 Mo (~440 paquets) | < 1 min |
| `npx expo prebuild` (génère `android/`) | — | < 1 min |
| **Premier build de l'APK**, qui télécharge tout seul : NDK 27.1 (2,0 Go), CMake (61 Mo), plateforme 37 et build-tools 36 / 37 (~460 Mo), Gradle 9.4.1 | ~2,5 Go + cache Gradle | **34 min** |
| Builds suivants (cache Gradle rempli) | — | ~4 min |

Le premier build a partagé la connexion avec le téléchargement de Flutter : sa durée est un majorant. L'essentiel
vient du NDK et de la compilation du code natif C++ de React Native pour 4 architectures.

## POUR ALLER PLUS LOIN

- **Critères 2 à 4 :** adresse configurable (AsyncStorage), deux langues (i18next + `expo-localization`), APK.
- **Réduire le build :** ne compiler que l'architecture utile en développement (`reactNativeArchitectures=arm64-v8a`
  dans `android/gradle.properties`).
- **Client OpenAPI :** générer le client HTTP depuis la spec au lieu d'écrire `fetch` à la main.

## À NOTER POUR LE DOC DE SÉLECTION FRONT

- **Accessibilité (WCAG AA) :** propriétés intégrées aux composants (`accessibilityRole`, `accessibilityLabel`,
  `accessibilityLiveRegion`). Pas d'audit automatique fourni : `@testing-library/react-native`,
  `eslint-plugin-react-native-a11y`, puis contrôle manuel avec TalkBack et Accessibility Scanner.
- **i18n :** i18next + react-i18next, les mêmes bibliothèques qu'un client web React. `expo-localization` donne la
  langue du téléphone et active le choix de langue par application. Une traduction manquante n'est pas détectée à la
  compilation.
- **Client OpenAPI :** `openapi-typescript` + `openapi-fetch`, ou `openapi-generator`. Si le web est en React /
  TypeScript, le client et les types peuvent être partagés entre les deux clients.
- **Sécurité :** `npm audit` signale 3 vulnérabilités modérées, toutes dans un outil de build d'Expo (`minimatch` via
  `@expo/fingerprint`), pas dans l'app. `<Text>` affiche du texte brut, pas d'injection HTML par défaut. L'APK
  release demande des permissions inutilisées (`SYSTEM_ALERT_WINDOW`, stockage, vibration) venues du modèle Expo, et
  le HTTP en clair autorisé via `expo-build-properties` s'applique aussi au release. ~440 paquets npm à surveiller.
- **Build dans Docker :** `npx expo prebuild` puis `./gradlew assembleRelease`, dans une image avec Node, un JDK 17,
  le SDK Android **et le NDK** (~2 Go), par exemple `reactnativecommunity/react-native-android`. APK release de
  64 Mo (4 architectures). Premier build long : prévoir un cache Gradle en CI.
- **Pièges :** un projet ne peut pas s'appeler `react-native` (conflit de dépendance). Le dossier `android/` est
  régénéré par `npx expo prebuild` et ne se versionne pas. Depuis l'émulateur, la machine hôte est `10.0.2.2` ; sur
  un vrai téléphone, l'IP locale du PC. Ajouter les paquets avec `npx expo install` pour rester compatible avec le
  SDK Expo (ici SDK 58).
