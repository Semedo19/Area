# 0016. Liaison OAuth2 d'un service terminée par le client, avec sa session

- **Statut :** Accepté le 2026-12-08 (#163) ; précisé par l'ADR 0019 : une Subscription Discord ne garde aucun jeton ;
  repris par l'ADR 0029 pour la connexion OIDC, avec un secret qui lie le `state` au client, faute de session à
  présenter
- **Date :** 2026-12-07
- **Décideurs :** Lucas (proposition, contrat v0), à valider par Orion (ADR 0008, serveur), Guillaume (client web) et
  Thiago (connecteurs)
- **Pourquoi un ADR :** cette décision modifie le flux OAuth2 de l'ADR 0008, ferme une faille qui relierait le compte
  tiers d'une personne au compte AREA d'une autre, et ajoute un endpoint et un écran de retour aux deux clients.
  La changer après le MVP changerait le contrat et les deux clients.

## Contexte

- ADR 0008 : l'API mène le flux OAuth2 (`state` contre le CSRF, PKCE quand le service l'accepte), **reçoit le
  callback**, puis transmet le code aux connecteurs, qui l'échangent et chiffrent les jetons. Aucun jeton ne sort des
  connecteurs.
- Le callback est une redirection du navigateur, depuis le site du fournisseur. Il n'a pas de session :
  - sur le web, le cookie de session est `SameSite=Strict` (ADR 0008). Un navigateur ne l'envoie pas sur une
    navigation qui vient d'un autre site, même de premier niveau ;
  - le mobile porte sa session dans l'en-tête `Authorization`, que le navigateur ouvert pour le consentement n'a pas.
- Le callback ne peut donc retrouver l'utilisateur que par `state`. Or `state` prouve que le flux a été lancé par un
  utilisateur d'AREA, pas que le navigateur qui revient est le sien.
- Attaque, si le callback termine la liaison :
  1. l'attaquant, connecté à son compte AREA, lance la liaison de Gmail et récupère l'adresse de consentement ;
  2. il l'envoie à sa victime, qui voit l'écran de consentement de Google au nom d'AREA, et accepte ;
  3. le callback retrouve le compte de l'attaquant par `state`, et y enregistre les jetons de la victime ;
  4. les workflows de l'attaquant lisent les mails de la victime.
