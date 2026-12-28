# 0027. Jetons délégués chiffrés au repos : AES-256-GCM, clé dans l'environnement des connecteurs

- **Statut :** Accepté le 2026-12-17 (#263) ; rotation de la clé tranchée par l'ADR 0031 (commande dédiée,
  `TOKEN_ENCRYPTION_KEY_PREVIOUS`)
- **Date :** 2026-12-17
- **Décideurs :** Orion (proposition et choix, #75), à valider par Thiago (base, migrations, connecteurs) et Lucas
  (SYS-SECRETS)
- **Pourquoi un ADR :** le format du chiffré est écrit dans chaque ligne de `subscription`. En changer plus tard
  obligerait à garder deux lectures, ou à faire relier chaque service. La clé ajoute un secret au `.env`, dont la perte
  rend tous les jetons illisibles. La réponse à un jeton illisible fixe ce que l'ADR 0013 fait d'un run et d'une
  Subscription, donc ce que voit l'utilisateur.
- **Relations :** cet ADR **tranche un point laissé ouvert** par l'ADR 0008 (« chiffrement des jetons et rotation de la
  clé : #75 et #107 ») pour le chiffrement ; la rotation est tranchée par l'ADR 0031. Il **complète** l'ADR 0013 : un
  jeton que les connecteurs ne peuvent pas déchiffrer. Il applique l'ADR 0005 (« seuls les connecteurs reçoivent la clé
  de chiffrement des jetons ») et l'ADR 0002 (chiffrement côté application, dans une colonne `bytea`).

## Contexte

- SEC-CRYPTO (Must) : une copie de la base ne doit donner aucun jeton délégué utilisable. Le sujet demande un
  chiffrement authentifié, une clé hors du code, du dépôt et de la base, et le refus d'un jeton dont un octet a été
  modifié (`docs/security/SEC-CRYPTO.md`, §1).
- La note de preuve (§4) montre l'état avant ce chiffrement : `subscription.access_token` contient le jeton GitHub
  tel quel, et `grep 67686f5f` (`gho_` en hexadécimal) le retrouve dans un dump, sans connaître le schéma. Rejoué hors
  de l'application, il est accepté par GitHub. Seules `access_token` et `refresh_token` donnent un accès sans autre
  secret (§4.2).
- Les deux colonnes sont déjà en `bytea` (migration 00014), et seul le rôle `area_connectors` les lit et les écrit
  (00010, ADR 0014). Seul le service des connecteurs les utilise (ADR 0005).
- Une liaison écrit la Subscription par un seul `INSERT … ON CONFLICT (user_id, service)` : l'`id` de la ligne est
  tiré par la base, et gardé si la ligne existe déjà. `(user_id, service)` est la clé unique, connue avant l'écriture.
- Les secrets des services passent par leurs variables d'environnement, jamais par un fichier (ADR 0015, SYS-SECRETS).
  Les jetons des appelants des connecteurs sont générés par `openssl rand -hex 32` (ADR 0022).
- ADR 0013 et `docs/architecture/failure-semantics.md` : un jeton refusé pour de bon (`token_rejected`) met la
  Subscription « à reconnecter » et le run `held` ; une erreur des connecteurs (`500`) devient
  `connectors_unavailable`, temporaire, pour le worker, et le planificateur réessaie au cycle suivant. Une Subscription
  GitHub sans jeton donne déjà `token_rejected` : seule une nouvelle liaison y remédie.
- #107 outillera la rotation de la clé. Le format doit dire, pour chaque chiffré, quelle clé l'a produit.
- ADR 0001 : Go. La bibliothèque standard fournit AES-GCM (`crypto/cipher`, avec nonce aléatoire intégré depuis
  Go 1.24) et HKDF (`crypto/hkdf`, Go 1.24).

## Options envisagées

