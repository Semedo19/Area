# Sémantique d'échec

État au 29/12/2026. Cette page décrit ce qui se passe quand un nœud échoue en cours de run, tel que l'ADR 0013
le fixe, avec les ADR 0005 (services), 0008 (jetons délégués), 0009 (valeur manquante) et 0010 (file et runs en
attente). Le modèle de workflow est dans [sa propre page](workflow-model.md), le parcours d'un run dans
[le moteur](engine.md).

**Deux règles décidées ne sont pas encore écrites dans le serveur** : le rejeu (§7, #281) et le rattrapage d'un run
perdu (§8, #91). Le §11 donne l'état de chaque élément.

## 1. En bref

- Le connecteur classe chaque erreur : **temporaire**, **définitive**, ou **jeton refusé**.
- Une erreur temporaire est **réessayée** par River, avec un budget d'essais **par run**. L'essai suivant reprend au
  **premier nœud qui n'a pas réussi**.
- Une erreur définitive, ou un budget épuisé, **arrête le run** : il passe `failed`, c'est la **dead letter**. Les
  nœuds suivants ne sont pas exécutés.
- Un jeton refusé met le run **en attente** (`held`) de la reconnexion du service.
- L'utilisateur **rejoue** un run `failed`, avec la définition actuelle du workflow, à partir du premier nœud qui n'a
  pas réussi.
- Un run perdu par le worker sera rattrapé par une **tâche périodique**, qui le passera `failed` (#91).

Garantie centrale : **une réaction réussie n'est jamais refaite**, ni par un nouvel essai, ni par un rejeu, ni par la
reprise d'un run en attente. Un doublon reste possible dans un seul cas : un appel dont on ne connaît pas l'issue
(§10).

## 2. Où un échec peut se produire

| Nœud | Peut-il échouer dans un run ? |
| ---- | ----------------------------- |
| trigger | non : il ne fait pas partie de l'exécution. Le planificateur a copié ses données dans le run à sa création. Un polling en erreur ne crée aucun run, et une occurrence non conforme à la déclaration de l'Action n'en crée pas (ADR 0010, `server/internal/node`) |
| condition | rarement : elle n'appelle aucun service, et une valeur manquante ne la fait pas échouer, elle prend une branche (ADR 0009). Elle échoue sur un key path de `left` hors déclaration (`invalid_params`, ADR 0009), ou quand le worker la perd (`worker_lost`, §8) |
| réaction | oui : c'est le seul nœud qui appelle un service, et chaque réaction a un effet de bord |

## 3. Classement des erreurs

Le connecteur connaît son service : c'est lui qui choisit le code et l'indication `retryable`, dans une **liste
fermée** de codes définie par le contrat (`StepErrorCode`). Il n'en crée pas. Il part d'une table commune, qu'il peut
surcharger pour son service : GitHub signale sa limite de requêtes par un `403`, que seul son connecteur sait
reconnaître comme `rate_limited`. Dans le code, un type de nœud renvoie `node.Temporary` ou `node.Permanent`
(`server/internal/node/errors.go`).

| Code | Cause | Classement par défaut |
| ---- | ----- | --------------------- |
| `service_unavailable` | le service répond `5xx` | temporaire |
| `rate_limited` | trop de requêtes (`429`, ou la limite propre au service) | temporaire |
| `network_error` | connexion refusée ou coupée | temporaire |
| `timeout` | délai dépassé, de notre côté ou du service (`408`) | temporaire |
| `connectors_unavailable` | service des connecteurs injoignable, vu par le worker | temporaire |
| `missing_value` | key path manquant dans un paramètre qui n'est pas du texte (ADR 0009) | définitif |
| `invalid_response` | réponse du service inutilisable : non conforme à la déclaration du nœud (ADR 0009), plus grosse que 5 Mio, ou redirection vers un autre hôte (`server/internal/outbound`) | définitif |
| `invalid_params` | paramètres refusés juste avant l'appel, après la substitution ; key path hors déclaration à l'exécution, `left` de la condition compris (ADR 0009) | définitif |
| `bad_request` | le service refuse la requête (`400`, `422`) | définitif |
| `forbidden` | le service refuse l'accès (`403`) | définitif |
| `not_found` | la ressource visée n'existe pas (`404`) | définitif |
| `unknown_node_type` | type de nœud absent du catalogue des connecteurs à l'exécution | définitif |
| `node_removed` | nœud en échec supprimé, ou hors de la branche prise, à la reprise | définitif |
| `worker_lost` | run perdu par le worker, rattrapé par la tâche périodique | définitif |
| `token_rejected` | jeton refusé pour de bon | à part : run `held` (§6) |

Une erreur définitive se reproduirait à l'identique : la réessayer userait le budget pour rien. Le message qui
accompagne le code est lisible, sans jeton ni secret, et n'est pas traduit : les clients traduisent le code et
affichent le message en détail.

Un `401` n'arrive pas au worker tel quel. Le connecteur renouvelle le jeton, s'il est renouvelable, et refait l'appel
une fois (ADR 0008). Il conclut à un jeton refusé (`token_rejected`) sur :
- `invalid_grant` au renouvellement ;
- un `401` qui revient après le renouvellement ;
- un `401` sur un jeton qu'on ne peut pas renouveler. Le jeton de notre OAuth App GitHub n'expire pas et n'a pas de
  refresh token (limites : ADR 0019) : révoqué, il ne renvoie que des `401`. Classer ce `401` définitif
  enverrait en dead letter chaque run de chaque workflow GitHub, sans que l'utilisateur soit jamais invité à
  reconnecter le service ;
- une Subscription déjà à reconnecter, sans appel au fournisseur.

Mise en œuvre (#82), dans les connecteurs, pour l'exécution d'une REAction comme pour l'interrogation d'une Action :
- un jeton d'accès qui expire dans moins d'une minute est renouvelé avant l'appel. Après un `401`, le jeton est
  renouvelé, puis l'appel est refait une fois. Un `401` ne prouve rien d'autre qu'un refus : le service n'a rien fait,
  et refaire l'appel ne double pas la REAction ;
- le renouvellement tient le verrou de la ligne `subscription` (`SELECT … FOR UPDATE`), de la lecture à l'écriture. Il
  ne présente le refresh token que si la ligne est encore celle lue avant l'appel (même `xmin`, comme pour la mise en
  pause). Sinon, un autre appel l'a déjà renouvelée, ou l'utilisateur a relié le service entre-temps : le nouveau
  jeton est utilisé tel quel. Le verrou reste tenu pendant l'appel au fournisseur, dans le délai de 12 s de
  l'opération ;
- les nouveaux jetons sont chiffrés comme à la liaison (ADR 0027). Un refresh token absent de la réponse garde
  l'ancien (Google), un nouveau le remplace (refresh token à usage unique). Un refresh token altéré en base n'est
  jamais présenté : `token_rejected`, et la Subscription est mise en pause ;
- échec du renouvellement : `invalid_grant` ou `invalid_scope`, qu'une nouvelle liaison peut corriger, donnent
  `token_rejected`, et la Subscription passe à reconnecter. Un service qui ne répond pas, une réponse en `5xx` ou
  illisible donnent `service_unavailable` (`timeout` si le délai est dépassé), temporaires. Un `429` donne
  `rate_limited`, temporaire, même si son corps porte une erreur OAuth2 : une limite n'est pas un refus. Un client de
  ce serveur refusé (`invalid_client`…) ou une requête qu'il a mal formée (`invalid_request`,
  `unsupported_grant_type`) donnent `forbidden`, définitif et journalisé en erreur, sans pause : relier le service ne
  servirait à rien tant que le serveur est faux ;
- une fois que le fournisseur a répondu, les nouveaux jetons sont écrits et la transaction validée même si le délai de
  l'opération expire ou si le run est annulé entre-temps (5 s au plus pour cette écriture). Sans cela, un refresh token
  à usage unique serait perdu, et la Subscription finirait à reconnecter ;
- le journal note chaque renouvellement (`access token renewed`, service et nouvelle expiration), jamais un jeton ni
  le secret du client.

## 4. Déroulé d'un run

1. Le planificateur crée le run `queued` et sa tâche River, dans la transaction qui enregistre l'occurrence
   (ADR 0010). Si le workflow est en pause à cause d'une réaction, il crée le run `held`, sans tâche.
2. Le worker prend la tâche, et passe le run `running` par une seule écriture conditionnelle, valable seulement si le
   run est `queued`, `retrying` ou `running`. Sinon, la tâche se termine sans rien exécuter : un run déjà terminé
   n'est jamais réexécuté.
3. Le worker parcourt le chemin de la **définition actuelle** du workflow. Il exécute chaque nœud qui n'a pas d'étape
   réussie, et relit en base les clés publiées des nœuds déjà réussis.
4. Chaque nœud réussi est écrit **tout de suite**, dans sa propre transaction : clés publiées, nombre d'essais,
   `missing_values` ; pour la condition, la branche prise et `left_missing`.
5. Quand tous les nœuds du chemin ont réussi, le run passe `succeeded`. C'est le cas aussi quand la branche prise est
   vide : un filtre qui écarte un élément finit en succès, sans réaction après la condition.

Quand un nœud échoue :

| Erreur | Étape du nœud | Run | Nœuds suivants | Tâche River |
| ------ | ------------- | --- | -------------- | ----------- |
| temporaire, essais restants | `failed` : code, message, nombre d'essais | `retrying` | pas d'étape | rendue en erreur : River la reprendra plus tard |
| temporaire au dernier essai, ou définitive | `failed` | `failed` (dead letter) | `skipped` | terminée sans nouvel essai (`river.JobCancel`) |
| jeton refusé | `failed`, `token_rejected` | `held` | pas d'étape | terminée ; une nouvelle sera créée à la reprise |

Après une condition, la règle est la même dans la branche prise. La branche non prise n'a jamais d'étape : elle se
déduit de l'étape de la condition.

### Exemples sur le workflow MVP

`node_1` est la condition, `node_2` et `node_3` la branche `then`, `node_4` la branche `else`.

| Scénario | `node_1` | `node_2` | `node_3` | `node_4` | Run |
| -------- | -------- | -------- | -------- | -------- | --- |
| label `bug`, tout réussit | `then` | réussi | réussi | | `succeeded` |
| pas de label `bug` | `else` | | | réussi | `succeeded` |
| Discord en panne au premier essai, rétabli au deuxième | `then` | réussi, 2 essais | réussi | | `retrying`, puis `succeeded` |
| Discord en panne jusqu'au dernier essai | `then` | `failed`, `service_unavailable` | `skipped` | | `failed` |
| jeton GitHub révoqué | `then` | réussi | `failed`, `token_rejected` | | `held` |
| issue supprimée avant le commentaire | `else` | | | `failed`, `not_found` | `failed` |

Une case vide : pas d'étape pour ce nœud.

## 5. Nouvel essai

- Les essais et leurs délais croissants sont ceux de River. Un run a 5 essais (`jobs.MaxAttempts`) : avec les délais de
  River, il arrive en dead letter environ 6 minutes après le premier échec. L'ADR 0013 prévoyait ces valeurs en
  configuration (#135) : elles restent des constantes, ENG-RETRY étant sortie de la sélection le 14/12.
- Un essai dure au plus 5 minutes (`jobs.RunTimeout`, au lieu de la minute de River par défaut), de quoi exécuter un
  workflow de 4 réactions ou plus. Les délais s'emboîtent pour que le worker ne coupe jamais une REAction que les
  connecteurs exécutent encore, ce qui la ferait exécuter deux fois au nouvel essai : chaque appel à un service est
  borné par `OUTBOUND_TIMEOUT` (15 s par défaut, et au plus) ; les connecteurs coupent toute la REAction à 12 s
  (`config.ReactionTimeout`), avant que leur serveur n'abandonne la réponse (15 s) ; le worker attend cette réponse
  30 s. Une REAction coupée échoue en `timeout`, temporaire. Au-delà des 5 minutes, River coupe l'essai : le nœud en cours échoue en
  `timeout`, temporaire, et cet échec est enregistré malgré la coupure. Il en va de même quand un arrêt du worker coupe
  l'essai.
- Le budget est **par run** : c'est le compteur de la tâche River. Un nœud tardif dispose donc de moins d'essais qu'un
  nœud du début. Le nombre d'essais de chaque étape est enregistré, ce qui permettrait de passer à un budget par nœud
  sans changer le modèle.
- Chaque essai reprend au premier nœud qui n'a pas réussi (§4, étape 3) : les réactions déjà réussies ne sont pas
  refaites.

## 6. Jeton refusé en plein run

- La Subscription passe « à reconnecter », ce qui se voit sur le web et le mobile. Les workflows qui l'utilisent
  passent en pause (ADR 0008).
- Le nœud passe `failed` avec `token_rejected`, sans nouvel essai, et le run passe `held` avec ses étapes réussies.
  Les nœuds suivants n'ont pas d'étape : ils seront exécutés à la reprise.
- À la reconnexion, le planificateur applique le réglage de la pause du workflow (ADR 0010) :

| Situation à la reconnexion | Run |
| -------------------------- | --- |
| réglage `process` | reçoit une tâche River, repasse `queued`, et reprend au premier nœud qui n'a pas réussi |
| réglage `ignore` | `ignored` |
| workflow désactivé, quel que soit le réglage | `ignored` : ce qui arrive pendant une désactivation est ignoré |
| élément plus ancien que la fenêtre de rétention | `ignored`, même avec `process` |

- Un run `held` ne bloque pas la modification du workflow : sinon, un service jamais reconnecté bloquerait le workflow
  pendant toute la fenêtre de rétention. Sa reprise suit donc les règles du rejeu : à la prise de la tâche, si le nœud
  en échec a été supprimé, ou n'est plus dans la branche que le run avait prise, le worker passe le run `failed` avec
  `node_removed`, sans rien exécuter.
- Les mêmes règles valent pour les runs créés `held` pendant la pause (§4, étape 1).

## 7. Rejeu d'un run en dead letter

`POST /api/runs/{run_id}/replay`, depuis le web ou le mobile.

**Pas encore écrit côté API (#281)** : l'opération répond `500`. Le mobile a déjà son bouton (#268), le web pas encore.
La partie du worker est écrite et testée (`TestExecutorReplaysFromTheFailedNode`).

- L'API verrouille le run, vérifie qu'il est `failed`, le passe `queued` et insère une nouvelle tâche River, dans une
  seule transaction. Deux rejeux simultanés (un double clic, ou le web et le mobile) ne créent donc qu'une tâche : le
  second trouve un run qui n'est plus `failed`, et il est refusé.
- La nouvelle tâche a un budget d'essais complet. Le run retourne en dead letter s'il échoue encore.
- Le worker reprend au premier nœud qui n'a pas réussi, avec la **définition actuelle** : paramètres corrigés, nœuds
  ajoutés avant le nœud en échec compris. Une condition déjà réussie n'est pas réévaluée : le run garde sa branche.
- Les résultats enregistrés d'un nœud déjà exécuté peuvent suivre une déclaration plus ancienne que l'actuelle : le
  nœud a été modifié depuis, ou son type a publié une nouvelle clé (changement compatible, ADR 0012). Une clé de la
  déclaration actuelle qui en est absente, ou qui y a un autre type, compte alors comme une valeur manquante pour le
  nœud qui la lit, condition comprise (ADR 0009). Le worker signale ces nœuds à la substitution et à la condition
  (`Published.Outdated`), et choisit comment il les détecte.
- Un run se rejoue quel que soit son âge : la dead letter est le run, pas la tâche River, que River purge lui-même.

| Refus (`409`) | Pourquoi |
| ------------- | -------- |
| `run_not_failed` | seul un run `failed` se rejoue |
| `workflow_inactive` | « désactivé » veut dire « ne fais plus rien » |
| `workflow_paused` | le rejeu échouerait sur le même jeton refusé |
| `node_removed` | le nœud en échec a été supprimé, ou n'est plus dans la branche prise : il n'y a plus rien à reprendre |

Parcours de correction : le run part en dead letter ; l'utilisateur désactive le workflow, corrige le paramètre,
réactive, puis rejoue.

## 8. Run perdu par le worker

**Pas encore écrit (#91).** D'ici là, un tel run reste `running`, et bloque la modification et la suppression de son
workflow.

Un worker tué pendant le dernier essai laisse le run `running` : River abandonne la tâche sans rappeler le worker (PoC
de l'ADR 0013). L'ADR prévoit une réponse : une tâche périodique River, exécutée par le worker, cherche les runs
`queued`, `running` ou `retrying` dont la tâche est terminée, abandonnée, annulée ou absente. Chacun passe `failed`
avec `worker_lost` sur le premier nœud qui n'a pas réussi, les nœuds suivants `skipped`, et se rejoue ensuite comme
tout run de la dead letter. La période de cette tâche sera une valeur de configuration.

Une erreur de la base au dernier essai a le même effet : le worker ne peut pas écrire l'échec, le run reste `running`,
et seule cette tâche le rattrapera.

## 9. Statuts

```mermaid
stateDiagram-v2
  [*] --> queued : occurrence détectée
  [*] --> held : workflow en pause (réaction)
  queued --> running : prise par le worker
  running --> retrying : erreur temporaire, essais restants
  retrying --> running : nouvel essai
  running --> succeeded : chemin entièrement réussi
  running --> failed : erreur définitive, budget épuisé, node_removed
  running --> held : jeton refusé
  held --> queued : reconnexion, réglage process
  held --> ignored : réglage ignore, workflow désactivé, trop ancien
  failed --> queued : rejeu
  queued --> failed : worker_lost
  running --> failed : worker_lost
  retrying --> failed : worker_lost
  succeeded --> [*]
  ignored --> [*]
```

| Run | Sens | En cours ? |
| --- | ---- | ---------- |
| `queued` | tâche River créée, pas encore prise par le worker | oui |
| `running` | le worker exécute les nœuds | oui |
| `retrying` | un nœud a eu une erreur temporaire ; River reprendra la tâche | oui |
| `succeeded` | tous les nœuds du chemin pris ont réussi | non |
| `failed` | arrêté : la dead letter, qui se rejoue | non |
| `held` | en attente de la reconnexion d'un service | non |
| `ignored` | écarté à la reconnexion, ou trop ancien | non |

Un run « en cours » bloque la modification et la suppression du workflow (ADR 0007). `finished_at` est renseigné pour
`succeeded`, `failed` et `ignored`.

| Étape | Sens |
| ----- | ---- |
| `succeeded` | résultat enregistré ; pour la condition, la branche prise |
| `failed` | dernier essai en échec : code, message, nombre d'essais. Dans un run `retrying`, le nœud sera réessayé |
| `skipped` | pas exécutée, parce qu'un nœud précédent a arrêté le run (`failed`). Un run rejoué peut finir `succeeded` en la gardant, pour un nœud supprimé depuis (Précisions) |

### Précisions de cette page

L'ADR 0013 ne traite pas les cas suivants, ou laisse au worker le choix de l'implémentation. Cette page les précise,
en restant dans ses règles et dans les droits de l'ADR 0010 :
- **échec avant la condition** : quand une réaction de la chaîne principale arrête le run, la condition n'a pas été
  évaluée, et aucune branche n'est prise. La condition est `skipped`, et aucune réaction des deux branches n'a
  d'étape, comme une branche non prise. Au rejeu, la condition est évaluée avec la définition actuelle ;
- **échec de la condition** : sur un key path de `left` hors déclaration (`invalid_params`), ou quand le worker la
  perd (`worker_lost`), la condition est `failed`. Aucune branche n'est prise, et aucune réaction des deux branches
  n'a d'étape. Au rejeu, la condition est évaluée de nouveau avec la définition actuelle ;
- **run `held` qui finit `ignored`** : les nœuds qui suivent le nœud en échec restent sans étape. `skipped` reste
  réservé aux runs arrêtés par un échec, et le planificateur, qui passe le run `ignored`, n'écrit que son statut,
  pas ses étapes ;
- **`node_removed`** : seule l'étape en échec prend ce code. Les nœuds qui la suivaient n'ont pas d'étape : le chemin
  a changé, et rien n'est exécuté ;
- **rejeu après la suppression d'un nœud `skipped`** : le run peut finir `succeeded` en gardant l'étape `skipped` du
  nœud supprimé, que plus rien n'exécute. L'historique (#73) la montre telle quelle, avec le `node_type` qu'elle avait ;
- **valeurs relues d'un essai précédent** : le worker marque toujours `Outdated` les clés publiées qu'il relit de la
  base, trigger compris, sans chercher si la déclaration a changé. Si elle n'a pas changé, cela ne change rien : ces
  valeurs ont déjà été vérifiées par `Execute` ou `Poll`. Sinon, une clé absente ou d'un autre type compte comme
  manquante (§7). Aucune colonne en plus ;
- **erreur de la base** : une écriture ou une lecture du worker qui échoue n'est pas un échec du nœud. Le run reste
  `running`, la tâche est rendue en erreur, et River la reprend comme un nouvel essai, qui reprend le run au premier
  nœud qui n'a pas réussi. Au dernier essai, le run reste `running` (§8) ;
- **échec de l'appel aux connecteurs** : une erreur que les connecteurs n'ont pas classée (injoignables, refus
  `401`/`403` d'une mauvaise configuration, réponse hors contrat) devient `connectors_unavailable`, temporaire.
  L'erreur est journalisée, jamais enregistrée. Un essai coupé (délai dépassé, arrêt du worker) donne `timeout` (§5) ;
- **Subscription absente** : un nœud dont l'utilisateur n'a jamais relié le service échoue en `forbidden`, définitif,
  sans appel au service. Le run va en dead letter, et se rejoue à la main une fois le service relié. `token_rejected`
  ferait tourner le run en boucle : sans aucune ligne de Subscription, le planificateur ne voit aucune pause (`bool_or`
  sur zéro ligne donne `NULL`, puis `false`), remet le run `held` en file à chaque cycle, et il échoue de nouveau,
  jusqu'à la fin de la fenêtre de rétention (30 jours par défaut). Le cas est rare : `deleteSubscription` est refusé
  tant qu'un workflow actif utilise le service ;
- **Subscription GitHub sans jeton** : `token_rejected`, et la Subscription passe `needs_reconnect`, comme pour un
  jeton refusé : seule une nouvelle liaison y remédie ;
- **jeton altéré en base** (ADR 0027) : un octet modifié, ou un chiffré copié depuis une autre ligne, ne se déchiffre
  pas. Le nœud échoue en `token_rejected`, sans appel au service, et la Subscription passe `needs_reconnect`, comme
  ci-dessus : le jeton d'origine est perdu, seule une nouvelle liaison en donne un autre. Les connecteurs le
  journalisent en `WARN`, sans le jeton ;
- **clé des jetons inconnue** (ADR 0027) : un jeton qu'aucune clé des connecteurs n'ouvre (clé changée à la main dans
  `.env`) est une erreur des connecteurs, `500`. Le worker la voit en `connectors_unavailable`, temporaire, et le
  planificateur réessaie au cycle suivant. Aucune Subscription n'est mise en pause : la bonne clé remise, le
  planificateur reprend seul, mais un run a épuisé son budget au bout d'environ 6 minutes (§5) et se rejoue à la main
  (§7). La clé se change donc par la rotation de l'ADR 0031, qui n'arrête rien. Un identifiant de clé modifié seul est une altération, ci-dessus ; modifié avec un autre octet, il tombe dans
  ce cas ;
- **pas de bot Discord** : sans `DISCORD_BOT_TOKEN`, un nœud Discord échoue en `forbidden`, sans appel à Discord.
  C'est une erreur de configuration du serveur, qu'un nouvel essai ne corrige pas ;
- **échec de l'interrogation d'une Action** : il ne crée ni run ni étape. Le planificateur n'écrit rien, garde le
  curseur de la surveillance et la réinterroge au cycle suivant (ADR 0010). Il ignore `retryable` : un échec
  définitif (`invalid_params` après un changement de type, `unknown_node_type` après le retrait d'un type, `forbidden`
  sans `DISCORD_BOT_TOKEN`) est retenté à chaque cycle et journalisé en `ERROR` à chaque fois, jusqu'à sa correction
  ou jusqu'à ce que la fenêtre de rétention rattrape le curseur. Seul `token_rejected` arrête les interrogations : la
  Subscription passe `needs_reconnect`, et le planificateur ne l'interroge plus jusqu'à la nouvelle liaison (#230).

Le contrat décrit `forbidden` comme « le service refuse l'accès (`403`) ». Dans les deux cas `forbidden` ci-dessus, le
refus vient du serveur, pas du service : le message du nœud dit la vraie cause, mais un client qui ne traduit que le
code affichera une cause voisine. Ajouter un code demanderait un changement de contrat pour deux cas rares.

## 10. Garanties et limites acceptées

Garanties :
- **une réaction réussie n'est jamais refaite** : reprise au premier nœud qui n'a pas réussi, prise conditionnelle du
  run par le worker, verrou du rejeu ;
- **un seul comportement après un échec**, sans échec en cascade : le run s'arrête ;
- **ni perte ni doublon entre détection et exécution** : occurrence, run et tâche sont écrits dans la même transaction
  (ADR 0010) ;
- **aucun secret** dans la file (la tâche ne porte que le `run_id`) ni dans les messages d'erreur.

Limites acceptées (ADR 0013, conséquences négatives) :
- **doublon possible** après un délai dépassé ou un worker tué en plein appel : l'effet a pu avoir lieu, et le nœud
  est réessayé. Le PoC l'a montré : deux messages postés. La protection relevait d'ENG-RETRY (#136), sortie de la
  sélection le 14/12 : l'équipe accepte qu'une REAction puisse être exécutée deux fois ;
- **un échec arrête aussi les réactions indépendantes** du nœud en échec ;
- **budget par run** : un nœud tardif dispose de moins d'essais (§5) ;
- **un run rejoué après une modification mêle deux versions** du workflow, et **un run ignoré peut rester à moitié
  fait** : l'historique montre les deux ;
- **un run en attente peut ne jamais reprendre** : ignoré si le workflow est désactivé à la reconnexion, en dead letter
  si le nœud en échec a été supprimé ;
- **un run perdu par le worker reste bloqué** jusqu'à ce que River abandonne sa tâche, une heure après sa prise, puis
  jusqu'au passage de la tâche de rattrapage (#91), et bloque pendant ce temps la modification du workflow ;
- **chaque connecteur classe ses erreurs** : un classement faux donne des essais inutiles ou une dead letter
  prématurée. [`HOWTOCONTRIBUTE.md`](../../HOWTOCONTRIBUTE.md), section 6, explique comment les classer ;
- **une interrogation trop longue bloque sa surveillance** : les connecteurs bornent l'interrogation d'une Action à
  12 s (`config.ReactionTimeout`). Au-delà, elle échoue en `timeout`, le curseur reste en place, et le cycle suivant
  refait le même travail et échoue de même, jusqu'à ce que la fenêtre de rétention rattrape le curseur (30 jours par
  défaut). Cas réaliste : `github.issue_opened`, qui relit jusqu'à 34 pages, après une longue pause.
  `gmail.email_received` lit au plus 50 mails par interrogation, un appel chacun ; au-delà, ceux que la recherche rend en
  dernier sont perdus sans trace. Ces 51 appels se suivent : à plus de 235 ms chacun en moyenne, l'interrogation dépasse
  12 s et se bloque de la même façon. La durée réelle reste à mesurer avec Gmail (#86).
  `github.workflow_run_failed` relit à chaque cycle tous les runs terminés créés dans les 24 h avant son curseur. Sa
  fenêtre ne rétrécit pas quand la rétention rattrape le curseur : elle couvre alors 31 jours, et un dépôt actif
  resterait bloqué pour de bon. Elle lit donc au plus 3 pages de 100 runs, environ 8,5 s mesurées le 18/12 pour
  1,4 Mo par page ; au-delà, les runs créés le plus tôt dans la fenêtre sont perdus sans trace. Chaque cycle
  télécharge toute la fenêtre, même sans échec, et ces pages comptent dans les 5 000 requêtes par heure du jeton
  GitHub de l'utilisateur, partagées par toutes ses surveillances. Suivi dans #245.
  `discord.message_posted` lit le salon, puis au plus 5 pages de 100 messages ; au-delà, les messages postés le plus
  tard sont perdus sans trace. Ces appels passent tous par le bot commun : ils partagent ses limites de débit, pour
  toutes les surveillances de tous les utilisateurs, et un `429` fait échouer l'interrogation en `rate_limited`.
  Un message sans texte (image seule, vocal, transfert) publie un `content` vide : un nœud qui l'exige, comme le titre
  d'une issue, échoue alors en `invalid_params` ;
- **sans la permission « Lire l'historique des messages », `discord.message_posted` rate tout sans erreur** : d'après sa
  documentation, Discord répond alors une liste vide, et non un `403`. Rien ne la distingue d'un salon calme : le
  curseur avance, et les messages postés entre-temps sont perdus.

## 11. État au 29/12

| Élément | État |
| ------- | ---- |
| Statuts du run et de l'étape, codes d'échec, endpoint de rejeu | mergés dans le contrat (`contracts/openapi.yaml`, #32) |
| Classement temporaire ou définitif, `invalid_params` et `invalid_response` | mergés (`server/internal/node`, #40) |
| `missing_value` et `invalid_params` de la substitution, résultats d'un nœud `Outdated` | mergés (`Registry.Substitute`, #171, #177) |
| Règles de l'ADR 0013 | prouvées par son PoC (`spikes/node-failure/POC.md`, branche `spike/node-failure`) : 11 scénarios, dont aucune réaction réussie refaite, les deux `403` distingués, le rejeu après correction et le doublon après un délai dépassé |
| Non couvert par le PoC | la condition, deux rejeux simultanés, le `401` d'un jeton non renouvelable, un nœud ajouté avant le nœud en échec, la tâche de rattrapage périodique, la fenêtre de rétention |
| Exécuteur de run | écrit, branché et testé sur PostgreSQL (`worker.NewExecutor`, #48). `server/internal/database/executor_test.go` : run réussi dans chaque branche et avec la branche prise vide, échec définitif, dernier essai, échec avant la condition, échec de la condition, nouvel essai et lecture des clés d'un essai précédent, essai coupé, jeton refusé puis reprise, connecteurs injoignables, rejeu, `node_removed` (nœud supprimé ou déplacé dans l'autre branche). `worker_test.go` : un run mis en file passe par River jusqu'à l'exécuteur |
| Exécution d'une REAction par les connecteurs | opération `executeReaction` du contrat interne (`server/contracts/connectors.yaml`), permise au seul worker (ADR 0022) ; testée dans `server/internal/connectors` et `server/internal/connectorsclient` |
| Runs `held` créés pendant une pause, puis remis en file ou ignorés à la reconnexion | écrits dans le planificateur (`server/internal/scheduler/held.go`, #49), testés sur PostgreSQL (`TestSchedulerHoldsRunsDuringAPause`, `TestSchedulerSettlesHeldRunsByTheStateAtTheReconnection`) |
| Renouvellement d'un jeton avant de le déclarer refusé | écrit dans les connecteurs (#82) |
| Rejeu | contrat (#32), worker et mobile (#268) écrits ; API : #281 ; web : à écrire |
| Nouveaux essais en configuration, protection contre les doublons | #135 et #136, sorties du périmètre avec ENG-RETRY le 14/12 : limites acceptées (§5, §10) |
| Historique des runs : API | `GET /runs` et `GET /runs/{run_id}` (#73), lus en `area_api` ; `server/internal/runs` testé sur PostgreSQL, réponses vérifiées contre le contrat dans `server/internal/api/runs_test.go` (état au 17/12, #259) |
| Historique des runs : web, mobile | écrits (#94, #98) |
| Tâche de rattrapage (`worker_lost`) | à écrire (#91) |
