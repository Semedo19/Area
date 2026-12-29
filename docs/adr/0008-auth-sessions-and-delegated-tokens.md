# 0008. Sessions, liaison OIDC et cycle de vie des jetons délégués

- **Statut :** Accepté le 2026-12-05 (#142) ; modifié par l'ADR 0016 sur un point : le retour OAuth2 d'un service ne
  relie plus rien, le client termine la liaison avec sa propre session ; OAuth App ou GitHub App tranché par l'ADR
  0019 ; complété par l'ADR 0013 : un `401` après le renouvellement, ou sur un jeton qu'on ne peut pas renouveler, met
  aussi la Subscription « à reconnecter » ; algorithme de hachage des mots de passe tranché par l'ADR 0020 (Argon2id) ;
  chiffrement des jetons délégués au repos tranché par l'ADR 0027 (AES-256-GCM, clé des seuls connecteurs), et la
  rotation de leur clé par l'ADR 0031 ; fin du flux OIDC et remise de la session au mobile tranchées par l'ADR 0029 (le
  client termine, `state` lié au client qui a lancé le flux) ; modifié par l'ADR 0029 sur un point : une adresse que
  Google n'a pas vérifiée (`email_verified`) est refusée à la connexion OIDC, au lieu de créer un compte à confirmer ;
  confirmation des comptes locaux tranchée par l'ADR 0030 (lien à usage unique, envoyé par l'API) ; rattachement de
  Google à un compte existant tranché par l'ADR 0034 (session et mot de passe), qui réserve aussi le refus d'une adresse
  déjà prise aux comptes confirmés
- **Date :** 2026-12-04
- **Décideurs :** Orion (proposition), à valider par Thiago (base, connecteurs), Guillaume (client web) et Lucas
  (client mobile)
- **Pourquoi un ADR :** la session fixe le contrat de sécurité de l'API et ce que chaque client stocke. La liaison OIDC
  fixe le schéma des comptes. Le cycle de vie des jetons délégués décide si les hooks tournent sans utilisateur
  connecté, ou s'arrêtent en silence. Changer l'un d'eux après le MVP voudrait dire déconnecter tout le monde, ou faire
  relier chaque service à la main.

## Contexte

- Le sujet (`area-project.pdf`, « Authentication and delegated access ») exige :
  - création et confirmation de compte, connexion locale par mot de passe, et connexion par un fournisseur OIDC ;
  - accès délégué aux services par leur mécanisme d'autorisation (souvent OAuth2), avec des jetons stockés pour que
    les hooks tournent sans utilisateur connecté ;
  - une documentation de la liaison entre identités externes et comptes locaux, et du cycle de vie des jetons
    délégués.
- OIDC répond à « qui est l'utilisateur », OAuth2 à « ce que l'application peut faire pour lui ».
- ADR 0005 (proposé) : seule l'API sert les clients. Seuls les connecteurs détiennent la clé de chiffrement, échangent
  et renouvellent les jetons, et ne les renvoient jamais. Le service peut tourner en plusieurs exemplaires.
- ADR 0003 : le client web est une SPA Angular, où une faille XSS exposerait la session. ADR 0004 : client mobile en
  Flutter, sur Android.
- SEC-CRYPTO (Must) : jetons chiffrés au repos, aucun jeton dans les logs. SEC-GDPR (Should) : la suppression d'un
  compte révoque ou détruit les jetons délégués. ENG-ADMIN (Should) : un utilisateur désactivé ne peut plus se
  connecter.
- Durées de vie des jetons de nos services (`planning/services-actions-reactions.md`, §5, et
  `docs/architecture/questions/orion.md`) :

