# 0013. Échec d'un nœud en cours de run : nouvel essai, arrêt et rejeu

- **Statut :** Accepté le 2026-12-07 (#150) ; complété par l'ADR 0009 (complément du 2026-12-09) : un key path hors
  déclaration à l'exécution fait échouer le nœud en `invalid_params`, définitif ; complété par l'ADR 0027 : un jeton
  altéré en base est traité comme un jeton refusé (`token_rejected`), un jeton chiffré par une clé que les connecteurs
  n'ont pas est une erreur des connecteurs (`connectors_unavailable` pour le worker) ; complété par l'ADR 0035 : le code
  `service_disabled`, définitif, pour une REAction d'un service désactivé par un administrateur
- **Date :** 2026-12-06
- **Décideurs :** Thiago (proposition), à valider par Orion (modèle de workflow, valeur manquante, jetons délégués),
  Lucas (connecteurs, contrat v0) et Guillaume (ADR 0005)
- **Pourquoi un ADR :** le sujet laisse au groupe la sémantique d'échec d'un nœud en cours de workflow, et demande de
  la documenter. Elle fixe les statuts d'un run et de ses étapes, ce que les connecteurs renvoient au worker, et ce
  que l'utilisateur peut rejouer. ENG-RETRY s'appuie dessus. La changer après le MVP changerait la lecture des runs
  déjà enregistrés et le contrat des deux clients.

## Contexte

- Le worker exécute un run nœud par nœud (ADR 0005, 0010). Le trigger n'en fait pas partie : le planificateur a déjà
  copié ses données dans le run. La condition n'appelle aucun service. Seules les réactions appellent un service, à
  travers les connecteurs, et toutes ont un effet de bord.
- La file est River (ADR 0010). Une tâche qui renvoie une erreur est reprise plus tard, avec des délais croissants,
  jusqu'à un nombre maximal d'essais. Elle ne porte que le `run_id`. L'exécution est donc « au moins une fois ».
- Plusieurs ADR renvoient ici :
  - 0005 : un appel aux connecteurs a un délai maximal, et après un délai dépassé, une REAction a pu aboutir ;
  - 0007 : rejouer un run après une modification du workflow ; modifier un workflow impose d'attendre la fin des
    runs en cours, nouveaux essais compris ;
  - 0008 : après un `401`, un renouvellement et un seul nouvel essai ; après un refus définitif du jeton
    (`invalid_grant`), un run en cours « échoue sur ce nœud » ;
  - 0009 : `missing_value` et une réponse non conforme sont des échecs définitifs, jamais réessayés ;
  - 0010 : statuts « en attente » et « ignoré », dead letter portée par le run, politique de retry.
- ENG-RETRY demande des nouveaux essais bornés, à délais croissants, annoncés avant la panne, sans broker et sans
  jamais exiger ENG-ASYNC, une protection contre les doublons, une dead letter qu'on inspecte et qu'on rejoue, une
  politique en configuration, et une explication du lien entre nouvel essai, persistance et idempotence. Cette
  feature est classée Could et peut être abandonnée à M2 : cet ADR doit tenir sans elle.

## Options envisagées

### Qui classe une erreur

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Le connecteur**, avec une table commune par défaut | il connaît son service : GitHub signale sa limite de requêtes par un `403`, que seul son connecteur sait reconnaître | un champ de plus dans le contrat interne ; chaque connecteur doit classer ses erreurs |
| Le worker, d'après le code HTTP | une seule table, à un seul endroit | il voit la réponse du connecteur, pas celle du service, et classe mal les cas propres à un service |

### Délai dépassé sur une REAction

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Temporaire, réessayé** | une coupure passagère se règle seule ; même cas que le worker tué en plein appel, déjà accepté par 0010 | doublon possible de l'effet de bord |
| Définitif | jamais de doublon automatique | une coupure réseau finit en dead letter, ce qu'ENG-RETRY demande justement d'éviter |
| Selon la REAction, déclarée dans `about.json` | le plus juste | un champ de plus dans le catalogue (ADR 0012) ; presque aucune REAction ne serait réessayée, ni le message Discord ni la création d'issue |

### Suite du run après un échec définitif

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Arrêter le run** | aucun échec en cascade ; historique et rejeu simples | les réactions suivantes n'ont pas lieu, même indépendantes |
| Continuer les réactions suivantes | plus de travail fait | une réaction qui lit une clé du nœud en échec échoue à son tour (ADR 0009) ; le rejeu ne sait plus quoi reprendre |
| Réglage « continuer si j'échoue » par réaction | le plus souple ; pourra venir par une révision de cet ADR | un champ de plus dans le modèle, le contrat et le builder ; les échecs en cascade restent à gérer |

### Jeton refusé en plein run

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Run « en attente »**, repris à la reconnexion selon le réglage de la pause | le mécanisme de 0010, sans rien de nouveau ; même sort que les runs créés pendant la pause | un run ignoré reste à moitié fait |
| Dead letter, rejeu manuel | le plus simple | contrairement aux runs créés pendant la pause, celui-là ne repart pas seul : perdu si l'utilisateur oublie |
| Erreur temporaire | rien à écrire | sans reconnexion, chaque essai échoue pareil : le budget s'épuise pour rien |

### Rejeu après une modification du workflow

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Définition actuelle, reprise au premier nœud non réussi** | permet de corriger un paramètre puis de rejouer | un run mêle deux versions du workflow |
| Refusé si le workflow a changé | jamais de mélange de versions | seules les pannes extérieures se rejouent |
| Tout rejouer avec la nouvelle définition | pas de mélange de versions | refait les réactions déjà réussies |

### Rattrapage d'un run perdu par le worker

Un worker tué pendant le dernier essai laisse le run `running` : River abandonne la tâche sans rappeler le worker
(voir la preuve).

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Tâche périodique River, exécutée par le worker** | aucun processus de plus ; le worker écrit déjà les runs ; River n'insère la tâche qu'une fois, même avec plusieurs workers | un run perdu reste bloqué jusqu'au passage suivant |
| Le planificateur, à chaque cycle | il tourne déjà en boucle | il écrirait le statut de runs qui ne sont pas en attente, ce que l'ADR 0010 réserve au worker |
| Le worker, à son démarrage | le plus simple | rien n'est rattrapé tant qu'aucun worker ne redémarre |

### Autres choix

| Question | Retenu | Écarté, et pourquoi |
| -------- | ------ | ------------------- |
| Point de reprise d'un nouvel essai, d'une reprise ou d'un rejeu | **au premier nœud non réussi** du chemin actuel : une réaction réussie n'est jamais refaite, au prix d'une écriture dès chaque réussite | tout le run : chaque essai referait les réactions déjà réussies ; exactement au nœud en échec : un nœud ajouté avant lui pendant une correction ne serait jamais exécuté, ce qui contredit la définition actuelle |
| Budget d'essais | **par run**, le compteur de River : aucun code à écrire | par nœud : plus juste, mais un compteur à nous en contournant celui de River. Le nombre d'essais de chaque étape est enregistré : on pourra changer sans changer le modèle |
| Run en attente repris après une modification | **reprise soumise aux règles du rejeu** : la modification reste libre pendant l'attente | run `held` compté « en cours » : un jeton jamais reconnecté bloquerait la modification pendant toute la fenêtre de rétention |
| Rejeu d'un workflow désactivé ou en pause | **refusé** : « désactivé » veut dire « ne fais plus rien », et en pause le rejeu échouerait | autorisé : un run tournerait sur un workflow arrêté, et bloquerait sa modification (`409`, ADR 0007) |

## Décision

> Le connecteur classe chaque erreur en **temporaire** ou **définitive**. Une erreur temporaire est réessayée par
> River, avec un **budget d'essais par run**, et l'essai suivant **reprend au premier nœud non réussi**. Une erreur
> définitive, ou un budget épuisé, **arrête le run** : il passe en dead letter. Un **jeton refusé** met le run **en
> attente** de la reconnexion, puis reprend selon les **mêmes règles que le rejeu**. L'utilisateur **rejoue** un run
> de la dead letter avec la **définition actuelle** du workflow, à partir du premier nœud non réussi, si le workflow
> est actif et sans pause. Un run perdu par le worker est rattrapé par une **tâche périodique**, qui le passe en dead
> letter.

### Classement des erreurs

Le connecteur renvoie au worker un code d'erreur, un message lisible sans jeton ni secret, et l'indication
`retryable`. Le format est décrit dans le contrat interne (`server/contracts/connectors.yaml`).

Les codes forment une **liste fermée**, définie dans le contrat v0 (#32) et reprise par le contrat interne : un
connecteur choisit le code et `retryable`, mais n'en crée pas. Les clients traduisent le code, comme les codes `422`
de l'ADR 0007. Le message n'est pas traduit : les clients l'affichent comme détail, sous le code traduit.

Table par défaut, commune à tous les connecteurs, que chacun peut surcharger pour son service :

| Erreur | Classement |
| ------ | ---------- |
| Service en panne (`5xx`) | temporaire |
| Trop de requêtes (`429`, ou la limite propre au service) | temporaire |
| Réseau : connexion refusée ou coupée | temporaire |
| Délai dépassé | temporaire |
| Connecteurs injoignables, vu par le worker (ADR 0005) | temporaire |
| `missing_value`, réponse non conforme (ADR 0009) | définitif |
| `invalid_params` : key path hors déclaration à l'exécution, vérifié avant tout appel au service (ADR 0009) | définitif |
| Autres `4xx` : `400`, `403`, `404`, `422` | définitif |
| `401` sur un jeton renouvelable | traité dans le connecteur (ADR 0008) : un renouvellement et un seul nouvel essai |
| Jeton refusé : `invalid_grant`, `401` qui revient après le renouvellement, `401` sur un jeton qu'on ne peut pas renouveler (GitHub OAuth App), ou Subscription déjà « à reconnecter » | à part : Subscription « à reconnecter », run en attente ; sans appel au fournisseur dans le dernier cas |

Le jeton de notre OAuth App GitHub n'expire pas et n'a pas de refresh token (limites : ADR 0019) : une fois révoqué, il
ne renvoie que des `401`, jamais `invalid_grant`. Classer ce `401` définitif enverrait en dead letter chaque
run de chaque workflow GitHub, l'un après l'autre, sans que la Subscription passe jamais « à reconnecter ».

### Exécution et nouvel essai

- Le worker écrit le résultat de chaque nœud **dès qu'il réussit**, dans sa propre transaction. À chaque prise de la
  tâche, il parcourt le chemin de la définition actuelle et reprend au **premier nœud qui n'a pas réussi** ; les clés
  publiées des nœuds précédents sont relues en base. Cette règle vaut aussi pour la reprise d'un run en attente et
  pour le rejeu : un nœud ajouté avant le nœud en échec pendant une correction est donc exécuté.
- Le worker ne prend un run que s'il est `queued`, `retrying` ou `running`, par une seule écriture conditionnelle
  (`UPDATE … WHERE status IN …`) ; sinon, la tâche se termine sans rien exécuter. `running` en fait partie pour
  reprendre après un worker tué en plein run. Sans cette protection, un worker tué juste après avoir écrit `failed`
  laisserait à River une tâche à reprendre, et le service serait rappelé.
- Erreur temporaire : l'étape passe en échec avec son code, son message et son nombre d'essais, le run passe
  `retrying`, et le worker rend l'erreur à River, qui reprendra la tâche plus tard.
- Erreur définitive, ou erreur temporaire au dernier essai : l'étape passe en échec, les nœuds suivants du chemin
  `skipped`, le run `failed`, et la tâche se termine sans nouvel essai (`river.JobCancel`). Le run en `failed` est la
  dead letter (ADR 0010).
- Le nombre maximal d'essais et les délais sont des valeurs de configuration (#135). Un rejeu crée une nouvelle tâche,
  avec un budget complet. Après une condition, la règle est la même dans la branche prise.

### Jeton refusé en plein run

- Le nœud passe en échec avec le code du refus, sans nouvel essai, et le run passe `held` avec ses étapes réussies :
  c'est ce que l'ADR 0008 appelle « échouer sur ce nœud ». Seules les Subscriptions des réactions sont concernées.
- À la reconnexion, ce run suit la règle des autres runs en attente (ADR 0010) : avec « traiter », il reçoit une
  tâche et reprend au premier nœud non réussi ; avec « ignorer », ou s'il dépasse la fenêtre de rétention, il passe
  `ignored`.
- Un run `held` ne bloque pas la modification du workflow (cet ADR modifie l'ADR 0007 sur ce point). Sa reprise suit
  donc les règles du rejeu :
  - si le workflow est désactivé au moment de la reconnexion, le planificateur passe le run `ignored`, quel que soit
    le réglage de la pause : ce qui arrive pendant une désactivation est ignoré (ADR 0010). Cette règle vaut pour tous
    les runs en attente, ceux créés pendant la pause compris : elle complète l'ADR 0010, qui ne dit rien d'un
    workflow désactivé au moment de la reconnexion. Un workflow désactivé, modifié puis réactivé pendant l'attente
    est actif à la reconnexion : son run reprend, avec la règle suivante ;
  - à la prise de la tâche, si le nœud en échec a été supprimé, ou n'est plus dans la branche que le run avait prise,
    le worker passe le run `failed` (`node_removed`) sans rien exécuter. Il reste en dead letter pour qu'on voie ce
    qui a eu lieu, mais ne se rejoue pas (voir « Rejeu »).

### Run perdu par le worker

Une tâche périodique River, exécutée par le worker, cherche les runs en cours (`queued`, `running` ou `retrying`) dont
la tâche River est terminée, abandonnée ou annulée, ou n'existe plus. Les runs `queued` en font partie : un worker tué
avant d'avoir écrit `running` laisserait sinon un run bloqué. Chacun passe `failed` sur le premier nœud du chemin qui
n'a pas réussi, avec le code `worker_lost`, les nœuds suivants `skipped`, et se rejoue ensuite comme tout run de la
dead letter. Sa période est une valeur de configuration (#135).

### Rejeu

- Rejouer un run `failed` crée une nouvelle tâche River pour le même `run_id`, quel que soit son âge (ADR 0010). Le
  run repasse `queued`, et retourne en dead letter s'il échoue encore.
- L'API verrouille le run (`SELECT … FOR UPDATE`), vérifie qu'il est `failed`, le passe `queued` et insère la tâche
  River dans la même transaction. Deux rejeux simultanés, depuis le web et le mobile ou sur un double clic, ne créent
  donc qu'une tâche : le second trouve un run qui n'est plus `failed`, et il est refusé.
- Le rejeu reprend au premier nœud non réussi du chemin, avec la **définition actuelle** : paramètres actuels, nœuds
  ajoutés avant le nœud en échec compris, puis les nœuds qui le suivent aujourd'hui. Le nœud en échec est retrouvé
  par son identifiant stable (ADR 0007).
- Les résultats enregistrés d'un nœud déjà exécuté (le trigger, ou une réaction réussie) peuvent suivre une
  déclaration plus ancienne que l'actuelle : le nœud a été modifié depuis, ou son type a publié une nouvelle clé
  (changement compatible, ADR 0012). Une clé de la déclaration actuelle qui en est absente, ou qui y a un autre type,
  compte comme une valeur manquante pour un nœud qui la référence. Une clé que la déclaration actuelle ne publie
  pas reste un `invalid_params`. Règle complète : ADR 0009, complément du 2026-12-09.
- Le rejeu est **refusé** si le workflow est désactivé ou en pause, ou si le nœud en échec a été supprimé ou n'est
  plus dans la branche que le run avait prise.
- Parcours de correction : le run part en dead letter, l'utilisateur désactive le workflow, corrige, réactive, puis
  rejoue.

### Statuts

| Run | Signification |
| --- | ------------- |
| `queued` | tâche River créée, pas encore prise par le worker |
| `running` | le worker exécute les nœuds |
| `retrying` | un nœud a eu une erreur temporaire ; River reprendra la tâche plus tard |
| `succeeded` | tous les nœuds du chemin pris ont réussi |
| `failed` | arrêté par une erreur définitive, un budget épuisé, un nœud supprimé ou un worker perdu : la dead letter |
| `held` | en attente d'une reconnexion (ADR 0010, et jeton refusé en plein run) |
| `ignored` | écarté à la reconnexion, ou trop ancien (ADR 0010) |

| Étape | Signification |
| ----- | ------------- |
| `succeeded` | résultat enregistré ; pour une condition, la branche prise (ADR 0009) |
| `failed` | dernier essai en échec : code d'erreur, message sans secret, nombre d'essais |
| `skipped` | pas exécutée, parce qu'un nœud précédent a échoué |

La branche non prise n'a pas d'étape : elle se déduit de l'étape de la condition. Un run `queued`, `running` ou
`retrying` est un run « en cours » au sens de l'ADR 0007 : il bloque la modification du workflow. Un run `held` ne
l'est pas.

### ADR modifiés ou complétés

- **ADR 0007, modifié** : il refuse la modification d'un workflow tant qu'un run n'est pas terminé. Un run `held`
  n'est pas terminé, mais ne bloque pas la modification ; sa reprise suit les règles du rejeu (« Jeton refusé en plein
  run »).
- **ADR 0008, complété** : il ne traite que `invalid_grant` comme un refus définitif. Un `401` qui revient après le
  renouvellement, ou qui touche un jeton qu'on ne peut pas renouveler, a la même suite : Subscription « à
  reconnecter », run en attente (« Classement des erreurs »).
- **ADR 0010, complété** : un run en attente dont le workflow est désactivé au moment de la reconnexion passe
  `ignored`, quel que soit le réglage de la pause (« Jeton refusé en plein run »).
- **ADR 0010, table des droits modifiée** sur une ligne : l'API écrit le statut d'un run `failed` quand l'utilisateur
  le rejoue (`failed` vers `queued`), en plus de l'insertion de la tâche River qu'elle avait déjà. Les autres
  écritures tiennent dans les droits existants : le worker écrit les runs et lit les tâches River, et le
  planificateur écrit le statut des runs en attente.

Chacun de ces ADR renvoie vers celui-ci dans son statut.

### Raisons qui ont tranché

- **Une réaction réussie n'est jamais refaite** par un nouvel essai ni par un rejeu, grâce à la reprise au premier
  nœud non réussi et aux deux protections (prise conditionnelle du run, verrou du rejeu) : les seuls doublons possibles
  viennent d'un appel dont on ne connaît pas l'issue (délai dépassé, worker tué).
- **Aucun mécanisme nouveau** : les essais et les délais sont ceux de River, le run en attente et la dead letter ceux
  de l'ADR 0010.
- **Corriger puis rejouer** : la reprise au premier nœud non réussi avec la définition actuelle rend possible le
  scénario qu'ENG-RETRY démontre, et une correction ordinaire de paramètre.

## Preuve

PoC des 06 et 07/12 (`spikes/node-failure/POC.md`, code sur la branche `spike/node-failure`). Il part de celui de
l'ADR 0010 : River, PostgreSQL, un worker, et un faux connecteur qui simule aussi le service extérieur et compte les
effets réellement produits. Un run a trois réactions `r1 → r2 → r3`, les pannes sont programmées sur `r2`, avec 4
essais par run et 1 s doublée à chaque essai. Sur 11 scénarios, les principaux résultats :

- **aucune réaction réussie n'est refaite**, ni par un nouvel essai, ni par un rejeu, ni par la reprise d'un run en
  attente : `r1` n'a qu'un effet dans tous les scénarios ;
- **les deux `403` sont bien distingués** : la limite de requêtes est réessayée et réussit, le refus ordinaire arrête
  le run après 1 essai ;
- **budget épuisé, cause supprimée, rejeu** : `failed` après 4 essais (délais de 1, 2 puis 4 s), puis rejeu réussi ;
- **reprise d'un run en attente** : `ignored` si le workflow est désactivé, `node_removed` sans appel au connecteur si
  `r2` a été supprimé ;
- **délai dépassé** : réessayé, **deux** messages postés, le doublon accepté ci-dessous ;
- **worker tué pendant le dernier essai** : River abandonne la tâche sans rappeler le worker, et **le run reste
  `running`**. C'est ce trou qui justifie la tâche de rattrapage. Le PoC le rattrape à la main (`cli sweep`) : il en
  prouve la règle, pas le déclenchement périodique.

Non couvert : la condition, le refus du rejeu pendant une pause (écrit, pas joué), les deux protections contre une
exécution en double (dans le code, mais aucun scénario ne joue deux rejeux simultanés ni une tâche reprise sur un run
déjà terminé), le `401` d'un jeton qu'on ne peut pas renouveler, un nœud ajouté avant le nœud en échec, la tâche
périodique de rattrapage, la fenêtre de rétention des runs en attente, les rôles PostgreSQL de l'ADR 0005, et les
codes réels de chaque service.

## Conséquences

- **Positives :**
  - une seule règle après un échec, sans échec en cascade ;
  - un nouvel essai, un rejeu ou une reprise ne refait jamais une réaction qui a réussi ;
  - aucun code de retry à écrire : River fournit les essais, les délais et la reprise après un arrêt du worker ;
  - l'utilisateur corrige un paramètre puis rejoue, sans perdre ce qui a déjà été fait.
- **Négatives :**
  - **doublon possible** après un délai dépassé ou un worker tué en plein appel : l'effet a pu avoir lieu, et le
    nœud est retenté. La protection relève de #136. Tant qu'elle n'est pas livrée, ou si ENG-RETRY est abandonné à
    M2, une REAction peut être exécutée deux fois. Nous le disons dans la doc.
  - **un échec arrête aussi les réactions indépendantes** du nœud en échec.
  - **budget par run** : un nœud tardif dispose de moins d'essais qu'un nœud du début.
  - **un run rejoué après modification mêle deux versions** du workflow, et **un run ignoré peut rester à moitié
    fait** : l'historique doit montrer les deux.
  - **un run en attente peut ne jamais reprendre** : ignoré si le workflow est désactivé à la reconnexion, en dead
    letter si le nœud en échec a été supprimé. Les clients doivent expliquer ce refus, comme celui d'un rejeu sur un
    workflow désactivé.
  - **un run perdu par le worker reste bloqué** jusqu'à ce que River abandonne sa tâche, puis jusqu'au passage de la
    tâche de rattrapage ; pendant ce temps, il bloque la modification du workflow.
  - **chaque connecteur classe ses erreurs** : un classement faux donne des essais inutiles ou une dead letter
    prématurée. À décrire dans `HOWTOCONTRIBUTE.md` (#109).
  - **une écriture en base par nœud réussi et par essai en échec**, et **un écrivain de plus pour les runs** : l'API,
    pour le rejeu.
  - **les nouveaux essais dépendent de River**. River est la file du produit de base : le découpage de l'ADR 0005
    sépare le planificateur du worker, et l'ADR 0010 fait passer le travail de l'un à l'autre par elle. ENG-ASYNC et
    ENG-RETRY s'appuient tous deux sur cette file, sans broker, et ENG-RETRY n'exige donc pas ENG-ASYNC. Le coût :
    les essais suivent ce que River sait faire (budget par tâche, donc par run), et changer de file obligerait à les
    réécrire.
- **Neutres :**
  - nombre d'essais, délais, respect d'un délai imposé par le service (`Retry-After`) et période du rattrapage :
    #135, en configuration ;
  - protection contre les doublons : #136 ; inspection et rejeu dans les clients : #137 ;
  - statuts du run et de l'étape (`held` et `ignored` compris), et liste fermée des codes d'erreur, `worker_lost` et
    `node_removed` compris : contrat v0 (#32) ; format de l'erreur des connecteurs :
    `server/contracts/connectors.yaml` ;
  - description de la sémantique d'échec dans `docs/architecture/` : #60 ; durée de conservation des runs, dead
    letter comprise : ADR SEC-GDPR.
