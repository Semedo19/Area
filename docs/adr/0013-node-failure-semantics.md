# 0013. Échec d'un nœud en cours de run : nouvel essai, arrêt et rejeu

- **Statut :** Proposé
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
  - 0008 : après un refus définitif du jeton (`invalid_grant`), un run en cours « échoue sur ce nœud » ;
  - 0009 : `missing_value` et une réponse non conforme sont des échecs définitifs, jamais réessayés ;
  - 0010 : statuts « en attente » et « ignoré », dead letter portée par le run, politique de retry.
- ENG-RETRY demande des nouveaux essais bornés, à délais croissants, annoncés avant la panne, sans broker et sans
  jamais exiger ENG-ASYNC, une protection contre les doublons, une dead letter qu'on inspecte et qu'on rejoue, une
  politique en configuration, et une explication du lien entre nouvel essai, persistance et idempotence.
  Cette feature est classée Could et peut être abandonnée à M2 : cet ADR doit tenir sans elle.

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
| Définitif | jamais de doublon automatique | une coupure réseau finit en dead letter |
| Selon la REAction, déclarée dans `about.json` | le plus juste | un champ de plus dans le catalogue (ADR 0012) ; ni le message Discord ni la création d'issue ne seraient réessayés |

### Suite du run après un échec définitif

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Arrêter le run** | aucun échec en cascade ; historique et rejeu simples | les réactions suivantes n'ont pas lieu, même indépendantes |
| Continuer les réactions suivantes | plus de travail fait | une réaction qui lit une clé du nœud en échec échoue à son tour (ADR 0009) ; le rejeu ne sait plus quoi reprendre |
| Réglage « continuer si j'échoue » par réaction | le plus souple | un champ de plus dans le modèle, le contrat et le builder ; les échecs en cascade restent à gérer |

### Point de reprise d'un nouvel essai

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Au nœud en échec** | une réaction réussie n'est jamais refaite par un nouvel essai | le résultat de chaque nœud s'écrit dès sa réussite |
| Tout le run | le plus simple | chaque essai refait les réactions déjà réussies |

### Budget d'essais

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Par run**, le compteur de River | aucun code à écrire : River compte et calcule les délais | un nœud tardif dispose de moins d'essais |
| Par nœud | « chaque nœud a N essais » | un compteur à nous, et celui de River à contourner |

### Jeton refusé en plein run

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Run « en attente »**, repris à la reconnexion selon le réglage de la pause | le mécanisme de 0010, sans rien de nouveau ; même sort que les runs créés pendant la pause | un run ignoré reste à moitié fait |
| Dead letter, rejeu manuel | le plus simple | contrairement aux runs créés pendant la pause, celui-là ne repart pas seul : perdu si l'utilisateur oublie |
| Erreur temporaire | rien à écrire | sans reconnexion, chaque essai échoue pareil : le budget s'épuise pour rien |

### Run en attente repris après une modification du workflow

Un run `held` n'est pas « en cours » au sens de l'ADR 0007 : pendant l'attente, l'utilisateur peut désactiver le
workflow, le modifier, et même supprimer le nœud en échec.

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Reprise soumise aux règles du rejeu** | une seule règle pour reprendre un run interrompu ; la modification reste libre | un run repris peut être ignoré ou finir en dead letter au lieu de reprendre |
| Run `held` compté « en cours » | la définition ne change jamais pendant un run | le workflow ne se modifie plus jusqu'à la reconnexion, ou jusqu'à la fin de la fenêtre de rétention si elle ne vient pas |

### Rejeu après une modification du workflow

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Définition actuelle, reprise au nœud en échec** | permet de corriger un paramètre puis de rejouer | un run mêle deux versions du workflow |
| Refusé si le workflow a changé | jamais de mélange de versions | seules les pannes extérieures se rejouent |
| Tout rejouer avec la nouvelle définition | pas de mélange de versions | refait les réactions déjà réussies |

### Rejeu d'un workflow désactivé ou en pause

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Refusé** | « désactivé » veut dire « ne fais plus rien » ; en pause, le rejeu échouerait | réactiver avant de rejouer |
| Autorisé | tester une correction sans réactiver | un run tourne sur un workflow arrêté, et bloque sa modification (`409`, ADR 0007) |

### Rattrapage d'un run perdu par le worker

