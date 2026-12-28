# 0031. Rotation de la clé des jetons par une commande des connecteurs, avec deux clés pendant la rotation

- **Statut :** Accepté le 2026-12-28 (#295)
- **Date :** 2026-12-25
- **Décideurs :** Orion (proposition et choix, #107), à valider par Thiago (base, connecteurs, déploiement) et Lucas
  (SYS-SECRETS, SYS-BACKUP)
- **Pourquoi un ADR :** la rotation touche à toutes les Subscriptions à la fois : ratée, elle rend des jetons
  illisibles et oblige des utilisateurs à relier leurs services. La procédure ajoute une variable d'environnement et une
  commande que l'exploitant lance en production, et fixe à quel moment l'ancienne clé peut disparaître.
- **Relations :** cet ADR **tranche le dernier point laissé ouvert** par l'ADR 0027 (« rotation : hors de cette
  décision »), et par l'ADR 0008 (« rotation de la clé : #107 »). Il applique l'ADR 0005 : seuls les connecteurs
  reçoivent les clés.

## Contexte

- SEC-CRYPTO demande que la rotation de la clé soit documentée, « y compris ce que deviennent les données chiffrées
  avec l'ancienne clé ».
- ADR 0027 : chaque chiffré porte l'identifiant de sa clé (octets 2 à 5), lisible en SQL sans la clé. Un chiffré dont
  l'identifiant n'est celui d'aucune clé configurée est une erreur des connecteurs (`500`) : les runs échouent, puis
  partent en dead letter au bout d'environ 6 minutes. Changer `TOKEN_ENCRYPTION_KEY` à la main arrête donc tous les
  workflows qui utilisent un jeton.
- Les connecteurs tournent en permanence : le planificateur interroge les services chaque minute, et un jeton d'accès
  expiré est renouvelé sous le verrou de sa ligne (ADR 0008). La rotation passe à côté d'eux, pas à leur place.
- Les images du serveur sont `distroless` : ni shell ni `psql` (`server/Dockerfile`). Le compose lance une
  instance de chaque service, et un déploiement les redémarre (ADR 0028).
- Quand tourner la clé : si elle a pu fuiter, quand quelqu'un qui la connaissait quitte l'équipe, ou par précaution.

## Options envisagées

**Ce qui rechiffre les jetons**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **une commande dédiée, lancée pendant que les connecteurs tournent avec les deux clés** | aucune coupure ; un bilan et un code de sortie disent quand l'ancienne clé est inutile ; se relance sans risque | une étape manuelle de plus |
| les connecteurs, à leur démarrage | une étape de moins | un démarrage dont la durée dépend de la table, et qui peut échouer à cause d'une ligne ; la fin de la rotation ne se lit que dans les logs |
| au fil de l'usage, à chaque lecture | aucun outil | un jeton que personne n'utilise garde l'ancienne clé : elle ne peut jamais être retirée sans risque |
| aucun rechiffrement : l'ancienne clé reste configurée | rien à écrire | une clé compromise ouvre toujours les jetons en base ; les clés s'accumulent |

**Comment donner l'ancienne clé**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`TOKEN_ENCRYPTION_KEY_PREVIOUS`, facultative** | même format que la clé ; absente en temps normal ; `TOKEN_ENCRYPTION_KEY` ne change pas de sens | une seule ancienne clé à la fois |
| trousseau `TOKEN_ENCRYPTION_KEYS=<hex>,<hex>` | plusieurs anciennes clés | change le nom et le format d'une variable déjà en place, pour un cas que terminer chaque rotation évite |
| ancienne clé donnée en argument de la commande | rien dans le `.env` | visible dans la liste des processus et l'historique du shell ; les connecteurs ne pourraient plus lire les anciens jetons pendant la rotation |

## Décision

> La clé se remplace **sans arrêter les connecteurs**. L'ancienne passe dans **`TOKEN_ENCRYPTION_KEY_PREVIOUS`**, qui
> déchiffre et ne chiffre jamais, et la nouvelle dans `TOKEN_ENCRYPTION_KEY`. La commande
> **`connectors rotate-token-key`** rechiffre alors chaque jeton avec la nouvelle clé. Elle sort en `0` seulement quand
> plus aucun jeton ne dépend d'une autre clé : l'ancienne se retire à ce moment-là, pas avant.

- **procédure** : `docs/security/SEC-CRYPTO.md`, §5.2. Deux clés dans le `.env`, redémarrage des connecteurs,
  `docker compose run --rm --no-deps connectors rotate-token-key`, retrait de l'ancienne, second redémarrage. L'ordre
  compte : des connecteurs qui n'auraient pas encore la nouvelle clé ne liraient pas les jetons rechiffrés.
- **commande du même exécutable** que le service : elle reçoit l'environnement des connecteurs, donc aucun autre
  service ni aucune autre image ne voit les clés (ADR 0005). Un argument inconnu est refusé (code `2`).
- **ligne par ligne** : chaque Subscription est lue avec `FOR UPDATE` et réécrite dans sa propre transaction
  (`PostgresStore.RotateKey`, `server/internal/connectors/rotate.go`). Un renouvellement ou une nouvelle liaison en
  cours est attendu, jamais écrasé. Interrompue, la commande se relance : elle ne reprend que ce qui reste.
- **sort des données chiffrées par l'ancienne clé** :
  - *jeton lisible* : rechiffré avec un nouveau nonce. L'état de la Subscription, l'expiration du jeton et la date de
    reconnexion ne changent pas, et l'utilisateur n'a rien à faire ;
  - *jeton altéré* : effacé avec l'autre jeton de la ligne, Subscription « à reconnecter ». C'est la réponse de
    l'ADR 0027, avancée à la rotation : laissé en place, il se lirait comme un jeton de clé inconnue une fois
    l'ancienne clé retirée, en erreur à chaque appel, sans que l'utilisateur sache qu'il doit relier ;
  - *jeton d'une clé absente de la configuration* : laissé tel quel, compté, et l'identifiant de la clé manquante est
    affiché. La commande sort en `1`.
- **vérification finale** : le bilan vient d'une requête sur toute la table après le passage, pas des seuls
  compteurs. Un jeton écrit entre-temps avec l'ancienne clé, par des connecteurs qui n'auraient pas redémarré, le fait
  échouer.
- **configuration** : une ancienne clé mal écrite, ou égale à la nouvelle, empêche les connecteurs de démarrer. Au
  démarrage, ils journalisent les identifiants des deux clés, jamais les clés.

### Preuve

Le relevé sur une stack réelle est dans `docs/security/SEC-CRYPTO.md`, §6.6. Les tests :

| Test | Montre |
| ---- | ------ |
| `TestRotateKeySealsEveryTokenWithTheCurrentKey` (`server/internal/database`) | après la rotation, la nouvelle clé seule ouvre tous les jetons, l'ancienne n'en ouvre plus, et rien d'autre n'a changé ; une seconde exécution ne fait rien |
| `TestRotateKeySealsARefreshTokenLeftUnderThePreviousKey` | une ligne dont seul le jeton de renouvellement dépend de l'ancienne clé est reprise |
| `TestRotateKeyWaitsForARenewalInProgress` | un renouvellement en cours est attendu, et c'est son jeton qui est rechiffré |
| `TestRotateKeyPausesTheSubscriptionOfAnAlteredToken` | jeton altéré : effacé, Subscription en pause, les autres rechiffrés |
| `TestRotateKeyLeavesTheTokensOfAnUnknownKey` | clé inconnue : ligne inchangée, clé manquante nommée |
| `TestReportRotationExitsWithZeroOnlyWhenThePreviousKeyIsUseless` (`server/cmd/connectors`) | code de sortie et message de chaque issue |
| `TestWithPreviousOpensWithBothKeysAndSealsWithTheCurrentOne` (`server/internal/tokencrypt`) | l'ancienne clé déchiffre et ne chiffre pas ; chaque octet modifié reste refusé |
| `TestLoadConnectorsRefusesAnInvalidPreviousTokenKey` (`server/internal/config`) | ancienne clé invalide ou égale à la nouvelle : refus de démarrer, sans citer la clé |

Raisons qui ont tranché :
- **Savoir quand c'est fini** : retirer l'ancienne clé trop tôt casse des workflows. Seule la commande donne une
  réponse nette, un code de sortie, que l'exploitant peut vérifier.
- **Aucune coupure** : à chaque étape, les connecteurs lisent tous les jetons.
- **Rien de permanent** : hors rotation, il n'y a qu'une clé et qu'une variable.

Options écartées, pour ce projet :
- **au démarrage** : le démarrage des connecteurs deviendrait une opération sur les données, relancée à chaque
  déploiement tant que l'ancienne clé est là.
- **au fil de l'usage, aucun rechiffrement** : l'ancienne clé ne disparaîtrait jamais, alors que c'est le but d'une
  rotation après une fuite.
- **trousseau** : plusieurs anciennes clés n'arrivent que si une rotation n'a pas été terminée.
- **clé en argument** : elle se lirait dans `ps` et dans l'historique du shell.

## Conséquences

- **Positives :**
  - la clé se change sans arrêter les workflows ni faire relier personne ;
  - la commande sert aussi de contrôle : hors rotation, elle vérifie que tous les jetons sont sous la clé actuelle ;
  - la même procédure récupère une sauvegarde restaurée, écrite sous une ancienne clé encore connue.
- **Négatives :**
  - **la rotation ne protège pas ce qui a déjà fuité** : un dump pris avant elle s'ouvre toujours avec l'ancienne clé, et
    les jetons qu'il contient restent valides chez les services. Après une fuite de la clé **et** de la base, il faut
    aussi révoquer les jetons : chaque utilisateur retire l'application chez le service, puis le relie. Rien n'est
    outillé pour cela.
  - **quatre étapes manuelles, dans un ordre à respecter.** L'ancienne clé retirée trop tôt donne la panne de
    l'ADR 0027 : runs en `connectors_unavailable`, puis en dead letter. La remettre suffit à relire les jetons.
  - **l'ancienne clé reste nécessaire pour les anciennes sauvegardes** : la détruire rend leurs jetons illisibles. Elle se
    garde, à part, aussi longtemps que la plus ancienne sauvegarde (SYS-BACKUP).
  - **les anciens chiffrés restent un temps sur le disque** de PostgreSQL (versions mortes des lignes, WAL) après leur
    remplacement. Ils ne sont plus dans un `pg_dump`, mais une copie du volume peut encore les contenir.
  - **un refus simultané peut mettre en pause à tort** : si un service refuse un jeton pas encore expiré au moment
    exact où sa ligne est rechiffrée, le renouvellement croit la ligne déjà renouvelée (`xmin` a changé), et la
    Subscription passe « à reconnecter ». La fenêtre dure le temps d'un appel ; l'utilisateur relie le service.
- **Neutres :**
  - Discord, relié sans jeton d'utilisateur (ADR 0019), n'est ni lu ni compté ;
  - aucune migration : le format du chiffré et la table ne changent pas.

## Sources

- NIST, [SP 800-57 Part 1 Rev. 5](https://csrc.nist.gov/pubs/sp/800/57/pt1/r5/final) : période d'usage d'une clé et
  remplacement après une compromission.
- OWASP, [Cryptographic Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html) :
  rotation des clés, et rechiffrement des données plutôt que conservation des anciennes clés.
- PostgreSQL 17, [verrous de lignes](https://www.postgresql.org/docs/17/explicit-locking.html#LOCKING-ROWS).
