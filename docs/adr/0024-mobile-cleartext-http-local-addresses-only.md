# 0024. Client mobile : `http://` seulement vers une adresse locale

- **Statut :** Accepté le 2026-12-14 (#237)
- **Date :** 2026-12-13
- **Décideurs :** Lucas (client mobile, proposition, #156), à valider par Guillaume, Orion et Thiago
- **Pourquoi un ADR :** l'adresse du serveur fixe par où passent le mot de passe et le jeton de session du mobile
  (ADR 0008). La règle choisie décide si l'APK du compose peut joindre une stack locale, donc comment se fait la démo,
  et elle corrige un argument de l'ADR 0004 qui s'est révélé faux.
- **Relations :** cet ADR **corrige** l'ADR 0004 sur un point (« le HTTP en clair limité au build debug ») et tranche
  la question ouverte par #156, soulevée par Orion en revue de #151.

## Contexte

- Le sujet demande un APK produit par le compose, et un mobile dont l'adresse du serveur se règle. L'APK du compose
  est un build release (#64).
- ADR 0004 : parmi les raisons du choix de Flutter, « le HTTP en clair limité au build debug ». Le squelette mobile
  (#151) l'applique par les manifestes Android : `usesCleartextTraffic="true"` en debug et en profile, rien dans
  `main`. Le validateur d'adresse (`mobile/lib/settings/server_settings.dart`) et `mobile/README.md` en concluent
  qu'un APK release refuse `http://` à la première requête.
- **C'est faux pour notre client.** Les règles de trafic en clair d'Android (`usesCleartextTraffic`,
  `network_security_config`) ne s'appliquent qu'aux piles réseau d'Android (`HttpURLConnection`, OkHttp, WebView).
  Le mobile appelle l'API avec `package:http`, par `IOClient(HttpClient())` (`mobile/lib/api/api_client.dart`), donc
  le `HttpClient` de `dart:io`, qui ouvre ses propres sockets. Flutter 2.0 avait ajouté un contrôle côté Dart, retiré
  en avril 2021 (flutter/engine#25299 et commit `d968304` du SDK Dart, discutés dans flutter/flutter#72723).
- Le test du 13/12 le confirme sur un vrai téléphone (§ Preuve) : l'APK release du compose s'est connecté en
  `http://`, mot de passe et jeton compris.
- La cible de déploiement, et donc un serveur en HTTPS, n'était pas décidée quand cet ADR a été écrit : c'est
  l'objet de l'ADR 0028.

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`http://` seulement vers une adresse locale** : `localhost`, boucle locale, réseau privé ; `https://` partout ailleurs | l'APK du compose joint une stack locale, émulateur et téléphone sur le même Wi-Fi compris ; le jeton ne part jamais en clair vers une adresse publique ; une seule règle, testable, dans le code de l'app | le jeton passe en clair sur le réseau local, celui de la soutenance compris ; une liste d'adresses à tenir juste |
| `https://` obligatoire en release, `http://` en debug et profile | le jeton ne circule jamais en clair hors du développement ; fidèle à l'intention de l'ADR 0004 | l'APK du compose ne joint aucune stack locale tant qu'aucun serveur HTTPS n'existe (ADR 0028) ; la démo mobile de M2 passe par `flutter run` ; un certificat de confiance pour une stack locale demande un domaine ou une autorité installée sur chaque téléphone |
| `http://` partout, avec un avertissement dans l'app | le plus simple ; marche avec n'importe quelle adresse | le jeton peut passer en clair sur n'importe quel réseau, Internet compris ; un avertissement s'ignore |
| Laisser les manifestes Android décider (état actuel) | aucun code | ne protège rien : prouvé inopérant pour `dart:io` (§ Preuve) |

## Décision

> Le client mobile n'accepte `http://` que vers une **adresse locale**, dans tous les builds. Vers toute autre
> adresse, il exige `https://`. La règle vit dans le code de l'app, pas dans les manifestes Android.

Une adresse est locale quand son hôte est :
- `localhost` ;
- une adresse IP de boucle locale (`127.0.0.0/8`, `::1`) ;
- une adresse IPv4 privée (`10.0.0.0/8`, qui contient le `10.0.2.2` de l'émulateur, `172.16.0.0/12`,
  `192.168.0.0/16`) ou IPv6 locale unique (`fc00::/7`).

Tout le reste est refusé en `http://`, notamment :
- un autre nom d'hôte, même s'il pointe vers le réseau privé (`monpc.local`, `area.example`, `app.localhost` : seul
  `localhost` exact est accepté) : l'app ne sait pas vers quoi il pointera à la prochaine résolution ;
- les adresses link-local (`169.254.0.0/16`, `fe80::/10`) ;
- la plage partagée des opérateurs et des VPN (`100.64.0.0/10`, celle de Tailscale) ;
- l'adresse non spécifiée (`0.0.0.0`, `::`) ;
- une adresse IPv4 écrite en IPv6 (`[::ffff:192.168.1.10]`), refusée sans conversion : personne ne la tape pour
  joindre une stack locale, et la refuser évite un cas de conversion à tester ;
- une adresse IPv4 qui n'est pas en notation pointée canonique (quatre nombres décimaux de 0 à 255, sans zéro en
  tête) : `010.0.0.1`, `10.1`, `0x0a000001`, `167772161`. Elle est refusée sans conversion, pour la même raison :
  si le validateur et la résolution de `dart:io` ne lisaient pas ces formes de la même façon, une adresse jugée
  locale pourrait en joindre une autre.

Chaque plage acceptée et chaque cas refusé a son test.

Raisons qui ont tranché :
- **La démo et l'usage local marchent avec l'APK du compose**, ce que le sujet demande, sans attendre le serveur de
  M3.
- **Le jeton ne part jamais en clair vers une adresse publique**, là où il serait le plus exposé. Pour un vrai
  déploiement, le serveur sera en HTTPS (ADR 0028), et l'app ne l'acceptera pas autrement.
- **La règle est dans notre code** : elle se teste comme le reste du validateur, au lieu de reposer sur un réglage
  d'Android qui ne s'applique pas à Dart.

Options écartées, pour ce projet :
- **`https://` obligatoire en release** : la plus sûre, mais l'APK du compose ne servirait à rien avant M3, et une
  stack locale en HTTPS demande un certificat de confiance sur chaque téléphone. Elle redevient la bonne option si
  l'équipe sert le produit en HTTPS dès M2.
- **`http://` partout avec avertissement** : rien n'empêche alors d'envoyer le mot de passe en clair à un serveur
  sur Internet.
- **Manifestes seuls** : c'est l'état actuel, et il ne protège rien.

Mise en œuvre (PR suivante, #156) :
- `validateServerAddress` refuse `http://` vers une adresse non locale, avec son propre message dans les deux
  langues ;
- l'adresse enregistrée est revalidée au lancement : une adresse acceptée par une version précédente, puis devenue
  refusée, renvoie aux Réglages ;
- le client HTTP ne suit **aucune** redirection (`followRedirects = false`) : le contrat ne déclare aucune réponse
  `3xx`, qui devient donc une erreur. Une redirection ne peut ainsi pas mener vers une adresse que le validateur
  refuserait (par exemple de `https://` vers `http://`) ;
- `usesCleartextTraffic="true"` est retiré des manifestes debug et profile, avec ses commentaires : il ne contrôle
  pas `dart:io`, et la connexion OIDC (#99) passera par le navigateur (Custom Tabs), dont la pile réseau n'est pas
  celle de l'app. Le garder laisserait croire à une protection qui n'existe pas ;
- le validateur et `mobile/README.md` cessent d'affirmer que le release refuse `http://`.

### Preuve

Faite le 13/12/2026 sur un téléphone Android 15 (API 35), avec l'APK du compose construit depuis `main` (`3138f5b`) :
release, non débogable, `targetSdk` 36, sans `usesCleartextTraffic` ni `networkSecurityConfig` dans son manifeste
(`aapt2 dump xmltree`).

1. Stack lancée avec `docker compose up -d --wait` et les valeurs de `.env.example`.
2. Compte de test créé, depuis le web (`http://localhost:4200`) ou directement :

   ```sh
   curl -i http://localhost:8080/api/auth/register -H 'Content-Type: application/json' \
     -d '{"email": "<adresse de test>", "password": "<mot de passe de test>"}'   # 201
   ```

3. `adb install artifacts/area.apk`.
4. Deux essais, chacun terminé par une connexion avec ce compte dans l'app :
   - **USB** : `adb reverse tcp:8080 tcp:8080`, puis adresse du serveur `http://localhost:8080` ;
   - **Wi-Fi, le cas de la démo** : sans `adb reverse`, téléphone et PC sur le même Wi-Fi, adresse du serveur
     `http://<IP du PC>:8080` (ici `http://192.168.1.149:8080`).

Résultat, pour les deux essais, dans les logs de l'API : `POST /api/auth/token` → `200`, puis
`GET /api/workflows` → `200`. Le mot de passe et le jeton de session ont donc circulé en clair, malgré la règle par
défaut d'Android, qui refuse le trafic en clair de toute application ciblant l'API 28 ou plus. Les logs du téléphone
(`adb logcat`) ne montrent aucune erreur de trafic en clair.

Pour rejouer : mêmes étapes, puis lire `docker compose logs api | grep 'request served'`.

## Conséquences

- **Positives :**
  - l'APK du compose sert à la démo et à l'usage local, sur émulateur comme sur téléphone ;
  - le mot de passe et le jeton ne partent jamais en clair vers une adresse publique ;
  - la règle est testée par les tests du validateur, sans téléphone.
- **Négatives :**
  - **le mot de passe et le jeton passent en clair sur le réseau local.** Sur le Wi-Fi de la soutenance, quelqu'un
    qui écoute le réseau peut les lire :
    - avec le jeton, tant que la session existe, il agit comme le compte de démo, y compris sur les comptes GitHub
      et Discord qui lui sont liés : il peut créer et activer des workflows qui y publient. La déconnexion supprime
      la session (ADR 0008) ;
    - avec le mot de passe, il peut se reconnecter après la déconnexion.

    Nous l'acceptons pour la démo, avec ces mesures : un compte AREA, un compte GitHub et un serveur Discord créés
    pour la démo seulement, sans accès à nos vrais dépôts ni à nos vrais serveurs ; après la soutenance, le mot de
    passe du compte de démo est changé (ou le compte supprimé), l'accès donné à l'application est révoqué dans les
    réglages de GitHub, et le bot est retiré du serveur Discord de démo (ADR 0019). La règle vérifie la destination, pas le chemin : une adresse locale ne prouve
    pas que le réseau est de confiance (Wi-Fi public, `10.x` d'un opérateur, VPN).
  - **une liste d'adresses à tenir juste** : une plage oubliée refuse une démo, une plage de trop envoie le jeton en
    clair. Chaque plage a son test.
  - **l'ADR 0004 perd un argument.** « Le HTTP en clair limité au build debug » ne vaut pas pour `dart:io`. Le choix
    de Flutter reste justifié par ses autres raisons (deux dépendances, permission INTERNET seule, tests
    d'accessibilité automatiques) ; la matrice de M1 (`decision/matrix-mobile.md`) n'est pas renotée, elle reste la
    trace de ce que nous savions alors.
- **Neutres :**
  - si l'équipe sert le produit en HTTPS (ADR 0028), il suffit de retirer l'exception locale pour passer à l'option
    « `https://` obligatoire ».

## Sources

- Retrait du contrôle côté Dart : flutter/engine#25299 et commit `d968304` du SDK Dart (avril 2021). L'issue
  flutter/flutter#72723, fermée le 27/04/2021, en garde la discussion et l'essai qui le confirme sur Android et iOS.
- Flutter, [Insecure HTTP connections are disabled by default on iOS and Android](https://docs.flutter.dev/release/breaking-changes/network-policy-ios-android) :
  **attention, page trompeuse.** Son résumé présente encore le contrôle comme actif, et son calendrier n'indique que
  « Reverted in version: 2.2.0 (proposed) ». Seule sa note « Important » dit qu'aucune règle ne s'applique à une
  socket ouverte par Dart. La preuve de cet ADR ne repose pas sur cette page.
- Android, [Network security configuration](https://developer.android.com/privacy-and-security/security-config) :
  trafic en clair refusé par défaut à partir de l'API 28.