**Clé et variable d'environnement**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`TOKEN_ENCRYPTION_KEY`, 32 octets en hexadécimal** | même outil et même format que les jetons des appelants (`openssl rand -hex 32`) ; une seule valeur à fournir | une deuxième variable sera nécessaire pour la rotation (#107) |
| même variable, en base64 | 44 caractères au lieu de 64 | un deuxième format de secret dans le `.env` ; base64 standard et base64 URL se confondent |
| trousseau `TOKEN_ENCRYPTION_KEYS=<id>:<hex>,…` dès maintenant | prêt pour #107 sans nouvelle variable | un format à analyser et à documenter pour une seule clé ; moins lisible dans le `.env` |
| phrase de passe, dérivée par une fonction lente | facile à saisir | l'entropie dépend de l'humain ; une dérivation lente à chaque démarrage pour ce que `openssl rand` donne directement |

**Format du chiffré**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **en-tête (version, identifiant de clé), nonce, chiffré, tag ; données associées (utilisateur, service, colonne)** | la clé de chaque chiffré est connue : une mauvaise clé se distingue d'une altération, et #107 compte en SQL les lignes restées sous l'ancienne ; un chiffré copié vers une autre ligne ou une autre colonne est refusé | 5 octets de plus par jeton ; un identifiant de clé à dériver |
| sans identifiant de clé | plus court, plus simple aujourd'hui | une mauvaise clé et un octet modifié donnent la même erreur ; #107 devrait essayer chaque clé |
| données associées = `subscription.id` | lie le chiffré à une ligne précise | l'`id` n'est connu qu'après l'`INSERT … ON CONFLICT` : il faudrait deux requêtes, ou tirer l'`id` en Go |
| sans données associées | le plus simple | qui peut écrire en base déplace le jeton d'un utilisateur dans la ligne d'un autre sans être vu |

**Algorithme**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **AES-256-GCM, nonce aléatoire de 96 bits** (`crypto/cipher`) | chiffrement authentifié de la bibliothèque standard, accéléré par AES-NI ; nommé par l'issue #75 | un nonce aléatoire limite à 2^32 chiffrements par clé (NIST SP 800-38D) |
| ChaCha20-Poly1305 (`golang.org/x/crypto`) | même garantie, plus rapide sans AES-NI | rien de plus pour nous, hors de la bibliothèque standard |
| `pgcrypto` dans PostgreSQL | aucune ligne de Go | la clé passe dans les requêtes, donc dans les logs et les statistiques du serveur de base ; `pgcrypto` ne fait pas de GCM |

**Jetons déjà en clair**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **effacés par la migration, Subscription « à reconnecter »** | la clé reste aux seuls connecteurs ; aucun chemin qui lit du clair | chaque utilisateur qui a relié un service à jeton doit le relier de nouveau |
| migration en Go qui chiffre sur place | personne n'a à relier | `migrate` reçoit la clé : deux services la détiennent, contre l'ADR 0005 ; première migration en Go |
| chiffrés par les connecteurs au démarrage ou à la première lecture | ni reliaison ni clé ailleurs | il faut reconnaître le clair ; le clair reste en base jusque-là ; un chemin qui accepte du clair laisse passer un jeton posé par un attaquant qui réécrit l'en-tête |

**Jeton illisible (ADR 0013)**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **altéré : `token_rejected` ; clé inconnue : erreur des connecteurs (`500`)** | l'utilisateur est prévenu qu'il doit relier, comme pour un jeton sans valeur ; une erreur de configuration ne touche à aucune Subscription | suppose l'identifiant de clé ; une mauvaise clé laissée plus de quelques minutes envoie les runs en dead letter, à rejouer |
| tout en `token_rejected` | le plus simple | une mauvaise clé dans le `.env` met en pause toutes les Subscriptions, à relier même après correction |
| tout en erreur des connecteurs | aucune donnée de l'utilisateur modifiée | une ligne altérée est réessayée puis part en dead letter avec un code trompeur ; l'utilisateur n'apprend jamais qu'il doit relier |
| nouveau code `token_unreadable` | précis | change les deux contrats, puis les traductions du web et du mobile |

## Décision