| Service | Jeton d'accès | Refresh token |
| ------- | ------------- | ------------- |
| Google (Gmail, Calendar) | 1 h | expire 7 jours après le consentement tant que l'app est en statut « Test » |
| Spotify | 1 h | expire 6 mois après le consentement, sans prolongation |
| GitHub, OAuth App | sans expiration, pour une app comme la nôtre (limite de date et d'option : ADR 0019) | aucun |
| GitHub, GitHub App | 8 h | à usage unique : chaque renouvellement invalide le précédent |

- Le choix entre OAuth App et GitHub App relève de #26 (tranché par l'ADR 0019 : OAuth App). Le refresh token à usage unique est le cas le plus strict, et
  c'est lui que le PoC reproduit.

## Options envisagées

### Session des clients

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Jeton opaque, gardé haché en base** | révocation immédiate : déconnexion, compte désactivé, compte supprimé | une lecture en base par requête |
| JWT court et refresh token | vérifié sans lire la base | une révocation n'agit qu'à l'expiration du JWT ; deux jetons et une rotation à écrire ; l'avantage « sans état » sert peu, puisque seule l'API reçoit les clients |
| JWT long seul | le plus simple | aucune vraie déconnexion : désactiver ou supprimer un compte ne coupe pas une session ouverte |

### Fournisseur OIDC

GitHub n'en fait pas partie : son OAuth ne délivre pas de jeton d'identité OIDC.

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Google** | tout le monde a un compte ; OIDC complet, avec découverte ; les seuls scopes `openid`, `email` et `profile` échappent à la validation de Google et à l'expiration à 7 jours | la démo dépend d'un tiers ; un projet Google Cloud de plus |
| Google, et Dex dans le compose pour la CI | tests sans réseau | deux configurations à maintenir |
| Keycloak dans le compose | hors ligne, aucune dépendance tierce | un conteneur Java lourd et un realm à versionner ; l'évaluateur peut juger que ce n'est pas un fournisseur externe |

### Liaison d'une identité OIDC à un compte local

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Jamais automatique par e-mail** : une identité inconnue crée un compte, sauf si l'e-mail est déjà pris | personne ne prend le contrôle d'un compte local avec une identité externe qui porte le même e-mail | l'utilisateur inscrit par mot de passe doit relier Google depuis ses paramètres |
| Rattachement automatique par e-mail vérifié | le plus fluide | la sécurité de chaque compte local repose sur la vérification d'e-mail du fournisseur |
| Pas de création par OIDC | le plus simple | impossible de s'inscrire avec Google |

### Renouvellement des jetons délégués

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **À l'usage, sous verrou de ligne** | aucun appel pour un jeton inutilisé ; un seul renouvellement à la fois, même avec plusieurs exemplaires (PoC) | le verrou reste tenu pendant l'appel au fournisseur |
| Anticipé, par une tâche périodique | jamais de renouvellement pendant un run | des appels, et du quota, pour des jetons inutilisés ; une révocation n'est pas vue plus tôt |
| Les deux | une Subscription révoquée est signalée même sans run | deux chemins de code |

### Autres choix

| Question | Retenu | Écarté, et pourquoi |
| -------- | ------ | ------------------- |
| Transport de la session web | **cookie `HttpOnly`** ; en-tête `Authorization` sur le mobile | en-tête partout : un seul schéma dans le contrat, mais le jeton serait lisible par le JavaScript, donc volable par une XSS |
| Durée d'une session | **14 jours sans activité, 30 jours au plus**, sur le web et le mobile | web 1 jour et mobile 30 jours : deux règles à tester ; 30 jours fixes : une session pourrait expirer en pleine utilisation |
| Subscriptions Google | **une par service** : Gmail et Calendar en font deux | une par fournisseur : un seul consentement, mais retirer l'accès couperait les deux services, et le modèle devrait séparer fournisseur et service |
| Refus définitif d'un jeton | **pause automatique** des workflows, reprise à la reconnexion | désactivation : l'utilisateur devrait réactiver chaque workflow ; runs en échec : du bruit et du quota consommé à chaque essai |

## Décision

> Les clients ont une **session opaque** gardée en base, portée par un **cookie `HttpOnly`** sur le web et un en-tête
> `Authorization` sur le mobile. Elle expire après **14 jours sans activité**, et au plus **30 jours** après la
> connexion. La connexion externe passe par **Google en OIDC**. Une identité externe est rattachée par son couple
> (émetteur, `sub`), **jamais automatiquement par l'e-mail**. Chaque service relié est **une Subscription**. Le service
> connecteurs renouvelle les jetons **à l'usage, sous verrou de ligne**. Un refus définitif met la Subscription **« à
> reconnecter »**, et ses workflows en pause jusqu'à la reconnexion.

### Session

- À la connexion, l'API tire 32 octets aléatoires et les remet au client. La base n'en garde que l'empreinte SHA-256 :
  une copie de la table ne donne aucune session utilisable.
- Une session est valide tant qu'elle a servi dans les 14 derniers jours, et pendant 30 jours au plus. La date de
  dernière activité est réécrite au plus une fois par heure, pour éviter une écriture à chaque requête.
- Web : cookie `HttpOnly`, `Secure` et `SameSite=Strict`. Pour toute requête qui modifie des données, l'API vérifie
  en plus que l'en-tête `Origin` appartient à une liste fixe.
- Mobile : en-tête `Authorization: Bearer`. Le jeton est rangé dans le stockage chiffré d'Android.
- Le contrat déclare les deux schémas de sécurité, `cookie` et `bearer`, sur les mêmes endpoints.
- La déconnexion supprime la session. Désactiver un compte (ENG-ADMIN) ou le supprimer (SEC-GDPR) supprime toutes ses
  sessions.

### Connexion OIDC

- Le serveur mène le flux pour les deux clients : code d'autorisation avec PKCE, `state` et `nonce`. Il vérifie la
  signature du jeton d'identité, son émetteur, son audience, son expiration et le `nonce`. Les clients n'ont jamais de
  secret Google. Le callback ne connecte personne : il redirige vers le client, qui termine avec un secret lié au
  `state` (ADR 0029).
- Client OIDC générique, configuré par la découverte du fournisseur (`go-oidc`, ADR 0001). Changer de fournisseur ne
  demande que de la configuration ; en servir deux à la fois changerait le contrat, dont les chemins ne portent pas
  de fournisseur (ADR 0029).
- Google est configuré dans un projet Google Cloud séparé de celui de Gmail et Calendar, avec les seuls scopes
  `openid`, `email` et `profile`. Ces scopes n'exigent pas la validation de l'app par Google : au plus une
  vérification de marque, si l'écran de consentement affiche un nom et un logo. L'évaluateur n'a pas à figurer parmi
  les utilisateurs de test, et l'autorisation n'expire pas après 7 jours. Le consentement ne montre que l'identité,
  jamais l'accès aux mails.

### Liaison des identités

- Une identité externe est stockée par son couple (émetteur, `sub`), unique. L'e-mail ne sert jamais à la retrouver :
  il peut changer côté Google sans rien casser.
- Identité connue : session ouverte sur son compte.
- Identité inconnue, e-mail absent des comptes : un compte est créé, sans mot de passe. Google doit avoir vérifié
  l'e-mail (`email_verified`), sinon la connexion est refusée (ADR 0029) : le compte est donc confirmé dès sa création.
- Identité inconnue, e-mail d'un compte confirmé : refus (`email_already_registered`). L'utilisateur se connecte avec
  son mot de passe, puis relie Google depuis ses paramètres, ce qui relance le flux OIDC pour le compte déjà connecté et
  redemande le mot de passe (ADR 0034).
- Identité inconnue, e-mail d'un compte jamais confirmé : l'identité reprend ce compte, sans son mot de passe
  (ADR 0034).
- Un utilisateur ne peut pas retirer son dernier moyen de connexion, mot de passe ou identité externe. Une identité ne
  se retire pas pour l'instant (ADR 0034).

### Jetons délégués

- Une Subscription par utilisateur et par service, avec les seuls scopes de ce service. Gmail et Calendar demandent
  donc deux consentements.
- Abonnement : l'API mène le flux OAuth2 (`state` contre le CSRF, PKCE quand le service l'accepte) et reçoit le
  callback. Elle transmet le code aux connecteurs, qui l'échangent, chiffrent les jetons et les enregistrent (ADR 0005,
  SEC-CRYPTO #75). Aucun jeton ne sort des connecteurs.
