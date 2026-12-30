# AREA — client mobile

Client Android en Flutter (ADR 0004). Il liste, active et désactive les workflows et montre leurs runs, sans les
éditer.

## Prérequis

- Flutter **3.50.1** (version figée, voir `pubspec.yaml`) et un JDK 21 ;
- SDK Android : plateforme 36 et NDK 28.2.13676358 ;
- Docker, pour générer le client de l'API ; le script tourne sous Linux, macOS ou WSL, et sous Git Bash (non testé).

## Commandes

Depuis `mobile/` :

| Action | Commande |
| ------ | -------- |
| Générer le client de l'API depuis le contrat (avant le premier `pub get`, puis après chaque changement de `contracts/openapi.yaml`) | `tool/generate.sh` |
| Dépendances (selon `pubspec.lock`) et traductions générées | `flutter pub get --enforce-lockfile` |
| Lancer sur un appareil ou un émulateur (build debug) | `flutter run` |
| Vérifier le format (comme la CI) | `dart format --output=none --set-exit-if-changed $(git ls-files '*.dart')` |
| Formater | `dart format $(git ls-files '*.dart')` |
| Lint | `flutter analyze` |
| Tests | `flutter test` |
| APK release | `flutter build apk --release` |

Le format ne porte que sur les fichiers suivis par git : le code généré (traductions, client OpenAPI), jamais commité,
est exclu du format et du lint (ADR 0011).

## Client de l'API

Le client HTTP de l'API est **généré** depuis `contracts/openapi.yaml` par `openapi-generator` 7.28.0 (ADR 0006), lancé
par Docker : `tool/generate.sh` écrit le paquet `generated/area_api/`, dont l'application dépend par un chemin local.
Il n'est jamais commité ni modifié à la main (ADR 0011). Sans lui, `flutter pub get` échoue : lancer d'abord
`tool/generate.sh`. Le Dockerfile et la CI le génèrent eux-mêmes.

Dans le code, `buildApiClient` (`lib/api/api_client.dart`) crée le client à partir de l'adresse enregistrée : toutes
les routes sont servies sous `/api`, la session du mobile passe en `Authorization: Bearer` (ADR 0008), et la connexion
attend au plus `connectTimeout`. Chaque appel passe par `callApi` (`lib/api/api_failure.dart`), qui renvoie le
résultat ou lève une `ApiFailure`, la seule erreur qu'un écran attrape. Il passe à l'appel un `abort` à transmettre
comme `abortTrigger` : une requête sans réponse avant `responseTimeout` est annulée, et sa connexion fermée.

```dart
final about = await callApi(
  (abort) => CatalogueApi(buildApiClient(settings.address!)).getAbout(abortTrigger: abort),
);
```

| `ApiFailure` | Cas |
| ------------ | --- |
| `ServerUnreachable` | pas de réponse, ou pas de réponse avant `responseTimeout` (le client généré présente une coupure réseau comme un `400`) |
| `ServerChanged` | l'adresse du serveur a changé dans les Réglages pendant une connexion : le jeton de l'ancien serveur est jeté, pour ne jamais partir vers le nouveau |
| `ServerError` | un `ApiError`, dont l'écran traduit le code |
| `RequestRejected` | un `422`, avec toutes les règles enfreintes et leur chemin |
| `UnexpectedAnswer` | une réponse hors contrat, ou que ce build ne sait pas lire : page qui n'est pas du JSON, valeur d'énumération inconnue |

Les codes d'erreur restent du texte, et une valeur inconnue dans une réponse réussie devient `UnexpectedAnswer` : un
serveur plus récent ne fait pas planter l'application, qui affiche un message générique.

## APK produit par le compose

Depuis la racine du dépôt, après `cp .env.example .env` :

```bash
docker compose up -d --wait mobile
```

Le service `mobile` construit l'APK release dans Docker (`mobile/Dockerfile`) et l'écrit dans `artifacts/area.apk` ;
`--wait` rend la main une fois l'APK écrit. Le conteneur reste ensuite allumé sans rien faire, parce que `--wait`
considère un service arrêté comme un échec : sans `-d`, la commande ne rend donc jamais la main. `docker compose up -d
--wait` le fait aussi, avec le reste de la stack. Aucun outil n'est à installer : JDK, SDK et NDK
Android et Flutter sont figés dans l'image, aux mêmes versions que la CI. La première construction télécharge plusieurs
Go ; les suivantes réutilisent le cache de Docker. Après une modification du code, `docker compose up -d --wait --build mobile`.

