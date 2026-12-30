# 0029. Connexion OIDC terminée par le client qui l'a lancée

- **Statut :** Accepté le 2026-12-22 (#279) ; complété par l'ADR 0030 : un compte créé par OIDC est confirmé dès sa
  création, et par l'ADR 0032 : limite des appels par adresse ; modifié par l'ADR 0034 sur un point : l'adresse d'un
  compte jamais confirmé n'est plus refusée, l'identité reprend ce compte ; rattachement à un compte déjà connecté tranché
  par l'ADR 0034
- **Date :** 2026-12-21 ; complété le 2026-12-22 : une adresse e-mail non vérifiée par le fournisseur est refusée (#284)
- **Décideurs :** Orion (proposition et choix, #80), à valider par Guillaume (client web, #95), Lucas (client mobile,
  #99) et Thiago (base)
- **Pourquoi un ADR :** l'ADR 0016 laisse ce choix à #80 (« la connexion OIDC (#80) a le même problème si elle se
  termine au callback ; son ticket choisit le même modèle ou un autre, par un ADR »). Le choix fixe quatre opérations
  du contrat, une page de retour dans chaque client et la façon dont la session OIDC arrive au mobile, laissée ouverte
  par l'ADR 0008 (« remise de la session OIDC au client mobile : #80 et #99 »). Il ferme aussi une faille propre à la
  connexion, que l'ADR 0016 ne couvre pas.
- **Relations :** cet ADR **tranche deux points laissés ouverts** par l'ADR 0008 (fin du flux OIDC, remise de la
  session au mobile), et le **modifie** sur un point : une adresse que le fournisseur n'a pas vérifiée est refusée,
  au lieu de créer un compte à confirmer (#79). Il **reprend le modèle** de l'ADR 0016, complété d'une liaison au client. Il **précise**
  l'ADR 0005 : l'API parle elle-même au fournisseur d'identité, et n'en garde aucun jeton. Il applique l'ADR 0026 :
  l'entrée `oidc` de `/health` vérifie le fournisseur une fois configuré.

## Contexte

- ADR 0008 : la connexion externe passe par Google en OIDC. Le serveur mène le flux pour les deux clients (code
  d'autorisation avec PKCE, `state` et `nonce`), vérifie la signature du jeton d'identité, son émetteur, son audience,
  son expiration et le `nonce`. Les clients n'ont jamais de secret Google. Une identité est rattachée par son couple
  (émetteur, `sub`), jamais par l'e-mail ; une identité inconnue dont l'e-mail est pris est refusée
  (`email_already_registered`).
- Le callback est une redirection du navigateur depuis Google. Comme pour l'ADR 0016, il n'a pas de session : le
  cookie `SameSite=Strict` n'est pas envoyé au retour d'un autre site, et le navigateur ouvert par le mobile n'a pas
  son en-tête `Authorization`. Pour une connexion, c'est normal : l'utilisateur n'en a pas encore.
- L'ADR 0016 se protège en demandant au client de terminer **avec sa session** : la session prouve l'utilisateur. Une
  connexion n'a pas de session à présenter. Si le client termine avec le seul `state` et le seul `code`, rien ne prouve
  que le navigateur qui revient est celui qui a lancé le flux.
- Attaque, dite *login CSRF*, si rien d'autre n'est vérifié :
  1. l'attaquant lance la connexion OIDC, s'identifie chez Google avec **son** compte, et s'arrête sur l'adresse de
     retour du client, qui porte son `state` et son `code` ;
  2. il envoie cette adresse à sa victime, qui l'ouvre ;
  3. la page de retour termine la connexion : le navigateur de la victime est connecté au compte AREA de l'attaquant ;
  4. la victime, qui croit être chez elle, relie Gmail : l'ADR 0016 l'accepte, puisque le `state` de la liaison
     appartient bien à la session en cours. Les workflows de l'attaquant lisent les mails de la victime.
- Les clients ont déjà une page de retour pour la liaison des services (`<adresse du web>/subscriptions/callback`,
  `eu.area.mobile://subscriptions/callback`). Toutes les routes de l'API sont servies sous `/api` (ADR 0006) ; le
  cookie de session a `Path=/api`.
- ADR 0026 : l'entrée `oidc` de `/health` vérifie le document de découverte du fournisseur, requise une fois OIDC
  configuré, `not_configured` tant que #80 n'est pas fait. Chaque vérification est coupée à 300 ms, son résultat est
  gardé 2 secondes, et le healthcheck du compose appelle l'endpoint toutes les 30 s, en acceptant `200` comme `503`.

## Options envisagées

### Fin du flux

| Option | Pour | Contre |
| ------ | ---- | ------ |
| A. Modèle de l'ADR 0016 seul : le callback redirige, le client termine avec `state` et `code` | même flux que la liaison des services | le login CSRF ci-dessus : rien ne lie le `state` au navigateur qui revient |
| **B. Modèle de l'ADR 0016, et `state` lié au client qui a lancé le flux** | ferme le login CSRF sur le web et le mobile ; même redirection et mêmes pages de retour que la liaison des services | un secret de plus à porter par chaque client, et une opération de plus |
| C. Le callback connecte le web, vérifié par un cookie de flux `SameSite=Lax` ; le mobile reçoit un code à usage unique à échanger contre un jeton | un aller-retour de moins sur le web | deux flux différents à écrire et à tester ; le callback appelle Google et peut échouer sur une page de l'API au lieu de l'écran du client |

### Transport du secret de liaison sur le web

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Cookie `HttpOnly`, posé par l'API au lancement** | le JavaScript du web ne le voit jamais ; une faille XSS ne peut pas l'envoyer ailleurs | un cookie de plus à décrire dans le contrat |
| Corps de la réponse, gardé en `sessionStorage` comme sur le mobile | un seul mécanisme pour les deux clients | une XSS sur la page de retour lit le secret et le `code`, les envoie à l'attaquant, qui termine la connexion depuis sa machine et obtient la session de la victime |

## Décision

> La connexion OIDC suit le modèle de l'ADR 0016 : le callback **ne connecte personne**, il redirige vers le client
> avec `state` et `code`, et le client termine. En plus, chaque `state` est **lié au client qui a lancé le flux** par
> un secret tiré par l'API : un **cookie `HttpOnly`** sur le web, une valeur du **corps de la réponse** sur le mobile.
> L'API ne termine que si ce secret accompagne le `state`. Le web reçoit alors la session dans son cookie, le mobile
> dans le corps de la réponse, comme pour une connexion par mot de passe.

### Déroulé

Les chemins sont ceux du contrat, servis sous `/api` (ADR 0006).

1. `POST /api/auth/oidc/authorize {client}`, sans session (`client` vaut `web` ou `mobile`). L'API tire le `state`, le
   `nonce`, le vérificateur PKCE et le secret de liaison, chacun de 32 octets aléatoires. Elle garde, pour 10 minutes
   et un seul usage, l'empreinte SHA-256 du `state` et celle du secret, le `nonce`, le vérificateur et le client. Elle
   répond l'adresse de consentement du fournisseur (scopes `openid email profile`, `code_challenge` S256, `nonce`),
   et :
   - au web, le secret dans le cookie
     `area_oidc=<secret>; Path=/api/auth/oidc; Max-Age=600; HttpOnly; Secure; SameSite=Strict`. Comme
     `POST /auth/session`, l'opération exige un en-tête `Origin` autorisé ;
   - au mobile, le secret dans le corps (`binding`), que l'application garde en mémoire jusqu'au retour.
2. Le client ouvre l'adresse dans le navigateur ; l'utilisateur s'identifie chez Google.
3. `GET /api/auth/oidc/callback?state=…&code=…`, sans session. L'API ne consomme rien et n'appelle pas Google : elle
   redirige (`302`) vers l'adresse fixe du client enregistré avec ce `state`, résultat dans le **fragment**, comme
   pour l'ADR 0016 :
   - web : `<adresse du web>/login/callback#state=…&code=…` ;
   - mobile : `eu.area.mobile://auth/callback#state=…&code=…`.

   Un refus chez Google donne `#error=…`, limité aux codes standard d'OAuth2. Un `state` inconnu ou expiré répond
   `400 invalid_oauth_state`, sans redirection.
4. Le client termine :
   - web : `POST /api/auth/oidc/session {state, code}`, `Origin` autorisé, cookie `area_oidc` envoyé par le
     navigateur (même origine, `Path` couvert). Réponse `204`, session dans le cookie `area_session`, comme
     `POST /auth/session`. Une session que le navigateur avait déjà est supprimée, comme à une connexion par mot de
     passe ;
   - mobile : `POST /api/auth/oidc/token {state, code, binding}`. Réponse `200 {token}`, comme `POST /auth/token`.
5. L'API consomme le `state` **seulement si** le client et le secret correspondent, puis échange le `code` avec le
   vérificateur PKCE et son secret client. Elle vérifie le jeton d'identité : signature par les clés publiées du
   fournisseur, émetteur, audience (son identifiant client), expiration, et `nonce` égal à celui du `state`. Elle
   exige un `email` que le fournisseur a vérifié (`email_verified` à `true`), voir « Adresse d'une autre personne ».
   Puis, selon l'ADR 0008 :
   - identité (émetteur, `sub`) connue : session sur son compte ;
   - identité inconnue, e-mail libre : compte créé sans mot de passe, identité rattachée, session ouverte ;
   - identité inconnue, e-mail d'un compte jamais confirmé : l'identité reprend ce compte, sans son mot de passe
     (ADR 0034) ;
   - identité inconnue, e-mail d'un compte confirmé : `409 email_already_registered`. Relier Google à ce compte depuis
     ses paramètres : ADR 0034.

   Le jeton d'accès et le jeton d'identité de Google sont jetés après la vérification : l'API n'en garde aucun.

### Erreurs

| Cas | Réponse |
| --- | ------- |
| `state` inconnu, expiré, déjà utilisé, d'un autre client, ou secret absent ou différent | `400 invalid_oauth_state` |
| Google refuse le `code`, ou le jeton d'identité ne passe pas une vérification, ou n'a pas d'`email` vérifié (`email_verified` absent, faux ou qui n'est pas un booléen) | `400 oauth_exchange_failed`, la raison journalisée sans valeur secrète |
| Fournisseur injoignable, ou qui répond `5xx` (découverte, clés, échange) | `503 identity_provider_unavailable`, nouveau code |
| OIDC non configuré | `404 not_found`, sur les quatre opérations |
| E-mail d'un compte confirmé, identité inconnue | `409 email_already_registered` |

### Configuration

- `OIDC_ISSUER` (`https://accounts.google.com`), `OIDC_CLIENT_ID` et `OIDC_CLIENT_SECRET`, lues par la seule API.
  Facultatives, ensemble : absentes, l'API démarre, les opérations OIDC répondent `404` et `/health` montre `oidc` à
  `not_configured`. Une ou deux sur trois : l'API refuse de démarrer.
- Le document de découverte n'est pas lu au démarrage, mais à la première connexion, puis gardé : une panne de
  Google ne bloque pas le démarrage, seulement la connexion OIDC.
- Santé (ADR 0026) : une fois OIDC configuré, `cmd/api` donne une sonde à l'entrée `oidc` de `/health`, avec
  `Required: true`. La sonde relit le document de découverte à chaque vérification, sans passer par la copie gardée
  pour la connexion : sinon, après la première lecture, elle ne verrait plus aucune panne. Elle passe par le même
  client sortant, et le contrôleur de santé la coupe à 300 ms comme toute vérification. Sans configuration, l'entrée
  garde sa place sans sonde : `not_configured`, elle ne fait pas échouer la réponse.
- Adresse de retour à déclarer chez le fournisseur : `<API_PUBLIC_URL>/api/auth/oidc/callback`.
- Bibliothèques : `github.com/coreos/go-oidc/v3` (découverte, clés, vérification du jeton d'identité, ADR 0008) et
  `golang.org/x/oauth2`, que `go-oidc` importe déjà, pour l'échange du code. Les appels sortants passent par le client
  HTTP du serveur (`internal/outbound`), avec ses délais.

### Pourquoi c'est sûr

- **Login CSRF** : la victime revient avec le `state` de l'attaquant, mais son navigateur n'a pas le cookie
  `area_oidc` de ce `state` (ou en a un autre). L'API refuse, et ne consomme rien. Sur le mobile, un lien
  `eu.area.mobile://auth/callback` forgé arrive dans une application qui n'a pas le secret de ce `state`.
- **XSS sur le web** : le secret est `HttpOnly`. Une XSS peut appeler `POST /auth/oidc/session` depuis la page, mais
  la session arrive dans un cookie `HttpOnly` qu'elle ne lit pas : elle n'obtient rien qu'elle ne pourrait déjà faire
  depuis la page.
- **Code intercepté** : sur le mobile, une autre application qui déclare le même schéma reçoit `state` et `code`,
  mais ni le secret, gardé en mémoire par l'application, ni le vérificateur PKCE, gardé par l'API.
- **Redirection ouverte** : les adresses de retour sont fixées par la configuration du serveur, le client ne choisit
  que `web` ou `mobile`.
- **Rejeu d'un jeton d'identité** : le `nonce` est tiré pour chaque `state` et vérifié dans le jeton.
- **Adresse d'une autre personne** : un compte Google peut porter une adresse hors Gmail que son titulaire n'a pas
  confirmée. Sans `email_verified`, il créerait le compte AREA de cette adresse avant sa vraie propriétaire, qui
  recevrait `409 email_already_registered` à l'inscription, et ce compte resterait rattaché à l'identité de l'autre.
  L'ADR 0008 prévoyait un compte à confirmer par e-mail (#79) : il bloquerait l'adresse de la même façon. Une adresse
  non vérifiée est donc refusée (`400 oauth_exchange_failed`). Point soulevé par Thiago à la revue de #80.

### Raisons qui ont tranché

- **Aucun navigateur n'est connecté au compte d'un autre** : la preuve du lanceur est un secret qu'il est seul à
  avoir, pas une valeur passée dans une URL.
- **Une seule forme de retour** pour la liaison d'un service et pour la connexion : même callback qui redirige, même
  fragment, mêmes pages de retour à écrire dans chaque client.
- **Une XSS ne vole pas une session par ce flux**, ce qui garde la raison du cookie `HttpOnly` de l'ADR 0008.

### Preuve

Pas de PoC dédié : la décision ne lève pas d'incertitude technique. Le contrat décrit les quatre opérations : il
passe le lint Redocly, et le serveur Go généré compile. Les tests du serveur (#80) couvrent, contre un faux
fournisseur OIDC lancé par le test : la connexion d'une identité connue, la création d'un compte, l'e-mail déjà pris,
et chaque refus (secret absent ou différent, `state` réutilisé, `nonce`, audience ou signature fausse, adresse non
vérifiée). La connexion
de bout en bout avec Google est montrée sur l'instance de démo.

Options écartées, pour ce projet :
- **A** : elle conviendrait si une connexion forcée n'avait pas de suite. Ici, elle mène à la liaison des services du
  compte de l'attaquant.
- **C** : elle conviendrait à un client web seul. Avec le mobile, elle fait deux flux à maintenir, alors que B en
  garde un.
- **Secret dans le corps sur le web** : un seul mécanisme, au prix d'une session volable par une XSS.

## Conséquences

- **Positives :**
  - la connexion OIDC n'ouvre de session que dans le navigateur ou l'application qui l'a lancée ;
  - même callback, même fragment et mêmes pages de retour que la liaison des services ;
  - le callback n'appelle pas Google : il répond vite, et une panne du fournisseur s'affiche dans le client (`503`) ;
  - l'API ne garde aucun jeton du fournisseur d'identité.
- **Négatives :**
  - **quatre opérations de plus** dans le contrat et le serveur, et une page de retour par client (#95, #99) ;
  - **un cookie de plus sur le web**, `area_oidc`, à décrire dans le contrat. Il n'est pas effacé à la fin : il expire
    seul après 10 minutes, son `state` est déjà consommé ;
  - **une connexion à la fois par navigateur** : lancer une deuxième connexion dans un autre onglet remplace le cookie,
    et la première échoue en `invalid_oauth_state`. Il suffit de la relancer ;
  - **l'application mobile doit rester ouverte** pendant le consentement : si Android la tue, elle perd le secret et
    la connexion échoue en `invalid_oauth_state`. Le garder dans le stockage chiffré l'éviterait, au prix d'un secret
    de plus sur le disque ; non retenu ;
  - **un compte Google dont l'adresse n'est pas vérifiée ne se connecte pas par Google** : la connexion échoue en
    `400 oauth_exchange_failed`, et son titulaire passe par l'inscription avec mot de passe. Rare avec Google, qui
    vérifie les adresses Gmail et celles de Google Workspace ;
  - **un seul fournisseur à la fois** : les chemins ne portent pas de fournisseur (`/auth/oidc/…`). En ajouter un
    second changera le contrat, alors que l'ADR 0008 n'y voyait que de la configuration ;
  - **l'API parle à un tiers**, ce que l'ADR 0005 réservait aux connecteurs. Elle ne garde aucun jeton de ce tiers, et
    son secret client OIDC ne donne accès à aucune donnée d'utilisateur ;
  - **la démo OIDC dépend de Google**, comme le disait déjà l'ADR 0008 ;
  - **une panne de Google fait répondre `503` à `/api/health`**, puisque `oidc` y est requise une fois configurée,
    alors que la connexion par mot de passe marche toujours. Le healthcheck du compose accepte `503` (ADR 0026) :
    l'API reste `healthy` et continue de servir ;
  - **Google reçoit une lecture du document de découverte au moins toutes les 30 s**, par le healthcheck du compose,
    et au plus toutes les 2 secondes sous un flot d'appels (ADR 0026). Une lecture qui doit rouvrir une connexion TLS
    peut dépasser les 300 ms d'une vérification : `oidc` passerait alors en `timeout` par intermittence. À mesurer
    dans #80, avec un vrai client Google.
- **Neutres :**
  - confirmation d'un compte créé par OIDC : son adresse est toujours vérifiée par le fournisseur, il est donc
    confirmé dès sa création (ADR 0030) ;
  - rattachement d'une identité à un compte déjà connecté : ADR 0034, qui reprend ce callback avec une autre page de
    retour et ne permet pas de retirer une identité ;
  - limite des tentatives : les trois `POST` partagent 60 appels en 15 minutes par adresse (ADR 0032) ;
  - le client OAuth Google de la connexion est dans un projet Google Cloud séparé de celui de Gmail et de Calendar,
    avec les seuls scopes `openid`, `email` et `profile` (ADR 0008).

## Sources

- OpenID Foundation, [OpenID Connect Core 1.0](https://openid.net/specs/openid-connect-core-1_0.html), §3.1.2.1
  (`nonce`) et §3.1.3.7 (validation du jeton d'identité).
- IETF, [RFC 9700, OAuth 2.0 Security Best Current Practice](https://www.rfc-editor.org/rfc/rfc9700), §4.7 (CSRF et
  liaison du `state` à l'agent de l'utilisateur).
- IETF, [RFC 8252, OAuth 2.0 for Native Apps](https://www.rfc-editor.org/rfc/rfc8252), §8.1 (schémas d'URI privés
  et interception du code).
- OWASP, [Cross-Site Request Forgery Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html) :
  CSRF sur les formulaires de connexion.