Un worker tué pendant le dernier essai laisse le run `running` : River abandonne la tâche sans rappeler le worker
(voir la preuve).

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Tâche périodique River, exécutée par le worker** | aucun processus de plus ; le worker écrit déjà les runs ; River n'insère la tâche qu'une fois, même avec plusieurs workers | un run perdu reste bloqué jusqu'au passage suivant |
| Le planificateur, à chaque cycle | il tourne déjà en boucle | il devrait écrire le statut de n'importe quel run : son rôle déborde sur celui du worker (ADR 0010) |
| Le worker, à son démarrage | le plus simple | rien n'est rattrapé tant qu'aucun worker ne redémarre |

## Décision

> Le connecteur classe chaque erreur en **temporaire** ou **définitive**. Une erreur temporaire est réessayée par
> River, avec un **budget d'essais par run**, et l'essai suivant **reprend au nœud en échec**. Une erreur définitive,
> ou un budget épuisé, **arrête le run** : il passe en dead letter. Un **jeton refusé** met le run **en attente** de
> la reconnexion, puis reprend selon les **mêmes règles que le rejeu**. L'utilisateur **rejoue** un run de la dead
> letter avec la **définition actuelle** du workflow, à partir du nœud en échec, si le workflow est actif et sans
> pause. Un run perdu par le worker est rattrapé par une **tâche périodique**, qui le passe en dead letter.

### Classement des erreurs

Le connecteur renvoie au worker un code d'erreur, un message lisible sans jeton ni secret, et l'indication
`retryable`. Le format est décrit dans le contrat interne (`server/contracts/connectors.yaml`). Table par défaut,
commune à tous les connecteurs, que chacun peut surcharger pour son service :

| Erreur | Classement |
| ------ | ---------- |
| Service en panne (`5xx`) | temporaire |
| Trop de requêtes (`429`, ou la limite propre au service) | temporaire |
| Réseau : connexion refusée ou coupée | temporaire |
| Délai dépassé | temporaire |
| Connecteurs injoignables, vu par le worker (ADR 0005) | temporaire |
| `missing_value`, réponse non conforme (ADR 0009) | définitif |
| Autres `4xx` : `400`, `403`, `404`, `422` | définitif |
| `401` | traité dans le connecteur (ADR 0008) : un renouvellement et un essai ; un nouveau `401` est définitif |
| Jeton refusé (`invalid_grant`), ou Subscription déjà « à reconnecter » | à part : run en attente |

Quand la Subscription est déjà « à reconnecter », le connecteur répond sans appeler le fournisseur.

### Exécution et nouvel essai

- Le worker écrit le résultat de chaque nœud **dès qu'il réussit**, dans sa propre transaction. L'ADR 0007 faisait
  déjà enregistrer à chaque étape son résultat ; cet ADR fixe le moment de l'écriture.
- À chaque prise de la tâche, le worker reprend au premier nœud du chemin qui n'a pas réussi. Les nœuds précédents ne
  sont pas rejoués : leurs clés publiées sont relues en base.
- Erreur temporaire : l'étape passe en échec avec son code, son message et son nombre d'essais, le run passe
  `retrying`, et le worker rend l'erreur à River, qui reprendra la tâche plus tard.
- Erreur définitive, ou erreur temporaire au dernier essai du budget : le worker marque l'étape en échec, les nœuds
  suivants du chemin `skipped`, le run `failed`, et termine la tâche sans nouvel essai (`river.JobCancel`). Le run en
  `failed` est la dead letter (ADR 0010).