> Les jetons délégués (`subscription.access_token`, `subscription.refresh_token`) sont chiffrés par **AES-256-GCM**
> dans les connecteurs, juste avant l'écriture, et déchiffrés à la lecture. La clé vient de
> **`TOKEN_ENCRYPTION_KEY`**, 32 octets en hexadécimal, lue par les seuls connecteurs : absente ou invalide, ils
> refusent de démarrer. Chaque chiffré porte la **version du format et l'identifiant de sa clé**, et il est **lié à
> sa place** : utilisateur, service et colonne. Les jetons en clair écrits avant sont **effacés** par la migration
> 00018, et leurs Subscriptions passent « à reconnecter ».

- **clé** : `openssl rand -hex 32`, soit 64 caractères hexadécimaux. Elle n'est utilisée telle quelle par aucun
  algorithme : HKDF-SHA256 (RFC 5869) en dérive la clé AES et l'identifiant de clé, chacun avec son propre libellé.
  L'identifiant fait 4 octets ; il ne dit rien d'utile sur la clé.
- **format** (`server/internal/tokencrypt`) : `01 ‖ identifiant de clé (4) ‖ nonce (12) ‖ chiffré ‖ tag (16)`, soit
  33 octets de plus que le jeton. Le nonce est tiré au hasard à chaque chiffrement (`cipher.NewGCMWithRandomNonce`).
- **données associées** : l'en-tête, puis `user_id` (16 octets), le nom de la colonne, un octet nul et le service.
  GCM les authentifie sans les chiffrer : un chiffré copié vers un autre utilisateur, un autre service ou l'autre
  colonne ne s'ouvre pas.
- **base** : la migration 00018 ajoute une contrainte. Un jeton non vide commence par l'octet `01` et fait au moins
  33 octets. Un bug qui écrirait un jeton en clair échoue au lieu de passer inaperçu (un jeton GitHub commence par
  `67`, le `g` de `gho_`), comme pour les mots de passe (ADR 0020).
- **lecture refusée** (complète l'ADR 0013) :
  - *altération* : tag invalide sous une clé connue, version inconnue, chiffré trop court, ou identifiant de clé
    modifié. Le nœud échoue en `token_rejected` : la Subscription passe `needs_reconnect`, le run `held`, et le
    planificateur ne l'interroge plus. Seule une nouvelle liaison y remédie, qui écrit un nouveau chiffré. Les
    connecteurs le journalisent en `WARN`, avec le service, jamais les octets ;
  - *identifiant modifié* : quand l'identifiant ne correspond à aucune clé configurée, les connecteurs essaient chaque
    clé configurée, avec l'en-tête reconstruit à partir de l'identifiant de cette clé. Si le chiffré s'ouvre, seuls les
    octets de l'identifiant ont changé : c'est une altération. Il en coûte un déchiffrement de plus par clé configurée,
    dans ce seul cas ;
  - *clé inconnue* : aucune clé configurée n'ouvre le chiffré. C'est une erreur des connecteurs (`500`) :
    `connectors_unavailable`, temporaire, pour le worker ; le planificateur réessaie au cycle suivant. Elle est
    journalisée en `ERROR` avec l'identifiant de la clé attendue. Aucune Subscription n'est touchée : la bonne clé
    remise, le planificateur reprend seul. Un run, lui, est réessayé dans le budget de l'ADR 0013 (5 essais, environ
    6 minutes), puis part en dead letter : il se rejoue à la main une fois la clé remise.
- **jetons en clair existants** : la migration 00018 les met à `NULL`, avec `access_token_expires_at`, et passe
  `needs_reconnect` les Subscriptions qui en avaient un. Leurs workflows sont en pause jusqu'à la nouvelle liaison
  (ADR 0008, ADR 0010). La clé n'est jamais donnée à `migrate`.
- **rotation** : hors de cette décision, tranchée par l'ADR 0031. Le format la prépare : l'identifiant choisit la clé
  qui déchiffre, et `substring(access_token from 2 for 4)` compte en SQL les lignes de chaque clé.

### Preuve

Le relevé sur une stack réelle (dump, octet modifié) est dans `docs/security/SEC-CRYPTO.md`, §6. Les tests :

