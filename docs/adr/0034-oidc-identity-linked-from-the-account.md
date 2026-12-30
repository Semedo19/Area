# 0034. Rattachement d'une identité OIDC à un compte existant, avec sa session et son mot de passe

- **Statut :** Accepté le 2026-12-29 (#306)
- **Date :** 2026-12-29
- **Décideurs :** Orion (proposition et choix, #81), à valider par Guillaume (client web), Lucas (client mobile) et
  Thiago (base)
- **Pourquoi un ADR :** un rattachement ajoute un moyen de connexion durable à un compte. Mal protégé, il donne ce
  compte à quelqu'un d'autre pour de bon. Le choix fixe deux opérations du contrat et une page de retour par client, et
  décide à qui revient une adresse que personne n'a confirmée.
- **Relations :** cet ADR **tranche** deux points renvoyés à plus tard : comment relier Google à un compte déjà connecté
  (ADR 0008 et 0029), et ce que fait Google face à un compte jamais confirmé (ADR 0030). Il **modifie** l'ADR 0029 sur
  ce second point, et **complète** l'ADR 0032 : deux opérations avec session sont limitées. Il reprend le modèle de
  l'ADR 0016 (le client termine avec sa session).

## Contexte

- ADR 0008 : une identité externe est rattachée par son couple (émetteur, `sub`), jamais par l'e-mail. Quand l'e-mail
  d'une identité inconnue est déjà pris, la connexion est refusée (`409 email_already_registered`) : l'utilisateur se
  connecte avec son mot de passe, puis relie Google depuis ses paramètres. Rien ne le permettait encore.
- ADR 0008 : un utilisateur ne peut pas retirer son dernier moyen de connexion.
- ADR 0029 : le callback ne connecte personne et n'est déclaré qu'une fois chez le fournisseur. Google doit avoir vérifié
  l'adresse (`email_verified`), sinon la connexion est refusée.
- ADR 0030 : n'importe qui peut s'inscrire avec l'adresse d'un autre, sans pouvoir la confirmer. Ce compte inutilisable
  bloque pourtant la première connexion Google du vrai propriétaire, à qui le message parle d'un mot de passe qu'il n'a
  pas choisi.
- Le produit n'a ni changement ni réinitialisation de mot de passe, et n'affiche pas les sessions ouvertes : un accès
  ajouté à l'insu de l'utilisateur ne se verrait pas.
- Une faille XSS du client web ne peut pas lire la session (ADR 0008), mais peut appeler l'API avec elle.

## Options envisagées

### Preuve demandée pour rattacher

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **La session et le mot de passe** | une session volée ou une XSS ne suffit pas à ajouter un accès durable | une saisie de plus ; une opération de plus qui hache un mot de passe, à limiter |
| La session seule (modèle de l'ADR 0016) | un clic ; rien de nouveau à écrire | qui agit une fois avec la session rattache **son** compte Google, puis se connecte quand il veut, même après la déconnexion de la victime |
| Le mot de passe seul, demandé sur la page du `409` | pas de passage par les paramètres | l'ADR 0008 a choisi les paramètres ; le jeton d'identité devrait être gardé entre deux requêtes |

### Google, face à un compte jamais confirmé de même adresse

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **L'identité reprend le compte, qui perd son mot de passe et son lien** | personne ne bloque l'adresse d'un autre ; Google a vérifié l'adresse, l'inscription non | si l'inscription venait du propriétaire, son mot de passe ne marche plus |
| L'identité reprend le compte, qui garde son mot de passe | rien n'est perdu | un tiers inscrit d'avance avec l'adresse de la victime entrerait ensuite dans son compte avec ce mot de passe |
| Garder `409 email_already_registered` | rien à écrire | adresse bloquée par le premier venu, et message faux pour son propriétaire |

### État du rattachement en cours

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une table `oidc_link`, à part de `oidc_login`** | un `state` de connexion ne termine jamais un rattachement, ni l'inverse : il n'est pas dans la même table | le callback lit deux tables |
| Une colonne `user_id` facultative dans `oidc_login` | une seule table | secret de liaison obligatoire pour l'un et absent pour l'autre ; un filtre oublié mélangerait les deux flux |

### Retrait d'une identité

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Pas de retrait pour l'instant** | aucun compte ne peut perdre son dernier moyen de connexion ; aucun droit `DELETE` en base | une identité rattachée par erreur reste rattachée |
| Une opération `DELETE`, refusée sans mot de passe | erreur réparable | une opération, un droit et un bouton de plus, que ni le sujet ni les clients ne demandent |

## Décision

> Une identité OIDC est rattachée à un compte **depuis ce compte**, avec **sa session et son mot de passe**. Le callback
> reste commun, et le client termine **avec sa session**. Un compte a **au plus une identité par
> fournisseur**, qui ne se retire pas. À la connexion, une identité dont l'adresse est celle d'un compte **jamais
> confirmé** reprend ce compte, **sans son mot de passe**. L'adresse d'un compte **confirmé** est toujours refusée.

### Déroulé du rattachement

Les chemins sont ceux du contrat, servis sous `/api` (ADR 0006).

1. `POST /api/me/identity/authorize {client, password}`, avec la session. L'API refuse un compte qui a déjà une identité
   (`409 account_already_linked`), puis vérifie le mot de passe (`401 invalid_credentials`, la session reste valable).
   Elle tire un `state`, un `nonce` et un vérificateur PKCE, gardés 10 minutes pour cet utilisateur et un seul usage, et
   renvoie l'adresse de l'écran de connexion.
2. Le client l'ouvre dans le navigateur ; l'utilisateur choisit son compte Google.
3. `GET /api/auth/oidc/callback`, la même adresse que pour une connexion : rien de plus à déclarer chez Google. L'API
   reconnaît un rattachement à son `state`, et redirige vers une page à part, résultat dans le fragment :
   - web : `<adresse du web>/identity/callback#state=…&code=…` ;
   - mobile : `eu.area.mobile://identity/callback#state=…&code=…`.
4. `POST /api/me/identity/complete {state, code}`, avec la session. L'API consomme le `state` seulement s'il appartient à
   cet utilisateur (`400 invalid_oauth_state` sinon), vérifie le jeton d'identité comme pour une connexion (ADR 0029),
   puis rattache l'identité. Réponse `204`.

`GET /me` dit par `identity_linked` si le compte a une identité : le client sait quand proposer le rattachement.

| Cas | Réponse |
| --- | ------- |
| Cette identité connecte déjà à un autre compte | `409 identity_already_linked` |
| Le compte a déjà une identité, au lancement ou depuis | `409 account_already_linked` |
| Fournisseur injoignable, code refusé, OIDC non configuré | comme pour la connexion (ADR 0029) |

- L'e-mail de l'identité peut différer de celui du compte, qui ne change pas : seul le couple (émetteur, `sub`) compte.
- « Au plus une identité » s'entend par émetteur, et la base le garantit : `UNIQUE (user_id, issuer)`. Changer de
  fournisseur dans la configuration permet donc de rattacher la nouvelle identité.
- Un compte qui peut lancer un rattachement a un mot de passe : un compte créé par OIDC, ou repris par une identité, en a
  déjà une. Seule exception, un changement de fournisseur : un compte sans mot de passe reçoit alors
  `401 invalid_credentials`, et n'a plus de moyen de connexion.

### Reprise d'un compte jamais confirmé

En une seule instruction SQL : le compte prend l'adresse telle que Google la donne, perd son mot de passe et son lien de
confirmation, est confirmé, et reçoit l'identité. Il n'a ni session ni workflow à protéger : personne n'a jamais pu s'y
connecter. Si son propriétaire le confirme au même moment, un seul des deux gagne, et la connexion Google reçoit alors
`409`.

### Limites (ADR 0032)

- `POST /me/identity/authorize` partage les compteurs de la connexion par mot de passe, par adresse et par e-mail du
  compte : une session volée ne donne pas d'essais de plus.
- `POST /me/identity/complete` partage celui des opérations OIDC, par adresse.

### Pourquoi c'est sûr

- **Rattacher son Google au compte d'un autre** : il faut son mot de passe. Un attaquant qui envoie à la victime son
  propre lien de retour échoue aussi : le `state` appartient au compte de l'attaquant, pas à la session de la victime.
- **Faire rattacher le Google de la victime au compte de l'attaquant** : même refus, la page de la victime termine avec
  la session de la victime.
- **Secret de liaison** : inutile ici. L'ADR 0029 l'ajoute parce qu'une connexion n'a pas de session à présenter.
- **Compte préparé d'avance** : le mot de passe d'un tiers est effacé à la reprise, et son lien de confirmation ne vaut
  plus rien.

### Preuve

Pas de PoC : la décision assemble deux flux déjà en place (ADR 0016 et 0029). Les tests du serveur (#81) couvrent, sur
PostgreSQL et contre un faux fournisseur : le rattachement puis la connexion par Google, le mauvais mot de passe, le
`state` d'un autre utilisateur ou d'une connexion, chaque `409`, la reprise d'un compte jamais confirmé avec l'ancien mot
de passe et l'ancien lien refusés, et la confirmation simultanée.

Options écartées, pour ce projet :
- **Session seule** : elle suffit pour relier un service, qui se retire et ne donne pas accès au compte. Une identité
  donne ce compte, et le produit n'a aucun écran pour s'en rendre compte.
- **Garder le mot de passe à la reprise** : il faudrait savoir qui l'a choisi, ce que rien ne prouve.
- **Retrait** : utile avec plusieurs identités, ou une page de sécurité. Il pourra s'ajouter sans rien défaire ici.

## Conséquences

- **Positives :**
  - un utilisateur inscrit par mot de passe peut se connecter avec Google, comme l'ADR 0008 le promettait ;
  - personne ne bloque la connexion Google d'un autre en s'inscrivant avec son adresse ;
  - une session volée ne devient pas un accès permanent par ce chemin.
- **Négatives :**
  - **une identité rattachée ne se retire pas.** Un mauvais compte Google rattaché le reste, et continue d'ouvrir ce
    compte. Nous l'acceptons : il a fallu le mot de passe et le choix du compte chez Google. En attendant une opération
    de retrait, seule une intervention en base le corrige.
  - **un mot de passe peut disparaître.** Qui s'inscrit, ne confirme pas, puis se connecte avec Google n'a plus de mot
    de passe, et le produit ne permet pas d'en choisir un autre. Il garde Google.
  - **une page de retour de plus par client**, et un formulaire qui demande le mot de passe.
  - **qui connaît le mot de passe rattache toujours son Google** : cette preuve protège d'une session volée, pas d'un mot
    de passe volé.
  - **un compte Google dont l'adresse n'est pas vérifiée ne se rattache pas**, alors que l'adresse ne sert pas ici : la
    vérification du jeton est la même que pour la connexion.
- **Neutres :**
  - le mobile peut lancer un rattachement avec les mêmes opérations, ou laisser cela au web ;
  - supprimer un compte supprime son identité et ses rattachements en cours (cascade).

## Sources

- OWASP, [Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html) :
  redemander le mot de passe avant une opération sensible.
- A. Sudhodanan et A. Paverd, [Pre-hijacked accounts](https://www.usenix.org/conference/usenixsecurity22/presentation/sudhodanan),
  USENIX Security 2022 : compte créé d'avance avec l'adresse de la victime.
