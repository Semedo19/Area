# Spike Kotlin + Jetpack Compose

Périmètre réduit au critère 1 de la cible commune : un écran appelle `GET /ping` et affiche le status, ou une erreur
lisible. Les critères 2 à 4 (adresse configurable, deux langues, APK) sont hors périmètre.

## DURÉE

- **Temps passé :** ~10 minutes
- **Timebox prévue :** 30 minutes

## OÙ J'EN ÉTAIS

- ❌ **Critère 1 non atteint :** j'ai seulement réussi à afficher une page d'accueil, sans recevoir de ping.
- **Le spike le moins concluant des trois :** je comprends très bien React Native et Flutter (Dart), mais pas
  Kotlin + Compose. J'ai arrêté au bout de 10 minutes.
- **À garder en tête pour la décision :** c'est pourtant la pile la plus légère des trois (premier build en ~9 min,
  APK d'environ 8 Mo, pas de NDK). Le frein est la prise en main, pas l'outil.

## CE QUI A PRIS LE PLUS DE TEMPS

- **Comprendre comment m'y prendre :** je n'ai pas trouvé par où commencer pour faire l'appel au serveur.

## INSTALLATION

Sur une timebox de 30 minutes, l'installation pèse lourd. Mesuré sur la machine :

| Étape | Taille | Durée |
| ----- | ------ | ----- |
| JDK 17 (Temurin) + outils Android en ligne de commande | ~470 Mo | ~3 min |
| SDK Android de base (plateforme 35, build-tools 35, platform-tools) | ~310 Mo | ~4 min |
| Gradle 8.10.2, seulement pour générer le wrapper `gradlew` (Android Studio le ferait tout seul) | 146 Mo | ~2 min |
| **Premier build debug + Lint**, qui télécharge AGP, Kotlin et Compose dans le cache Gradle | cache Gradle | **~9 min** |
| Builds suivants (tout en cache) | — | < 1 min |

**Pas de NDK nécessaire**, contrairement à React Native (NDK 27.1) et Flutter (NDK 28.2), qui en demandent chacun un
de ~2 Go.

## POUR ALLER PLUS LOIN

- **Retenter le critère 1 :** comprendre d'abord le modèle de Compose et la façon de faire un appel réseau sur
  Android.
- **Critères 2 à 4 :** adresse configurable (`SharedPreferences`), deux langues (`strings.xml` et
  `AppCompatDelegate.setApplicationLocales`), APK release signé.

## À NOTER POUR LE DOC DE SÉLECTION FRONT

- **Accessibilité (WCAG AA) :** modificateur `semantics` de Compose (`heading()`, `liveRegion`). Les composants
  Material 3 ont déjà les bons rôles et une zone tactile de 48 dp. Android Lint contient des règles d'accessibilité,
  et les tests UI Compose peuvent activer l'Accessibility Test Framework de Google.
- **i18n :** système natif d'Android, un `strings.xml` par langue. Lint bloque le build quand une chaîne n'est pas
  traduite (règle `MissingTranslation`, constaté sur la machine). La bascule dans l'app passe par
  `AppCompatDelegate.setApplicationLocales`, qui impose une `AppCompatActivity` et un thème AppCompat.
- **Client OpenAPI :** `openapi-generator` avec le générateur `kotlin` (OkHttp, Retrofit ou Ktor), intégrable au build
  avec le plugin Gradle `org.openapi.generator`. Pas de partage possible avec un client web en TypeScript.
- **Sécurité :** pas d'audit intégré : plugin OWASP Dependency-Check, Dependabot (gère Gradle) ou OSV-Scanner. Lint
  signale déjà les dépendances dépassées. `Text` affiche du texte brut, pas d'injection HTML par défaut. Très peu de
  dépendances (AndroidX et Compose, maintenus par Google). Le HTTP en clair peut être limité au build debug
  (`app/src/debug/AndroidManifest.xml`).
- **Build dans Docker :** image avec un JDK 17+ et le SDK Android (par exemple `mingc/android-build-box`), puis
  `./gradlew assembleRelease`. Pas de Node, de NDK ni de SDK Flutter : l'image la plus légère des trois piles
  mobiles. Il faut une clé de signature pour un APK release installable.
- **Natif Android uniquement :** pas de version iOS ni web avec cette pile. Le sujet ne demande qu'Android, iOS n'est
  qu'un bonus.
- **Pièges :** un appel réseau sur le thread principal fait planter l'app (`NetworkOnMainThreadException`), il faut le
  lancer ailleurs (par exemple une coroutine sur `Dispatchers.IO`). Sans la permission INTERNET dans le manifeste,
  l'appel échoue. Il faut un JDK complet (avec `javac`), pas seulement Java.