| Test | Montre |
| ---- | ------ |
| `TestOpenRefusesEveryAlteredByte` (`server/internal/tokencrypt`) | chaque octet d'un chiffré, modifié tour à tour, identifiant de clé compris : refusé comme altéré |
| `TestOpenTakesAKeyIDChangedWithAnotherByteForAnUnknownKey` | la limite : l'identifiant de clé et un autre octet modifiés ensemble donnent « clé inconnue », refusé quand même |
| `TestOpenRefusesATokenMovedToAnotherPlace` | un chiffré copié vers un autre utilisateur, un autre service ou l'autre colonne : refusé |
| `TestOpenRefusesATokenOfAnotherKey` | une autre clé : « clé inconnue », avec l'identifiant de la clé attendue |
| `TestOpenReadsTheFormatOfVersion1` | un chiffré de la version 1, écrit une fois pour toutes, se relit |
| `TestLoadConnectorsRefusesAMissingOrInvalidTokenKey` (`server/internal/config`) | sans clé, ou avec une clé qui n'est pas 32 octets en hexadécimal, les connecteurs ne démarrent pas, et l'erreur ne cite pas la valeur |
| `TestConnectorsStoreKeepsNoTokenInClear` (`server/internal/database`) | en base, ni le jeton ni `67686f5f` (`gho_`) |
| `TestConnectorsStoreRefusesATokenWithOneByteChanged` | un octet modifié par `UPDATE`, dans l'identifiant de clé puis dans le chiffré : Subscription lue sans jeton, mise en pause, puis rétablie par une nouvelle liaison |
| `TestConnectorsStoreRefusesATokenMovedToAnotherUser` | le chiffré d'un utilisateur copié dans la ligne d'un autre : refusé |
| `TestConnectorsStoreRefusesATokenOfAnotherKey` | une autre clé : erreur, aucune pause ; la bonne clé remise, le jeton se relit |
| `TestTokenSchemaRefusesATokenInClear` | la base refuse un jeton en clair, vide, trop court ou d'une autre version |
| `TestTokenMigrationErasesTheTokensInClear` | 00018 efface un jeton en clair écrit sous 00017 et met sa Subscription en pause ; Discord reste actif |
| `TestExecuteReactionPausesTheSubscriptionOfAnAlteredToken` (`server/internal/connectors`) | jeton altéré : `422 token_rejected`, aucun appel au service, pause, `WARN` sans jeton |
| `TestPollActionPausesTheSubscriptionOfAnAlteredToken` | la même réponse au planificateur |
| `TestExecuteReactionAnswersATokenOfAnUnknownKey` | clé inconnue : `500`, aucune pause, `ERROR` qui nomme la clé |

Raisons qui ont tranché :
- **Une seule clé, un seul service** : seuls les connecteurs déchiffrent, comme le veut l'ADR 0005, migration
  comprise.
- **Aucun chemin qui lit du clair** : tout jeton non chiffré est refusé, par la base à l'écriture et par les
  connecteurs à la lecture. « Altération refusée » ne connaît pas d'exception.
- **Une erreur d'exploitation ne fait relier personne** : une mauvaise clé arrête les runs sans toucher aux
  Subscriptions ; seule une ligne réellement altérée demande une nouvelle liaison. Les runs passés en dead letter
  entre-temps se rejouent.

Options écartées, pour ce projet :
- **base64, trousseau, phrase de passe** : le format hexadécimal est celui des autres secrets du `.env`, et un
  trousseau n'a de sens qu'avec la rotation de #107.
- **sans identifiant de clé, ou lié à `subscription.id`** : le premier confond mauvaise clé et altération, le second
  coûte une requête de plus à chaque liaison.
- **ChaCha20-Poly1305, `pgcrypto`** : le premier n'apporte rien sur nos serveurs, le second fait passer la clé par la
  base.
- **chiffrer les jetons existants** : il faudrait donner la clé à `migrate`, ou garder un chemin qui lit du clair.
- **tout en `token_rejected`, tout en `500`, nouveau code** : voir le tableau ; le premier punit les utilisateurs
  d'une erreur de configuration, le second ne les prévient jamais, le troisième change deux contrats et deux clients.

