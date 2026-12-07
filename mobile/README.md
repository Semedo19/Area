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
| Dépendances (selon `pubspec.lock`) et traductions générées | `flutter pub get --enforce-lockfile` |
| Lancer sur un appareil ou un émulateur (build debug) | `flutter run` |
| Vérifier le format (comme la CI) | `dart format --output=none --set-exit-if-changed $(git ls-files '*.dart')` |
| Formater | `dart format $(git ls-files '*.dart')` |
| Lint | `flutter analyze` |
| Tests | `flutter test` |
| APK release | `flutter build apk --release` |

Le format ne porte que sur les fichiers suivis par git : le code généré (traductions, client OpenAPI), jamais commité,
est exclu du format et du lint (ADR 0011).

## Installer l'APK

`flutter build apk --release` produit `build/app/outputs/flutter-apk/app-release.apk`. Pour l'installer sur un
appareil branché en USB (débogage USB activé) :

```bash
adb install build/app/outputs/flutter-apk/app-release.apk
```

`flutter install` fait la même chose. L'APK est signé avec la clé de debug de la machine qui l'a construit : un APK
construit ailleurs (CI, compose) ne peut pas mettre à jour celui-ci, Android le refuse
(`INSTALL_FAILED_UPDATE_INCOMPATIBLE`). Désinstaller d'abord (`adb uninstall eu.area.mobile`), ce qui efface l'adresse
enregistrée.

## Adresse du serveur

Elle se règle dans l'écran Réglages et reste sur l'appareil (`shared_preferences`). Une adresse avec identifiant ou mot
de passe est refusée.

- Depuis l'émulateur Android, la machine hôte est joignable à `10.0.2.2`.
- Depuis un vrai téléphone, utiliser l'adresse IP locale du PC (par exemple `192.168.1.20`), sur le même Wi-Fi.

**`http://` ne fonctionne qu'en debug et en profile** (`flutter run`) : seuls leurs manifestes autorisent le HTTP en
clair (ADR 0004). L'APK release suit le comportement par défaut d'Android et le refuse : il lui faut une adresse
`https://`. La façon dont l'APK du compose joint un serveur local reste à décider (voir la PR du squelette).

## Traductions

Les textes sont dans `lib/l10n/app_en.arb` (modèle) et `lib/l10n/app_fr.arb`. Les classes Dart sont générées par
`gen-l10n` à chaque `flutter pub get` et ne sont pas commitées. Un test échoue si une langue n'a pas les mêmes clés que
l'autre.

L'application suit la langue du téléphone. Sur Android 13 et plus, elle peut aussi se choisir pour l'application seule :
Paramètres > Applications > AREA > Langue (`res/xml/locales_config.xml`, à tenir à jour avec les fichiers ARB).

Avec `material_ui`, ne pas utiliser `AppLocalizations.localizationsDelegates` : voir le commentaire dans `lib/app.dart`.