- Renouvellement, dans les connecteurs, avant chaque appel au service :
  1. transaction, puis `SELECT … FOR UPDATE` sur la ligne de la Subscription ;
  2. si le jeton d'accès expire dans moins d'une minute, renouvellement auprès du fournisseur, et écriture des
     nouveaux jetons, refresh token compris s'il a changé ;
  3. fin de la transaction. Un exemplaire qui attendait le verrou relit alors le jeton neuf, au lieu de renouveler à
     son tour.
- Après une réponse `401` du service : un renouvellement, seulement si le jeton en base est encore celui qui a été
  refusé, puis un seul nouvel essai.
- Un jeton sans expiration (GitHub OAuth App, dans les limites de l'ADR 0019) n'est jamais renouvelé : une fois
  révoqué, il ne renvoie que des `401`, jamais `invalid_grant`.
- Refus définitif : `invalid_grant`, `401` qui revient après le renouvellement, ou `401` sur un jeton qu'on ne peut
  pas renouveler (ADR 0013). La Subscription passe « à reconnecter », ce qui se voit sur le web et le mobile.
  Ses workflows sont en pause, sans changer leur état : aucun nouveau run n'est exécuté. Si c'est la Subscription du
  trigger, sa surveillance n'est plus interrogée ; si c'est celle d'une réaction, le planificateur crée les runs
  « en attente », sans les exécuter (ADR 0010). Un run en cours passe lui aussi « en attente » sur ce nœud, sans
  nouvel essai, et suit à la reconnexion le sort des autres runs en attente (ADR 0013). Après la reconnexion, la
  Subscription redevient active et les workflows reprennent. Les éléments arrivés pendant la pause sont traités ou
  ignorés, au choix de l'utilisateur pour chaque workflow (ADR 0010).
- Désabonnement ou suppression du compte : les connecteurs révoquent l'accès auprès du fournisseur quand il le permet
  (Google, GitHub), puis détruisent les jetons. Spotify ne documente pas de révocation par API : les jetons sont
  seulement détruits, et l'utilisateur peut retirer l'accès depuis la page « Apps » de son compte Spotify (SEC-GDPR,
  #128).

Raisons qui ont tranché :
- **Révocation immédiate** : une session gardée en base se coupe à la seconde, ce qu'ENG-ADMIN et SEC-GDPR demandent.
- **Une XSS ne vole pas la session** : le JavaScript du client web ne la lit jamais.
- **Aucune prise de contrôle par l'e-mail** : une identité externe n'entre jamais seule dans un compte local existant.
- **Aucun refresh token perdu** : avec le verrou, plusieurs exemplaires des connecteurs ne renouvellent jamais deux
  fois le même jeton. Sans verrou, le PoC perd la Subscription au premier renouvellement.

### Preuve

PoC du 04/12 (`spikes/token-refresh/POC.md`, code sur la branche `spike/token-refresh`) : huit exemplaires des
connecteurs utilisent la même Subscription auprès d'un faux fournisseur. Son jeton d'accès dure 3 s, et son refresh
token est à usage unique. Quatre passages, mêmes conclusions à chaque fois :

| Scénario | Appels en échec | Refresh token présenté deux fois | État final |
| -------- | --------------- | -------------------------------- | ---------- |
| Verrou, 20 s | 0 | 0 | active, 9 ou 10 renouvellements, un par expiration |
| Sans verrou (contrôle), 20 s | 0 | 1 à 7 | perdue après 2 s, dès le premier renouvellement |
| Verrou, révocation à 5 s | 0 | 0 | « à reconnecter » 7 à 16 ms après la révocation, puis aucun appel au fournisseur |

Le PoC ne teste ni la session, ni la liaison OIDC, ni le chiffrement des jetons.

Options écartées, pour ce projet :
- **JWT** : il conviendrait à plusieurs services qui vérifient eux-mêmes la session. Ici, seule l'API la reçoit, et la
  révocation immédiate compte davantage.
- **En-tête sur le web** : un contrat plus simple, au prix d'une session lisible par le JavaScript.
- **Keycloak ou Dex** : ils rendraient la démo indépendante de Google, au prix d'un conteneur et d'une configuration
  à maintenir. Le client générique permet de les ajouter plus tard sans toucher au code.
- **Rattachement par e-mail** : plus fluide, mais il confierait nos comptes à la vérification d'e-mail du fournisseur.
- **Renouvellement anticipé** : il éviterait de renouveler pendant un run, au prix d'appels pour des jetons
  inutilisés, sans détecter une révocation plus tôt.
- **Désactivation des workflows** sur une Subscription révoquée : l'utilisateur devrait les réactiver un par un.

## Conséquences

- **Positives :**
  - une session se coupe immédiatement : déconnexion, compte désactivé, compte supprimé ;
  - une faille XSS dans le client web ne donne pas la session ;
  - une seule copie de la clé et des jetons, dans les connecteurs, et aucun refresh token perdu, même avec plusieurs
    exemplaires ;
  - aucun appel au fournisseur pour un jeton inutilisé, ni pour une Subscription « à reconnecter » ;
  - une identité Google qui porte l'e-mail d'un compte local n'entre pas dans ce compte.
- **Négatives :**
  - **une lecture en base par requête** pour vérifier la session, sur un index de l'empreinte.
  - **deux transports de session** : deux schémas de sécurité dans le contrat, et une protection CSRF à écrire et à
    tester pour le web. Si le web et l'API n'ont pas la même origine, il faut aussi CORS avec cookies.
  - **verrou tenu pendant l'appel au fournisseur** : une connexion PostgreSQL reste occupée pendant le renouvellement,
    au plus le délai HTTP (#47). Un fournisseur lent retarde les autres appels de la même Subscription.
  - **liaison moins fluide** : un utilisateur inscrit par mot de passe qui clique « Se connecter avec Google » est
    refusé, et doit relier son compte depuis ses paramètres. Le message des clients doit l'expliquer.
  - **deux consentements Google** pour Gmail et Calendar.
  - **la démo OIDC dépend de Google** : s'il est indisponible, seule la connexion locale marche. L'enregistrement de
    secours de la démo couvre ce cas.
  - **la pause se voit seulement dans les clients** : les workflows restent actifs en apparence. Le web et le mobile
    doivent afficher les Subscriptions « à reconnecter » et les workflows en pause.
- **Neutres :**
  - algorithme de hachage des mots de passe : Argon2id, tranché par l'ADR 0020 ; confirmation des comptes locaux : ADR 0030 ;
  - chiffrement des jetons : tranché par l'ADR 0027 ; rotation de la clé : tranchée par l'ADR 0031 ;
  - OAuth App ou GitHub App, bot Discord : tranchés par l'ADR 0019 (#26) ;
  - remise de la session OIDC au client mobile : tranchée par l'ADR 0029 (secret de liaison dans le corps, session
    rendue comme par `POST /auth/token`) ;
  - web et API sur la même origine, ou CORS : à fixer avec le Docker Compose ;
  - un workflow en pause reste actif : la règle « modification refusée tant que le workflow est actif » de l'ADR 0007
    s'applique toujours, sauf au réglage de la pause, qui se modifie pendant la pause (ADR 0010) ;
  - cet ADR suppose le découpage de l'ADR 0005. Si les jetons changeaient de service, la règle de renouvellement
    resterait la même.

## Sources

- Google, [Manage App Audience](https://support.google.com/cloud/answer/15549945) : utilisateurs de test, expiration à
  7 jours et exception des scopes `openid`, `email`, `profile`.
- Google, [OAuth App Verification Help Center](https://support.google.com/cloud/answer/13463073) et
  [Submit for brand verification](https://developers.google.com/identity/protocols/oauth2/production-readiness/brand-verification).
- Spotify Community, [Removing User Access to Application](https://community.spotify.com/t5/Spotify-for-Developers/Removing-User-Access-to-Application/td-p/5366369) :
  pas de révocation côté développeur.