## Conséquences

- **Positives :**
  - un dump ne contient plus de jeton utilisable : la recherche de `67686f5f` ne trouve plus rien ;
  - un octet modifié en base, quel qu'il soit, est refusé, et la Subscription concernée attend une nouvelle liaison ;
  - un chiffré déplacé vers une autre ligne ou l'autre colonne est refusé de la même façon ;
  - la rotation (#107) dispose de l'identifiant de clé de chaque chiffré.
- **Négatives :**
  - **perdre la clé, c'est perdre tous les jetons** : rien ne les rend lisibles, et chaque utilisateur devra relier
    ses services. La clé se sauvegarde à part de la base, jamais avec elle (SYS-BACKUP).
  - **chaque Subscription à jeton existante doit être reliée de nouveau** après la migration 00018. En pratique, nos
    seules bases de développement.
  - **les jetons effacés restent valides chez le service** : la migration les retire de la base, pas de GitHub. Un dump
    pris avant #75 donne toujours un jeton accepté, jusqu'à ce que l'utilisateur retire l'application ou que GitHub
    le révoque. Seule une révocation auprès du service y remédierait ; elle n'est pas faite ici.
  - **une mauvaise clé coûte les runs en cours** : chaque REAction répond `500`, et le worker réessaie dans le budget
    du run (5 essais, environ 6 minutes) avant de l'envoyer en dead letter, en `connectors_unavailable`. La bonne clé
    remise, le planificateur reprend seul, mais ces runs se rejouent un par un (ADR 0013). Une erreur de clé se
    corrige donc en quelques minutes, ou se paie en rejeux.
  - **l'identifiant de clé modifié avec un autre octet passe pour une clé inconnue** : modifié seul, il est reconnu
    comme une altération ; avec un autre octet, aucune clé n'ouvre le chiffré. Le jeton est refusé, mais en erreur
    temporaire, sans mise en pause : le planificateur réessaie à chaque cycle, en `ERROR`, et un run part en dead
    letter en `connectors_unavailable`, sans que l'utilisateur apprenne qu'il doit relier.
  - **la clé est en clair dans l'environnement des connecteurs** : qui lit leur environnement (`docker inspect`,
    `/proc`) ou le `.env` obtient la clé. SEC-CRYPTO protège une copie de la base, pas un hôte compromis.
  - **la contrainte de la base connaît la version 1 du format** : une version 2 demandera une migration.
  - **un nonce aléatoire borne l'usage d'une clé** à 2^32 chiffrements. Chaque liaison chiffre un ou deux jetons, et
    chaque renouvellement d'un jeton d'accès, à venir avec Google et Spotify, le chiffre de nouveau, à peu près toutes
    les heures. Mille utilisateurs avec trois services qui se renouvellent font environ 72 000 chiffrements par jour,
    soit plus de 150 ans avant la limite : bien au-delà de ce projet, mais une raison de plus pour la rotation.
- **Neutres :**
  - rotation de la clé : ADR 0031 ; contrôle des logs d'un run complet : #107 ; note de preuve terminée par #108 ;
  - `refresh_token` est chiffré à l'écriture ; il sera déchiffré quand le renouvellement arrivera avec les services
    Google et Spotify ;
  - Discord, relié sans jeton d'utilisateur (ADR 0019), n'a rien à chiffrer : `subscription.account` reste en clair,
    il n'ouvre aucun accès (`SEC-CRYPTO.md`, §4.2).

## Sources

- NIST, [SP 800-38D, GCM](https://csrc.nist.gov/pubs/sp/800/38/d/final) : nonce de 96 bits, limite de 2^32
  invocations avec des nonces aléatoires.
- IETF, [RFC 5869, HKDF](https://www.rfc-editor.org/rfc/rfc5869).
- Go, [`crypto/cipher.NewGCMWithRandomNonce`](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce) et
  [`crypto/hkdf`](https://pkg.go.dev/crypto/hkdf).
- OWASP, [Cryptographic Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html) :
  chiffrement authentifié, clé hors de la base, séparation des clés.
