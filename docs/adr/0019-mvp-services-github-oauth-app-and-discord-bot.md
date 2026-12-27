# 0019. Services du MVP : OAuth App GitHub limitée à `public_repo`, bot Discord commun

- **Statut :** Accepté le 2026-12-09 (#180) ; précisé par #210 : le jeton GitHub n'est sans expiration que pour une
  OAuth App créée avant le 5 janvier 2027, avec *Expire user access tokens* décochée (§ GitHub, « Le jeton n'expire
  pas »)
- **Date :** 2026-12-09
- **Décideurs :** Lucas (proposition, #26), à valider par Orion (abonnement OAuth2 #39, SEC-CRYPTO), Thiago
  (REAction Discord #52) et Guillaume (écran des services #59)
- **Pourquoi un ADR :** ce choix fixe les droits que l'application obtient sur le compte GitHub de chaque
  utilisateur, ce qu'un jeton volé permettrait, et la façon dont un utilisateur relie Discord. Le changer après le MVP
  obligerait chaque utilisateur à relier ses services à nouveau, et changerait les paramètres des nœuds.
- **Relations :** cet ADR **tranche deux points laissés ouverts** par l'ADR 0008 (OAuth App ou GitHub App) et l'ADR 0012
  (forme d'abonnement de Discord). Il **précise l'ADR 0016** : pour Discord, les connecteurs échangent le code mais ne
  gardent aucun jeton, seulement le serveur relié.

## Contexte

- Le workflow du MVP (ADR 0007) : une issue GitHub ouverte, une condition sur ses labels, puis un message Discord et
  un commentaire sur l'issue. Il ne touche qu'à GitHub et à Discord.
- `planning/services-actions-reactions.md` laisse deux questions ouvertes :
  - n° 2 : GitHub, OAuth App ou GitHub App ? ;
  - n° 4 : Discord, comment un utilisateur « s'abonne »-t-il à un bot commun ?
- ADR 0008 : une Subscription par utilisateur et par service. Les jetons sont chiffrés au repos, seuls les
  connecteurs les déchiffrent (ADR 0005, SEC-CRYPTO). Un refus définitif d'un jeton met la Subscription « à
  reconnecter ». ADR 0016 : la liaison passe par `authorize`, `callback` puis `complete`, avec la session du client.
- ADR 0012 : chaque service déclare sa forme d'abonnement dans `about.json`, `oauth2` ou `none`.
- Seuil du sujet : au moins la moitié des services via OAuth2. GitHub, Gmail, Calendar et Spotify en font 4, pour 3
  demandés : Discord n'a pas besoin d'y compter.
- Droits GitHub ([scopes des OAuth Apps](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps)) :
  `repo` donne un accès complet aux dépôts publics **et privés** ; `public_repo` limite l'accès aux dépôts publics,
  en lecture et en écriture.
- Il reste 5 jours avant le MVP, et l'abonnement OAuth2 générique (#39) n'existe pas encore.

## Options envisagées

### GitHub

| Option | Pour | Contre |
| ------ | ---- | ------ |
| OAuth App, scope `repo` | un clic pour l'utilisateur ; jeton sans expiration ; tous ses dépôts, privés compris | un jeton volé ouvre tous les dépôts privés de l'utilisateur, en écriture |
| **OAuth App, scope `public_repo`** | un clic ; jeton sans expiration ; aucun accès aux dépôts privés | un dépôt privé ne peut pas servir ; un jeton volé écrit encore dans tous ses dépôts publics |
| GitHub App | droits précis (« issues », rien d'autre), dépôt par dépôt | une installation en plus du consentement ; deux sortes de jetons (installation et utilisateur), des jetons d'utilisateur valables 8 h à renouveler ; un parcours que #39 et #59 ne prévoient pas |

### Discord

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Bot commun, ajouté au serveur de l'utilisateur par OAuth2** | l'utilisateur clique sur « Ajouter à mon serveur », puis choisit un salon ; Discord n'accepte cet ajout que d'un membre qui a la permission « Gérer le serveur » ; un seul secret, le jeton du bot ; le même bot peut lire les messages pour une future Action | l'application doit vérifier qu'un salon appartient bien au serveur relié par l'utilisateur |
| Webhook de salon, URL collée par l'utilisateur | aucun bot à gérer ; l'URL désigne déjà le salon | l'utilisateur crée le webhook dans les réglages de Discord et colle une URL ; cette URL est un secret de plus à chiffrer ; un webhook ne sait qu'envoyer, aucune Action possible |
| Bot commun, invité par un lien simple, serveur et salon saisis à la main (`none`) | aucun flux OAuth2 | rien ne prouve que l'utilisateur gère ce serveur : n'importe qui ferait parler notre bot dans un serveur où il est présent |

## Décision

> GitHub passe par une **OAuth App** qui ne demande que le scope **`public_repo`**. Discord passe par un **bot
> commun** à l'application, que l'utilisateur **ajoute à son serveur** par le flux OAuth2 de l'ADR 0016. Le jeton du
> bot vient de l'environnement ; la Subscription Discord retient le serveur relié, et aucun jeton d'utilisateur.

### GitHub

- `about.json` : `subscription: oauth2`. La liaison suit l'ADR 0016 et l'abonnement générique (#39).
- Scope demandé : `public_repo`, et rien d'autre. Il couvre la lecture des issues et leur commentaire sur un dépôt
  public, ce dont les nœuds du MVP ont besoin (#50, #51).
- Le jeton n'expire pas : pas de renouvellement, et pas de scope `offline_access`. GitHub le révoque s'il n'a pas
  servi depuis un an, ou si l'utilisateur retire l'accès ; un `401` met alors la Subscription « à reconnecter »
  (ADR 0008).
  - **Seulement pour une app créée avant le 5 janvier 2027, avec *Expire user access tokens* décochée** (#210).
    L'option est [cochée par défaut](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app)
    à la création : une app qui la garde a déjà des jetons de 8 h. D'après le
    [changelog GitHub du 04/12/2026](https://blog.github.com/changelog/2026-12-04-require-expiring-user-tokens-for-new-github-apps-and-oauth-apps-ga-ga/),
    une OAuth App enregistrée à partir du 5 janvier 2027 n'a plus cette option : ses jetons d'accès durent 8 h, et
    son jeton de renouvellement expire après 6 mois sans usage.
  - L'app de l'équipe, créée avant avec l'option décochée, n'est pas concernée tant qu'elle n'est pas recréée. Pour la
    changer de propriétaire, il faut la **transférer** (README). Nous n'avons rien trouvé chez GitHub sur une app
    transférée après cette date : qu'elle garde ses jetons sans expiration est notre déduction.
  - Une app aux jetons qui expirent marche quand même : GitHub renvoie alors un jeton de renouvellement, et les
    connecteurs renouvellent le jeton d'accès quand il arrive à expiration ou que GitHub le refuse, comme pour tout
    service qui en donne un (ADR 0008, #271). Un jeton de renouvellement refusé, par exemple après 6 mois sans usage,
    met la Subscription « à reconnecter ».
- Un dépôt privé renvoie `404` avec ce scope : le nœud échoue, et le message dit que seuls les dépôts publics sont
  pris en charge.
- Le dépôt de démo est un dépôt **personnel**. Une organisation active par défaut les restrictions d'accès des OAuth
  Apps : tant qu'elle n'a pas approuvé la nôtre, la documentation de GitHub ne dit pas si commenter une issue de ses
  dépôts publics est permis. #51 l'a vérifié sur un dépôt personnel (§ Preuve) ; #217 le vérifie sur un dépôt
  d'organisation sans approbation.

### Discord

- Un seul bot pour toute l'application. Son jeton est lu dans l'environnement par les connecteurs seuls
  (`DISCORD_BOT_TOKEN`, SYS-SECRETS) : il n'est jamais en base, ni dans une réponse, ni dans un log.
- `about.json` : `subscription: oauth2`. Le flux est celui de l'ADR 0016, avec le scope `bot`, `response_type=code`
  et les permissions **voir les salons**, **envoyer des messages** et **lire l'historique des messages**. L'application
  active aussi l'intent privilégié **Message Content**, sans quoi le contenu des messages lus est vide. Les deux
  derniers servent l'Action « nouveau message » (#85, M3), pas le MVP : ils sont demandés dès maintenant, parce qu'une
  permission ajoutée plus tard obligerait chaque utilisateur à ajouter le bot une seconde fois à son serveur.
- Les connecteurs échangent le code. La réponse de Discord contient l'objet `guild` du serveur où le bot a été ajouté
  ([Advanced Bot Authorization](https://docs.discord.com/developers/topics/oauth2)) : c'est **lui** qui fait foi, jamais
  le paramètre `guild_id` du retour, que Discord présente comme une simple indication. La Subscription retient l'id
  de ce serveur. Le jeton d'utilisateur reçu n'est pas gardé.
- Une Subscription par utilisateur et par service (ADR 0008) : un utilisateur relie **un** serveur Discord. Le
  relier à nouveau remplace le serveur ; le bot quitte alors l'ancien, si aucun autre utilisateur ne l'a relié.
- `discord.send_message` et `discord.message_posted` prennent un `channel` (id de salon). Avant d'envoyer, et à chaque
  interrogation, les connecteurs vérifient que ce salon appartient au serveur de la Subscription de l'utilisateur
  (`GET /channels/{id}`, champ `guild_id`). Sinon, ou si le salon n'existe pas, le nœud échoue en `invalid_params`,
  définitif. Sans ce contrôle, un utilisateur ferait parler le bot dans le serveur d'un autre, ou en lirait les
  messages. Un salon ne change jamais de serveur : le résultat peut être gardé en cache, ce qui retire cet appel des
  envois et des interrogations suivants.
- Un bot retiré du serveur rend les envois impossibles : la Subscription passe « à reconnecter », comme un jeton
  révoqué (ADR 0008). Un salon où le bot n'a pas le droit d'écrire, lui, ne fait échouer que le nœud : le serveur
  reste relié. Discord répond `403` dans les deux cas, sur le salon comme à l'envoi (`50001` *Missing Access*,
  `50013` *Missing Permissions*). Sur un `403`, les connecteurs lisent donc le serveur (`GET /guilds/{guild_id}`) :
  - refusé (`403` ou `404`) : le bot n'y est plus, la Subscription passe « à reconnecter » ;
  - accepté : le bot y est, mais pas avec les droits voulus sur ce salon, le nœud échoue en `forbidden`, définitif.
- Supprimer la Subscription, ou le compte (SEC-GDPR), fait quitter au bot le serveur relié, si aucun autre
  utilisateur ne l'a relié : sans jeton d'utilisateur à révoquer, c'est ce départ qui retire l'accès.

### Raisons qui ont tranché

- **Le plus simple pour l'utilisateur** : un clic d'autorisation pour GitHub, un ajout de bot pour Discord, aucune
  URL à copier.
- **Le plus simple pour nous à 5 jours du MVP** : les deux passent par le même flux OAuth2 (#39), sans
  renouvellement de jeton pour GitHub et sans jeton d'utilisateur pour Discord.
- **Un accès limité à ce que le produit montre** : le scope `public_repo` exclut les dépôts privés, que ni le MVP ni
  la démo n'utilisent.
- **Discord prouvé par Discord** : le serveur relié vient de la réponse de Discord, et chaque envoi est vérifié
  contre lui.

### Preuve

Pas de PoC : la décision choisit entre des mécanismes documentés par GitHub et Discord. Deux points de la
documentation ne sont pas explicites, et sont vérifiés dans les tickets qui les mettent en œuvre, sur un dépôt et un
salon de test :
- le commentaire d'une issue avec le seul scope `public_repo` (#51). S'il est refusé, nous revenons ici avant de
  passer à `repo` ;
  - **dépôt personnel : accepté** le 12/12/2026. Jeton obtenu par le flux web de l'OAuth App, sans expiration, avec le
    seul scope `public_repo` ; `github.issue_opened` a trouvé l'issue de test, puis `github.comment_issue` a posté
    [ce commentaire](https://github.com/Zerrias0/Test-Area/issues/1#issuecomment-7650711743), avec des key paths
    substitués. Le programme d'essai n'est pas gardé ; une fois le workflow du MVP en place (#70), le rejouer revient
    à relier GitHub, ouvrir une issue sur un dépôt public et laisser le workflow la commenter ;
  - **dépôt d'organisation sans approbation de l'OAuth App : à vérifier** (#217) ;
- l'envoi d'un message par l'API HTTP avec un bot qui n'a jamais ouvert de connexion Gateway (#52). S'il faut une
  connexion préalable, les connecteurs l'ouvrent une fois au démarrage.

Options écartées, pour ce projet :
- **OAuth App avec `repo`** : elle conviendrait si les utilisateurs branchaient des dépôts privés. Ni le MVP ni la
  démo n'en ont besoin, et elle donnerait accès à tout le code privé de l'utilisateur.
- **GitHub App** : la plus fine en droits, et celle à retenir si les dépôts privés deviennent nécessaires. Elle
  demande un parcours d'installation et deux sortes de jetons, que nous ne pouvons pas faire et tester avant le MVP.
- **Webhook de salon** : il conviendrait si Discord ne servait qu'à envoyer. Il ferait copier une URL secrète à
  l'utilisateur, et empêcherait toute Action Discord.
- **Bot sans flux OAuth2** : rien ne relierait le serveur à l'utilisateur qui le déclare. Le flux OAuth2 le prouve,
  parce que Discord n'y laisse ajouter le bot qu'à un membre qui peut « Gérer le serveur ».

## Conséquences

- **Positives :**
  - GitHub et Discord se relient par le même flux OAuth2, et la même page de retour dans les clients (ADR 0016) ;
  - aucun accès aux dépôts privés des utilisateurs, et aucun renouvellement de jeton GitHub, pour une app
    créée avant le 5 janvier 2027, avec *Expire user access tokens* décochée ;
  - un seul secret Discord, celui du bot, géré comme les autres secrets de l'application ;
  - la valeur `oauth2` existe déjà dans `about.json` (ADR 0012) : pas de nouvelle forme d'abonnement.
- **Négatives :**
  - **pas de dépôt privé** : un utilisateur qui en choisit un voit son nœud échouer. Il faudra le dire dans le
    builder et la doc ;
  - **`public_repo` reste large** : il donne l'écriture sur tout le code des dépôts publics de l'utilisateur, pas
    seulement sur les issues. Le chiffrement des jetons (SEC-CRYPTO) en limite le risque, il ne le supprime pas ;
  - **un seul serveur Discord par utilisateur** ;
  - **le bot lit plus que ce que le MVP utilise** : l'historique et le contenu des messages de chaque salon qu'il
    voit, pour une Action qui n'arrive qu'à M3. Depuis #85, les connecteurs ne lisent que les salons surveillés par un
    workflow, mais un jeton du bot volé donne accès à tous ces messages. Au-delà de 100 serveurs, Discord
    demande en plus une vérification de l'application pour garder l'intent Message Content ;
  - **l'accès au serveur n'est vérifié qu'à la liaison** : Discord exige « Gérer le serveur » pour ajouter le bot, puis
    plus rien. Un utilisateur qui perd ce droit, ou quitte le serveur, peut encore y envoyer des messages, et surtout
    en lire les nouveaux (#85), tant que le bot y reste et que sa Subscription existe ;
  - **l'app GitHub de l'équipe ne doit pas être recréée** après le 5 janvier 2027 : pour la passer dans une
    organisation, il faut la transférer. Une app recréée aurait des jetons de 8 h, que les connecteurs renouvellent
    (#271), mais ce renouvellement n'a pas encore été essayé contre GitHub, et une Subscription inutilisée pendant
    6 mois serait à reconnecter ;
  - **une organisation GitHub doit approuver l'OAuth App** avant que ses dépôts servent, si elle garde les
    restrictions d'accès par défaut ;
  - **un contrôle de plus à chaque envoi et à chaque interrogation Discord** : un appel pour lire le salon, tant
    qu'il n'est pas en cache, un autre pour lire le serveur après un refus, et une règle de sécurité à tester ;
  - **le jeton du bot est partagé** : s'il fuit, il donne la parole au bot dans tous les serveurs des utilisateurs.
    Il faut savoir le révoquer et le remplacer vite (SYS-SECRETS) ;
  - **sans liste des salons dans le builder**, l'utilisateur saisit un id de salon au MVP (ADR 0012 laisse les
    listes dynamiques hors du catalogue).
- **Neutres :**
  - la REAction Discord (#52) envoie avec le jeton du bot, et non par webhook : son titre change ;
  - la Subscription Discord porte un id de serveur et aucun jeton : le schéma des Subscriptions (#30) doit
    l'accepter ;
  - le contrat définit `needs_reconnect` par « le fournisseur a refusé le jeton » : une Subscription Discord, sans
    jeton, y passe quand le bot a quitté le serveur. La définition est à élargir dans une PR de contrat ;
  - `DISCORD_BOT_TOKEN`, l'id et le secret client des deux applications rejoignent `.env.example` (#31) ;
  - l'Action Discord « nouveau message » (#85) se rattache à une surveillance par la Subscription Discord de
    l'utilisateur, qui retient son serveur (ADR 0010) ;
  - les apps GitHub et Discord appartiennent à un compte de l'équipe, à nommer dans le README (#56).
