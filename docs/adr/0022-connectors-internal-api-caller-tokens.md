# 0022. Appels internes aux connecteurs : un jeton par service appelant

- **Statut :** Accepté le 2026-12-11 (#206)
- **Date :** 2026-12-11
- **Décideurs :** Orion (proposition, #205), à valider par Thiago (connecteurs, compose), Guillaume (SYS-HEALTH) et
  Lucas (SYS-SECRETS)
- **Pourquoi un ADR :** les connecteurs sont le seul service qui agit avec les jetons délégués des utilisateurs
  (ADR 0005). Ce qui leur prouve l'identité d'un appelant fixe ce qu'un conteneur compromis peut faire avec ces
  jetons, les secrets à fournir à chaque service, et la forme de toutes les opérations internes à venir (liaison
  OAuth2, interrogation d'une Action, exécution d'une REAction). En changer une fois ces opérations écrites toucherait
  les quatre services.
- **Relations :** cet ADR **tranche un point laissé ouvert** par l'ADR 0005 (« l'authentification des appels internes
  reste à choisir »).

## Contexte

- ADR 0005 : l'API, le planificateur et le worker appellent les connecteurs en HTTP sur le réseau interne du Docker
  Compose. Seuls les connecteurs déchiffrent les jetons délégués, et ils n'en renvoient jamais. L'ADR accepte une
  isolation partielle : un attaquant dans l'API ou le worker peut demander une opération aux connecteurs, et agir à
  travers les jetons sans les lire.
- ADR 0011 : l'API interne est décrite dans un contrat séparé, `server/contracts/connectors.yaml`, et son code est
  généré comme celui de l'API publique (ADR 0006).
- Les appelants n'ont pas les mêmes besoins :
  - l'API relie un service (#39) et lit l'état des connecteurs (SYS-HEALTH, #67) ;
  - le planificateur interroge les Actions (ADR 0010) ;
  - le worker exécute les REActions (#48).
- Les connecteurs ne sont pas publiés sur l'hôte : seuls les conteneurs du compose les joignent.
- SYS-SECRETS (Must) : chaque secret vient de l'environnement, et aucun n'apparaît dans un log ou une erreur
  (ADR 0015, `secret.Value`).

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Réseau interne seul | rien à écrire ni à configurer | tout conteneur du compose, client web compris, peut relier un compte ou poster avec les jetons des utilisateurs |
| Un jeton partagé par les trois appelants | un seul secret ; quelques lignes | le planificateur peut demander ce que seule l'API devrait faire ; une fuite ouvre toutes les opérations ; les logs ne disent pas qui appelle |
| **Un jeton par appelant, opérations permises déclarées dans le contrat** | un appelant compromis ne fait que ses propres opérations ; les logs nomment l'appelant ; la liste des droits se relit dans le contrat | trois secrets à générer et à garder en phase ; une table de droits à tenir à jour, vérifiée par un test |
| mTLS, un certificat par service | identité prouvée sans secret qui circule ; chiffrement du trafic interne | une autorité de certification à créer, distribuer et faire tourner dans le compose ; hors de portée avant le MVP |

## Décision

> Chaque service appelant a **son propre jeton**, qu'il présente dans l'en-tête `Authorization: Bearer`. Chaque
> opération du contrat interne déclare **les appelants permis** (`x-callers`). Les connecteurs répondent `401` à un
> jeton absent ou inconnu, et `403` à un appelant connu mais non permis.

- **jetons** : `CONNECTORS_TOKEN_API`, `CONNECTORS_TOKEN_SCHEDULER` et `CONNECTORS_TOKEN_WORKER`, lus par les
  connecteurs. Chaque appelant ne lit que le sien, sous le nom `CONNECTORS_TOKEN`, avec l'adresse des connecteurs
  (`CONNECTORS_URL`). Ce sont des `secret.Value` : aucun log ni message d'erreur ne les cite.
- **démarrage** : les connecteurs refusent de démarrer si un jeton manque, fait moins de 32 caractères, ou vaut celui
  d'un autre appelant. Deux appelants au même jeton ne se distingueraient plus. Un jeton se génère par exemple avec
  `openssl rand -hex 32`.
- **vérification** : le jeton reçu est comparé en temps constant (`crypto/subtle`) à chacun des trois. Le temps de
  réponse ne dit pas lequel est presque juste.
- **droits** : `x-callers` liste, pour chaque opération du contrat, les appelants parmi `api`, `scheduler` et
  `worker`. Le serveur garde la même table en Go, et un test vérifie que les deux sont identiques, comme pour les
  opérations publiques de l'API (#37).
- **chemins** : l'API interne est servie sous `/internal`, sur le port du service, jamais publié sur l'hôte.
- **première opération** : `GET /internal/health`, permise à l'API, pour SYS-HEALTH. Les opérations métier arrivent
  avec leurs tickets (#39, #48, #230), chacune avec ses appelants.

Raisons qui ont tranché :
- **Moindre privilège** : un jeton volé dans le planificateur ne relie aucun compte, et celui de l'API n'exécute
  aucune REAction.
- **Coût faible** : trois variables d'environnement et une table de droits, sans outillage en plus, à trois jours du
  MVP.
- **Droits relus au même endroit que les opérations** : `x-callers` est dans le contrat, que la revue lit déjà.

### Preuve

Pas de PoC séparé : la décision n'emploie que la bibliothèque standard. Les tests de cette PR la montrent :

| À montrer | Test | État |
| --------- | ---- | ---- |
| jeton absent, inconnu ou d'un autre schéma : `401` | `TestInternalAPIRefusesUnknownCallers` | montré |
| appelant connu mais non permis : `403` | `TestInternalAPIRefusesCallersNotAllowed` | montré |
| l'API, avec son jeton, lit l'état des connecteurs | `TestInternalAPIAnswersAllowedCallers`, `TestClientReachesTheConnectors` | montré |
| la table des droits du serveur est celle du contrat | `TestInternalAPIAllowedCallersAreTheContractOnes` | montré |
| démarrage refusé : jeton absent, trop court, ou identique à un autre ; erreur sans le jeton | `TestLoadConnectorsInvalidEnvironment` | montré |
| sur le compose, l'API joint les connecteurs, et l'hôte ne les joint pas | essai décrit dans la PR | montré |

Options écartées, pour ce projet :
- **Réseau interne seul** : il conviendrait si aucun autre conteneur ne partageait le réseau. Le compose y met aussi le
  client web et l'APK, et chaque service ajouté élargirait l'accès aux jetons.
- **Jeton partagé** : il conviendrait à un seul appelant. Avec trois, il efface la différence entre leurs besoins.
- **mTLS** : il conviendrait à un déploiement où des services tournent sur plusieurs machines. Ici, tout tient dans un
  compose sur un hôte, et le coût de la PKI dépasse le gain.

## Conséquences

- **Positives :**
  - un service compromis n'agit qu'à travers ses propres opérations ;
  - un refus est journalisé avec l'opération, et l'appelant quand il est connu, jamais avec le jeton ;
  - ajouter une opération oblige à dire qui peut l'appeler, dans le contrat relu en revue.
- **Négatives :**
  - **trois secrets de plus** à générer, à mettre dans `.env` et à garder identiques entre les connecteurs et chaque
    appelant. Une erreur de copie empêche le service concerné de joindre les connecteurs (`401`), sans autre symptôme
    que ses logs.
  - **jetons en clair sur le réseau interne** : sans TLS, quelqu'un qui écoute le réseau du compose, donc qui a déjà
    la main sur l'hôte, les lit. Risque accepté : la même position donne déjà accès aux variables d'environnement.
  - **rotation avec coupure** : changer un jeton demande de redémarrer les connecteurs et l'appelant. Entre les deux,
    les appels de ce service échouent. Aucun recouvrement de deux jetons n'est prévu.
  - **isolation toujours partielle** : un attaquant dans l'API peut encore relier un compte à travers les connecteurs.
    L'ADR réduit ce qu'il peut faire, sans l'empêcher d'agir.
  - **une table de droits en double** : le contrat et le code. Le test les garde identiques, mais un appelant ajouté
    les touche tous les deux.
- **Neutres :**
  - le planificateur et le worker liront leur jeton quand leur première opération existera (#48, #49). Les
    connecteurs exigent déjà les trois, pour que la configuration ne change plus ensuite. Réalisé : le worker lit le
    sien depuis `executeReaction` (#48), le planificateur depuis `pollAction` (#230) ;
  - une variante en TLS ou en mTLS reste possible sans toucher au contrat : seule la couche de transport change.

## Sources

- OWASP, [Microservices Security Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Microservices_Security_Cheat_Sheet.html) :
  identité de chaque service appelant, autorisation par opération.
- Go, [`crypto/subtle.ConstantTimeCompare`](https://pkg.go.dev/crypto/subtle#ConstantTimeCompare).