## Installer l'APK

Sur un appareil branché en USB (débogage USB activé) :

```bash
adb install artifacts/area.apk
```

Un APK construit en local (`flutter build apk --release`) est dans `build/app/outputs/flutter-apk/app-release.apk`.

### Signature

L'APK release est signé avec la clé donnée par l'environnement, si elle existe (SYS-SECRETS) : dans `.env`,
`ANDROID_KEYSTORE_FILE` (chemin d'un keystore gardé hors du dépôt), `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` et
`ANDROID_KEY_PASSWORD`. Le compose passe le keystore et les mots de passe au build comme secrets Docker : ils
n'apparaissent ni dans l'image, ni dans ses couches, ni dans les logs. L'alias, lui, n'est pas secret : c'est un argument
de build, visible dans le log et l'historique de l'image. Docker ne tient pas compte des secrets dans son cache :
ajouter ou retirer le keystore, ou changer d'alias, reconstruit l'APK, mais un autre keystore sous le même alias demande
d'incrémenter `ANDROID_KEY_VERSION`. Hors Docker, Gradle lit les mêmes variables, préfixées `AREA_` au lieu
d'`ANDROID_` (`AREA_KEYSTORE_FILE`…).

Sans keystore, l'APK est signé avec une clé de debug, et le build l'indique (`WARNING: … debug key`), dans Docker comme
avec `flutter build apk`. Cette clé
change d'une machine à l'autre, et à chaque reconstruction de l'image Docker : Android refuse alors de mettre à jour
l'application (`INSTALL_FAILED_UPDATE_INCOMPATIBLE`). Désinstaller d'abord (`adb uninstall eu.area.mobile`), ce qui
efface l'adresse enregistrée.

Pour créer un keystore (à ne jamais commiter) :

```bash
keytool -genkeypair -v -keystore ~/keys/area-release.jks -alias area -keyalg RSA -keysize 4096 -validity 10000
```

## Session

L'écran de connexion ouvre une session par `POST /auth/token`, ou par Google (voir « Connexion avec Google »).
Son jeton est rangé dans le stockage chiffré d'Android (`flutter_secure_storage`, clé dans le Keystore, ADR 0008), puis envoyé en `Authorization: Bearer`. La session se ferme :
- par le bouton de déconnexion, qui prévient le serveur s'il répond, et oublie le jeton dans tous les cas ;
- quand le serveur ne l'accepte plus (`401`) ;
- quand l'adresse du serveur change, puisque le jeton appartient à l'autre serveur.

`android:allowBackup="false"` : une sauvegarde Android restaurée sur un autre appareil ne pourrait pas déchiffrer le
jeton, dont la clé ne quitte jamais le Keystore. L'adresse du serveur n'est donc pas sauvegardée non plus.

L'application liste les workflows, avec leur état (actif, inactif, en pause), et les active ou les désactive. Elle ne
les modifie jamais : ils se construisent sur le web. Une activation refusée dit pourquoi, par exemple le service à
relier sur le web.

Un appui sur un workflow ouvre son détail, en lecture seule : son trigger, ses réactions et sa condition, avec les
noms du catalogue (`GET /about.json`) dans la langue de l'application. Un type que le catalogue ne décrit plus garde
son identifiant brut, et un key path (`{{ trigger.title }}`) est montré tel qu'il est enregistré. L'interrupteur du
détail fait la même chose que celui de la liste.

Sous les nœuds, le détail montre l'historique des runs du workflow, du plus récent au plus ancien, 20 par page
(`GET /runs?workflow_id=…`). Un appui sur un run ouvre ce qu'il a fait (`GET /runs/{run_id}`) : les valeurs du trigger,
puis chaque étape avec son statut, son nombre d'essais, sa cause d'échec traduite et le message du serveur tel quel.
Un run en échec se rejoue après confirmation (`POST /runs/{run_id}/replay`, ADR 0013) : il reprend à la première étape
qui n'a pas réussi, avec la version actuelle du workflow. Rejouer ne modifie aucun workflow : le client reste en lecture
seule sur eux. Un rejeu refusé dit pourquoi, par exemple un workflow désactivé depuis.

Chaque écran tient sur un téléphone et une tablette, en portrait et en paysage (#100). Sur un écran plus large que
640 px, le contenu garde cette largeur, centré (`lib/layout/readable_width.dart`) : des lignes et des champs étirés
sur toute une tablette se lisent mal. `test/responsive_test.dart` ouvre chaque écran sur ces quatre tailles, et en
paysage avec le texte à 200 % (WCAG 1.4.4) : un débordement fait échouer le test.

## Connexion avec Google

« Continuer avec Google » suit l'ADR 0029 (`Session.signInWithOidc`) :

1. `POST /auth/oidc/authorize` donne l'adresse de la page de Google et un secret de liaison, gardé en mémoire seulement ;
2. `flutter_web_auth_2` ouvre cette page dans un onglet du navigateur, au-dessus de l'application, qui ne voit rien de ce
   que l'utilisateur y tape ;
3. le serveur renvoie vers `eu.area.mobile://auth/callback`, que le manifeste Android déclare ;
4. `POST /auth/oidc/token` termine avec le `state`, le `code` et le secret, et donne le jeton de la session.

N'importe quelle application peut ouvrir une adresse `eu.area.mobile://` : rien de ce qu'elle porte n'est cru, et le
serveur refuse un `state` qui ne va pas avec le secret. Si Android ferme l'application pendant que la page de Google est
ouverte, le secret est perdu : il faut recommencer. Un serveur sans OIDC garde le bouton, et l'application explique que
la connexion avec Google n'y est pas proposée.

`flutter_web_auth_2` gère l'onglet, le retour et l'annulation, un code Android délicat à écrire et à maintenir nous-mêmes ;
`url_launcher` avec `app_links` nous en laissait une partie. Son coût : 13 paquets de plus dans `pubspec.lock`, dont des
paquets indirects pour d'autres plateformes qu'Android, alors que l'ADR 0004 compte sur peu de dépendances.

**Essayer sur un vrai téléphone avec une stack locale.** Google n'accepte pas d'adresse de retour en `http` sur l'IP du
PC, seulement sur `localhost` ou `127.0.0.1`. Le téléphone, branché en USB, doit donc joindre le PC par cette adresse :

```bash
adb reverse tcp:8080 tcp:8080
```

Dans les Réglages de l'application, saisir ensuite `http://127.0.0.1:8080`, et déclarer
`<API_PUBLIC_URL>/api/auth/oidc/callback` dans le client OAuth de Google (README de la racine). Une instance en `https` ne
demande rien de tout cela.

## Adresse du serveur

Elle se règle dans l'écran Réglages et reste sur l'appareil (`shared_preferences`). Une adresse avec identifiant ou mot
de passe est refusée.

- Depuis l'émulateur Android, la machine hôte est joignable à `10.0.2.2`.
- Depuis un vrai téléphone, utiliser l'adresse IP locale du PC (par exemple `192.168.1.20`), sur le même Wi-Fi.

**`http://` n'est accepté que vers une adresse locale**, dans tous les builds (ADR 0024) : `localhost`, la boucle locale
(`127.x.x.x`, `::1`) et les adresses privées (`10.x`, `172.16.x` à `172.31.x`, `192.168.x`, `fc00::/7`). Un autre nom
d'hôte est refusé, même s'il mène au réseau local (`monpc.local`) : il faut son adresse IP. Partout ailleurs, il faut
`https://`. L'APK du compose joint donc une stack locale, sans rien régler de plus.

La règle est dans l'application (`lib/settings/local_address.dart`), pas dans les manifestes Android, qui ne contrôlent
pas le client HTTP de Dart. Une adresse déjà enregistrée est vérifiée à nouveau au lancement : si elle n'est plus
acceptée, l'application ne l'appelle pas, dit pourquoi et renvoie aux Réglages. Une redirection n'est jamais suivie :
elle pourrait mener à une adresse refusée.

## Traductions

Les textes sont dans `lib/l10n/app_en.arb` (modèle) et `lib/l10n/app_fr.arb`. Les classes Dart sont générées par
`gen-l10n` à chaque `flutter pub get` et ne sont pas commitées. Un test échoue si une langue n'a pas les mêmes clés que
l'autre.

L'application suit la langue du téléphone. Sur Android 13 et plus, elle peut aussi se choisir pour l'application seule :
Paramètres > Applications > AREA > Langue (`res/xml/locales_config.xml`, à tenir à jour avec les fichiers ARB).

Avec `material_ui`, ne pas utiliser `AppLocalizations.localizationsDelegates` : voir le commentaire dans `lib/app.dart`.