- Le contrat v0 (#32) décrit ce flux pour les deux clients.

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| A. Le callback termine la liaison (lecture littérale de l'ADR 0008) | un seul aller-retour ; aucun écran de retour dans les clients | la faille ci-dessus : `state` seul ne lie pas le navigateur à l'utilisateur |
| **B. Le callback redirige vers le client, qui termine avec sa session** | l'utilisateur qui termine est prouvé par sa propre session, sur le web comme sur le mobile ; aucun cookie de plus | un endpoint de plus ; chaque client a une page de retour qui appelle l'API |
| C. Un cookie de flux, `SameSite=Lax`, posé à l'ouverture du flux et vérifié au callback | la liaison reste terminée au callback | ne marche que sur le web : le navigateur ouvert par l'application mobile n'a pas ce cookie, et le mobile resterait exposé |

## Décision

> Le callback OAuth2 **ne relie rien** : il redirige vers le client avec `state` et `code`. Le client termine la
> liaison par `POST /subscriptions/{service}/complete`, **avec sa propre session**. L'API vérifie que `state` a été
> ouvert par cet utilisateur, pour ce service, et n'a pas servi, puis transmet le code aux connecteurs.

### Déroulé

1. `POST /subscriptions/{service}/authorize`, avec la session : l'API crée un `state` lié à l'utilisateur et au
   service, à usage unique et de courte durée, garde le vérificateur PKCE, et renvoie l'adresse de consentement. Le
   client précise s'il est `web` ou `mobile`.
2. Le client ouvre cette adresse dans le navigateur ; l'utilisateur accepte ou refuse.
3. `GET /subscriptions/{service}/callback?state=…&code=…`, sans session : l'API ne fait que rediriger (`302`) vers
   l'adresse fixe du client choisi, prise dans sa configuration. Le résultat passe dans le **fragment** de l'adresse
   (`#service=…&state=…&code=…`, ou `#service=…&error=…` si l'accès est refusé), jamais dans la query : un navigateur
   n'envoie le fragment ni au serveur qui sert le client, ni dans l'en-tête `Referer`. Le client le lit, puis
   l'efface de l'adresse (`history.replaceState`). L'API ne relaie que les codes `error` standard d'OAuth2, et le
   client les affiche comme des données, jamais comme du HTML. Un `state` inconnu répond `400` sans redirection,
   faute de client connu.
4. `POST /subscriptions/{service}/complete {state, code}`, avec la session : l'API refuse un `state` ouvert par un
   autre utilisateur, pour un autre service, expiré ou déjà utilisé (`invalid_oauth_state`). Sinon, elle le consomme
   et transmet le code et le vérificateur PKCE aux connecteurs, qui l'échangent et chiffrent les jetons comme dans
   l'ADR 0008 (pour Discord, ils ne gardent que le serveur relié : ADR 0019). La réponse est la Subscription, sans
   jeton.

Un client **sans session** au retour, sur le web par exemple après une expiration, abandonne : il invite
l'utilisateur à se connecter, puis à relier le service à nouveau. Il ne garde ni `state` ni `code` en attendant la
connexion, et le `state` expire seul.

Le reste de l'ADR 0008 ne change pas : Subscription par service, renouvellement sous verrou, état « à reconnecter ».
Reconnecter une Subscription suit le même déroulé.

### Pourquoi c'est sûr

- Dans l'attaque ci-dessus, la victime revient sur le client avec le `state` de l'attaquant. Si elle est connectée,
  `complete` part avec **sa** session et l'API le refuse : ce `state` appartient à un autre utilisateur. Si elle ne
  l'est pas, rien n'est appelé. Les jetons ne sont jamais enregistrés.
- Le `code` qui passe par le client ne suffit pas seul : l'échanger demande le secret client, que seuls les
  connecteurs ont, le vérificateur PKCE gardé par l'API, et un `state` de l'utilisateur. Une autre application qui
  intercepterait le retour vers le mobile n'obtient rien d'utilisable.
- Les adresses de retour sont fixées par la configuration du serveur : le client ne choisit que `web` ou `mobile`,
  jamais une URL. Le callback ne peut pas servir de redirection ouverte.

### ADR modifiés

- **ADR 0008, modifié** sur un point : l'API reçoit toujours le callback, mais c'est `complete` qui transmet le code
  aux connecteurs, après avoir vérifié la session. Son statut renvoie vers cet ADR.
- **ADR 0005, modifié** sur la phrase qui résume ce flux : le retour OAuth2 redirige vers le client, qui termine la
  liaison. Son statut renvoie vers cet ADR.

### Raisons qui ont tranché

- **Aucun compte tiers ne finit dans le compte d'un autre** : la preuve de l'utilisateur est sa session, pas une
  valeur passée dans une URL.
- **Même règle pour les deux clients** : l'option C laisserait le mobile exposé.
- **Rien de nouveau à sécuriser** : ni cookie de flux, ni adresse de retour fournie par le client.

### Preuve

Pas de PoC dédié : la décision ne lève pas d'incertitude technique, elle déplace une étape du flux. Le contrat v0
(#32) la décrit (`authorize`, `callback`, `complete`) : il passe le lint Redocly, et le serveur Go, le client Angular
et le client Dart générés compilent. Le test du refus d'un `state` d'un autre utilisateur relève de l'abonnement
OAuth2 générique côté serveur (#39).

Option écartée, pour ce projet :
- **A** : elle conviendrait si le callback pouvait lire la session, par exemple avec un cookie `SameSite=Lax` et sans
  client mobile. Ici, aucun des deux clients ne la lui donne.
- **C** : elle conviendrait à une application web seule. Le mobile, que le sujet impose, ne porte pas ce cookie.

## Conséquences

- **Positives :**
  - la liaison d'un service se termine toujours sous la session de l'utilisateur qui l'a lancée ;
  - même flux sur le web et le mobile, sans cookie supplémentaire ;
  - le callback ne fait plus d'appel aux connecteurs : il répond vite, et une panne des connecteurs s'affiche dans le
    client (`503`), pas sur une page d'erreur du serveur.
- **Négatives :**
  - **un endpoint de plus** dans le contrat et dans le serveur (`complete`), avec ses tests ;
  - **une page de retour dans chaque client**, qui lit `state` et `code` et appelle `complete`. Sur le mobile, c'est
    un lien d'application, si le mobile relie ou reconnecte des services ; sur le web, l'écran des services (#59) ;
  - **le `code` passe par le client**. Seul, il est inutilisable (PKCE, secret client, `state` lié à l'utilisateur).
    Il voyage dans le fragment, que ni les logs du serveur web ni l'en-tête `Referer` ne reçoivent, et le client
    l'efface de l'adresse ; il peut rester dans l'historique du navigateur jusqu'à cet effacement ;
  - **si l'utilisateur ferme le client avant `complete`, ou revient sans session**, la liaison n'est pas faite et le
    `state` expire. Il doit relancer la liaison.
- **Neutres :**
  - durée de vie du `state` et adresses de retour des clients : configuration du serveur ;
  - la connexion OIDC a le même problème si elle se termine au callback : l'ADR 0029 reprend ce modèle, et lie en
    plus le `state` au client qui a lancé le flux, puisqu'une connexion n'a pas de session à présenter.
