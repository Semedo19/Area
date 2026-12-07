# AREA — client mobile

Client Android en Flutter (ADR 0004). Il liste, active et désactive les workflows et montre leurs runs, sans les
éditer.

## Prérequis

- Flutter **3.50.1** (version figée, voir `pubspec.yaml`) et un JDK 21 ;
- SDK Android : plateforme 36 et NDK 28.2.13676358.

## Commandes

Depuis `mobile/` :

| Action | Commande |
| ------ | -------- |
| Dépendances et traductions générées | `flutter pub get` |
| Lancer sur un appareil ou un émulateur | `flutter run` |
| Format | `dart format .` |
| Lint | `flutter analyze` |
| Tests | `flutter test` |
| APK | `flutter build apk --release` |

## Traductions

Les textes sont dans `lib/l10n/app_en.arb` (modèle) et `lib/l10n/app_fr.arb`. Les classes Dart sont générées par
`gen-l10n` à chaque `flutter pub get` et ne sont pas commitées. Un test échoue si une langue n'a pas les mêmes clés que
l'autre.

## Adresse du serveur

Elle se règle dans l'écran Réglages et reste sur l'appareil (`shared_preferences`). Depuis l'émulateur Android, la
machine hôte est joignable à `http://10.0.2.2:<port>`.