- Le budget est celui de la tâche River : le nombre maximal d'essais et les délais sont des valeurs de configuration
  (#135). Un rejeu crée une nouvelle tâche, avec un budget complet.
- Après une condition, la règle est la même dans la branche prise.

### Jeton refusé en plein run

- Le nœud passe en échec avec le code du refus, sans nouvel essai, et le run passe `held` avec ses étapes réussies.
  C'est ce que l'ADR 0008 appelle « échouer sur ce nœud ».
- À la reconnexion, ce run suit la règle des autres runs en attente (ADR 0010) : avec « traiter », il reçoit une
  tâche et reprend au nœud en échec ; avec « ignorer », ou s'il dépasse la fenêtre de rétention, il passe `ignored`.
- Seules les Subscriptions des réactions sont concernées : le trigger n'est pas exécuté par le worker.
- Un run `held` ne bloque pas la modification du workflow. Sa reprise suit donc les règles du rejeu :
  - si le workflow est désactivé au moment de la reconnexion, le planificateur passe le run `ignored` au lieu de lui
    donner une tâche, quel que soit le réglage de la pause : ce qui arrive pendant une désactivation est ignoré (ADR
    0010), et un workflow désactivé ne fait plus rien. Cette règle vaut pour tous les runs en attente, ceux créés
    pendant la pause (ADR 0010) compris. Un workflow désactivé, modifié puis réactivé pendant l'attente est actif à
    la reconnexion : son run reprend, avec la règle suivante ;
  - à la prise de la tâche, le worker reprend avec la définition actuelle. Si le nœud en échec a été supprimé, ou
    n'est plus dans la branche que le run avait prise, le run passe `failed` (`node_removed`) sans rien exécuter :
    il rejoint la dead letter, où l'utilisateur voit ce qui a eu lieu. Comme tout run dont le nœud en échec a été
    supprimé, il ne se rejoue pas (voir « Rejeu »).

### Run perdu par le worker

- Une tâche périodique River, exécutée par le worker, cherche les runs en cours (`queued`, `running` ou `retrying`)
  dont la tâche River est terminée, abandonnée (`discarded`) ou annulée, ou n'existe plus. Les runs `queued` en font
  partie : un worker tué avant d'avoir écrit `running` laisserait sinon un run bloqué. Chacun passe `failed` sur le
  premier nœud du chemin qui n'a pas réussi, avec le code `worker_lost`, et les nœuds suivants `skipped`. Il se
  rejoue ensuite comme tout run de la dead letter.
- Sa période est une valeur de configuration (#135). Un run perdu reste donc bloqué jusqu'à ce que River ait
  abandonné sa tâche, puis jusqu'au passage suivant de la tâche périodique.

### Rejeu

- Rejouer un run `failed` crée une nouvelle tâche River pour le même `run_id`, quel que soit son âge (ADR 0010). Le
  run repasse `queued`. S'il échoue encore, il retourne en dead letter.
- Le rejeu reprend au nœud en échec, retrouvé par son identifiant stable (ADR 0007), avec la **définition actuelle** :
  ses paramètres actuels, puis les nœuds qui le suivent aujourd'hui. Les nœuds qui le précèdent ne sont pas rejoués.
- Le rejeu est **refusé** si :
  - le workflow est désactivé ou en pause ;
  - le nœud en échec a été supprimé, ou n'est plus dans la branche que le run avait prise.
- Si la modification a retiré une clé qu'un nœud suivant utilise, ce nœud échoue avec `missing_value` (ADR 0009).
- Parcours de correction : le run part en dead letter, l'utilisateur désactive le workflow, corrige, réactive, puis
  rejoue.

### Statuts

Run :

| Statut | Signification |
| ------ | ------------- |
| `queued` | tâche River créée, pas encore prise par le worker |
| `running` | le worker exécute les nœuds |
| `retrying` | un nœud a eu une erreur temporaire ; River reprendra la tâche plus tard |
| `succeeded` | tous les nœuds du chemin pris ont réussi |
| `failed` | arrêté par une erreur définitive ou un budget épuisé : la dead letter |
| `held` | en attente d'une reconnexion (ADR 0010, et jeton refusé en plein run) |
| `ignored` | écarté à la reconnexion, ou trop ancien (ADR 0010) |

Étape :

| Statut | Signification |
| ------ | ------------- |
| `succeeded` | résultat enregistré ; pour une condition, la branche prise (ADR 0009) |
| `failed` | dernier essai en échec : code d'erreur, message sans secret, nombre d'essais |
| `skipped` | pas exécutée, parce qu'un nœud précédent a échoué |

La branche non prise n'a pas d'étape : elle se déduit de l'étape de la condition. Un run `queued`, `running` ou
`retrying` est un run « en cours » au sens de l'ADR 0007 : il bloque la modification du workflow.

### Droits des rôles

Cet ADR **modifie la table des droits de l'ADR 0010** sur une ligne : l'API écrit le statut d'un run `failed` quand
l'utilisateur le rejoue (`failed` vers `queued`), en plus de l'insertion de la tâche River qu'elle avait déjà. Les
autres écritures de cet ADR tiennent dans les droits existants : le worker écrit les runs et lit les tâches River, et
le planificateur écrit le statut des runs en attente.

### Raisons qui ont tranché

- **Une réaction réussie n'est jamais refaite** par un nouvel essai ni par un rejeu : les seuls doublons possibles
  viennent d'un appel dont on ne connaît pas l'issue (délai dépassé, worker tué).
- **Aucun mécanisme nouveau** : les essais et les délais sont ceux de River, le run en attente et la dead letter ceux
  de l'ADR 0010.
- **Corriger puis rejouer** : la reprise au nœud en échec avec la définition actuelle rend possible le scénario
  qu'ENG-RETRY démontre, et une correction ordinaire de paramètre.

Options écartées, pour ce projet :
- **Classement par le worker** : il ne voit que la réponse des connecteurs, et classerait mal les codes propres à un
  service.
- **Délai dépassé définitif** : une coupure passagère finirait en dead letter, ce qu'ENG-RETRY demande justement
  d'éviter. **Déclaration par REAction** : presque aucune REAction ne serait réessayée.
- **Continuer après un échec**, ou **réglage par réaction** : des échecs en cascade par les clés manquantes, et un
  rejeu sans règle simple. Le réglage pourra venir par une révision de cet ADR.
- **Rejouer tout le run** à chaque essai : un doublon de chaque réaction réussie, à chaque essai.
- **Budget par nœud** : plus juste, mais un compteur à écrire en contournant celui de River. Le nombre d'essais de
  chaque étape est enregistré : on pourra changer de budget sans changer le modèle.
- **Jeton refusé en dead letter** : le run interrompu ne suivrait pas le réglage de la pause, contrairement à ceux
  créés pendant la pause.
- **Run `held` compté « en cours »** : un jeton jamais reconnecté bloquerait la modification du workflow pendant
  toute la fenêtre de rétention.
- **Rattrapage par le planificateur** : il écrirait le statut de runs qui ne sont pas en attente, ce que l'ADR 0010
  réserve au worker. **Rattrapage au démarrage du worker** : un run perdu attendrait un redémarrage qui peut ne jamais
  venir.
- **Refuser le rejeu d'un workflow modifié** : seules les pannes extérieures se rejoueraient.

## Preuve

Le PoC (`spikes/node-failure/POC.md`) part de celui de l'ADR 0010 : River, PostgreSQL, un worker, et un faux
connecteur qui simule aussi le service extérieur. Un run a trois réactions `r1 → r2 → r3`, les pannes sont
programmées sur `r2`, et le faux service compte les effets réellement produits. Politique : 4 essais par run, 1 s
doublée à chaque essai.

Résultats du 06/12, relancés le 07/12 avec deux scénarios de plus :

| Scénario | Résultat |
| -------- | -------- |
| `r2` : 503 deux fois, puis rétablissement | run réussi au 3ᵉ essai de `r2`, délais +1,1 s et +2,2 s ; `r1` exécutée une fois |
| `r2` : 404 (salon supprimé) | run `failed` après 1 essai, `r3` `skipped` |
| `r2` : 403 de limite de requêtes / 403 ordinaire | le premier est réessayé et réussit, le second arrête le run après 1 essai |
| `r2` : 503 à chaque essai, puis cause supprimée et rejeu | `failed` après 4 essais (+1,6 s, +2,1 s, +4,2 s) ; le rejeu réussit, `r1` toujours exécutée une fois |
| rejeu avec le workflow désactivé, puis après correction du salon et réactivation | refusé, puis réussi avec le nouveau salon ; `r1` exécutée une fois |
| rejeu après suppression du nœud en échec | refusé |
| jeton refusé sur `r2`, ou Subscription déjà « à reconnecter » | run `held` après 1 essai ; à la reconnexion, « traiter » reprend à `r2` sans refaire `r1`, « ignorer » passe `ignored` à moitié fait |
| jeton refusé sur `r2`, workflow désactivé pendant l'attente, reconnexion | run `ignored` malgré « traiter » |
| jeton refusé sur `r2`, `r2` supprimé pendant l'attente, reconnexion | run `failed` (`node_removed`) sans appel au connecteur, `r3` `skipped` ; rejeu refusé |
| `r2` poste le message mais répond après le délai | réessayé, run réussi, **deux** messages postés : le doublon accepté ci-dessous |
| worker tué pendant le dernier essai | River abandonne la tâche (`discarded`) sans rappeler le worker : **le run reste `running`** |

Le dernier scénario montre un trou : sans rattrapage, un tel run ne part jamais en dead letter et bloque la
modification du workflow. Le PoC le rattrape à la main (`cli sweep`) : le run passe `failed` sur le premier nœud non
réussi, avec le code `worker_lost`, puis se rejoue normalement. Cet ADR confie ce rattrapage à une tâche périodique
River ; le PoC n'en prouve que la règle, pas le déclenchement périodique.

Non couvert par le PoC : la condition (rejeu refusé si le nœud n'est plus dans la branche prise), le refus du rejeu
pendant une pause (écrit, mais pas joué), la tâche périodique de rattrapage, la fenêtre de rétention des runs en
attente, les rôles PostgreSQL de l'ADR 0005, et les codes réels de chaque service.

## Conséquences

- **Positives :**
  - une seule règle après un échec, sans échec en cascade ;
  - un nouvel essai ou un rejeu ne refait jamais une réaction qui a réussi ;
  - aucun code de retry à écrire : River fournit les essais, les délais et la reprise après un arrêt du worker ;
  - l'utilisateur corrige un paramètre puis rejoue, sans perdre ce qui a déjà été fait ;
  - les clients montrent l'état réel d'un run, nouvel essai compris.
- **Négatives :**
  - **doublon possible** après un délai dépassé ou un worker tué en plein appel : l'effet a pu avoir lieu, et le
    nœud est retenté. La protection relève de #136. Tant qu'elle n'est pas livrée, ou si ENG-RETRY est abandonné à
    M2, une REAction peut être exécutée deux fois. Nous le disons dans la doc.
  - **un échec arrête aussi les réactions indépendantes** du nœud en échec.
  - **budget par run** : un nœud tardif dispose de moins d'essais qu'un nœud du début, et ses délais partent plus
    haut.
  - **un run rejoué après modification mêle deux versions** du workflow : l'historique doit le signaler.
  - **un run ignoré peut rester à moitié fait** après une pause : les réactions réussies avant le refus du jeton ne
    sont pas annulées. L'historique doit le montrer.
  - **chaque connecteur classe ses erreurs** : un classement faux donne des essais inutiles ou une dead letter
    prématurée. À décrire dans `HOWTOCONTRIBUTE.md` (#109).
  - **une écriture en base par nœud réussi et par essai en échec**, au lieu d'une seule à la fin du run.
  - **réactiver avant de rejouer** : les clients doivent expliquer le refus.
  - **l'API écrit désormais le statut d'un run**, pour le rejeu : les runs ont un écrivain de plus que dans l'ADR
    0010.
  - **un run `held` peut ne jamais reprendre** : il est ignoré si le workflow est désactivé à la reconnexion, et
    finit en dead letter si l'utilisateur a supprimé le nœud en échec. Les clients doivent expliquer pourquoi.
  - **ENG-RETRY s'appuie sur la file d'ENG-ASYNC** : le sujet demande qu'ENG-RETRY n'exige jamais ENG-ASYNC. River
    ne repose que sur PostgreSQL, sans broker, et ENG-ASYNC est un Must : les deux features sont livrées ensemble.
    Si ENG-ASYNC était abandonné, les nouveaux essais seraient à réécrire.
  - **un run perdu par le worker reste bloqué** jusqu'à ce que River abandonne sa tâche, puis jusqu'au passage de
    la tâche de rattrapage ; pendant ce temps, il bloque la modification du workflow.
- **Neutres :**
  - nombre d'essais, délais, respect d'un délai imposé par le service (`Retry-After`) et période de la tâche de
    rattrapage : #135, en configuration ;
  - codes d'échec qui ne viennent pas d'un connecteur (`worker_lost`, `node_removed`) à ajouter au contrat v0 (#32),
    avec les statuts ;
  - mécanisme de protection contre les doublons : #136 ; inspection et rejeu dans les clients : #137 ;
  - statuts du run et de l'étape à ajouter au contrat v0 (#32), avec `held` et `ignored` ;
  - format de l'erreur renvoyée par les connecteurs : contrat interne `server/contracts/connectors.yaml` ;
  - description de la sémantique d'échec dans `docs/architecture/` : #60 ;
  - durée de conservation des runs, dead letter comprise : ADR SEC-GDPR.
