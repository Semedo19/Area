# Moteur

État au 29/12/2026. Cette page suit un élément d'un service, de sa détection jusqu'à la dernière réaction : qui le
trouve, comment il devient un run, qui l'exécute, et ce qui borne chaque attente. Elle suit les ADR 0005 (services),
0010 (hooks et file), 0013 (échecs) et 0022 (API interne des connecteurs).

La forme d'un workflow est dans [le modèle de workflow](workflow-model.md), le sort d'un nœud en échec dans [la
sémantique d'échec](failure-semantics.md), les tables dans [le modèle de persistance](persistence-model.md).

## 1. En bref

- Les hooks tournent **sans client ouvert** : le planificateur interroge les services, le worker exécute les runs.
  Aucune requête HTTP d'un client n'exécute un nœud.
- Le planificateur et le worker ne se parlent pas. Ils se passent le travail par une **file River**, dans PostgreSQL.
- Un élément, ses runs et leurs tâches sont écrits dans **une seule transaction** : ni perte, ni doublon entre la
  détection et la file.
- Le worker enregistre chaque étape **dès que son nœud se termine**. Un essai suivant reprend au premier nœud qui n'a
  pas réussi.
- Le moteur ne connaît aucun service tiers. Seuls les connecteurs les appellent, et eux seuls lisent les jetons.

## 2. De l'élément au run terminé

```mermaid
sequenceDiagram
  participant P as Planificateur
  participant C as Connecteurs
  participant S as Service tiers
  participant B as PostgreSQL et file River
  participant W as Worker
  loop toutes les SCHEDULER_INTERVAL
    P->>B: lit les surveillances à interroger
    P->>C: pollAction (Action, paramètres, depuis)
    C->>S: appels avec le jeton de l'utilisateur
    S-->>C: éléments
    C-->>P: occurrences conformes à la déclaration
    P->>B: une transaction : occurrences, runs, tâches, curseur
  end
  B-->>W: tâche (run_id)
  W->>B: passe le run running, lit la définition et les étapes
  loop chaque nœud sans étape réussie
    W->>W: remplace les key paths, ou évalue la condition
    W->>C: executeReaction (REAction, paramètres)
    C->>S: appel
    S-->>C: réponse
    C-->>W: clés publiées, ou échec classé
    W->>B: écrit l'étape
  end
  W->>B: termine le run
```

| Service | Code | Rôle PostgreSQL | Connaît |
| ------- | ---- | --------------- | ------- |
| Planificateur | `server/cmd/scheduler`, `server/internal/scheduler` | `area_scheduler` | les surveillances et les curseurs |
| Worker | `server/cmd/worker`, `server/internal/worker` | `area_worker` | les runs, et la déclaration des types de nœud |
| Connecteurs | `server/cmd/connectors`, `server/internal/connectors` | `area_connectors` | les services tiers et les jetons |

## 3. Planificateur

Il lance un cycle au démarrage, puis un toutes les `SCHEDULER_INTERVAL` (`Scheduler.Cycle`). Deux cycles ne se
chevauchent jamais : un cycle plus long que l'intervalle retarde le suivant.

1. **Surveillances.** Il crée une surveillance (`watch`) pour chaque trigger actif qui n'en a pas, et supprime celles
   qu'aucun workflow actif n'utilise plus. Une surveillance est un triplet (Subscription, Action, paramètres) : dix
   workflows qui surveillent la même chose ne coûtent qu'une interrogation.
2. **Interrogation.** Pour chaque surveillance dont la Subscription est `active`, il demande les éléments parus
   depuis le curseur, moins une marge d'une minute. Il ne remonte jamais au-delà de la rétention.
3. **Enregistrement.** Dans une seule transaction, il enregistre chaque élément, crée un run pour chaque workflow
   concerné, met les tâches en file et avance le curseur. En cas d'échec, rien n'est écrit : le cycle suivant relit
   les mêmes éléments.
4. **Runs en attente.** Il remet en file, ou ignore, les runs `held` dont le workflow n'est plus en pause (ADR 0010).
5. **Purge.** Il supprime les occurrences plus anciennes que la rétention. Leurs runs restent.

Une surveillance en échec est journalisée et n'arrête pas les autres.

**Pourquoi un élément ne déclenche qu'une fois.** La marge fait relire des éléments déjà vus. Deux contraintes les
absorbent : `UNIQUE (watch_id, external_id)` pour l'élément, `UNIQUE (workflow_id, occurrence_id)` pour le run. La
rétention ferme le dernier cas : un élément dont l'occurrence a été purgée est trop ancien pour revenir comme nouveau.

**Quels workflows il déclenche.** Ceux qui sont actifs, qui surveillent la même chose, et qui ont été activés avant
l'élément. Un workflow réglé sur `ignore` écarte aussi ce qui précède sa dernière reconnexion. Si la Subscription d'une
réaction est à reconnecter, le run est créé `held`, sans tâche : sans lui, le curseur dépasserait l'élément.

| Variable | Rôle | Valeurs | Défaut |
| -------- | ---- | ------- | ------ |
| `SCHEDULER_INTERVAL` | temps entre deux cycles, le même pour toutes les Actions | 1 s à 24 h | aucun, obligatoire |
| `SCHEDULER_POLL_MARGIN` | marge relue avant le curseur | 0 s à 1 h | 1 min |
| `OCCURRENCE_RETENTION` | mémoire de la déduplication | 1 h à 365 jours | 30 jours |

## 4. File de travail

La file est River, une bibliothèque Go qui stocke ses tâches dans PostgreSQL (`river_job`). Les options comparées,
broker compris, sont dans l'ADR 0010.

- La tâche ne porte que l'identifiant du run (`jobs.RunArgs`), jamais un jeton ni une donnée personnelle.
- Un run a 5 essais (`jobs.MaxAttempts`). River attend 1 s, 16 s, 81 s puis 256 s entre eux, à quelques pour cent
  près : environ 6 minutes en tout.
- La **dead letter est le run** `failed`, pas la tâche. River peut supprimer une tâche terminée sans rien perdre.
- River élit un worker comme leader, par un bail dans `river_leader`. Le leader fait la maintenance de la file, et
  `GET /api/health` lit ce bail pour dire si un worker tourne ([SYS-HEALTH](../features/SYS-HEALTH.md)).

## 5. Worker

Il exécute au plus `WORKER_MAX_RUNS` runs à la fois (1 à 10 000, obligatoire). Changer sa capacité se fait dans `.env`,
puis `docker compose up -d worker`.

Pour chaque tâche (`worker.NewExecutor`) :

1. il passe le run `running`, seulement s'il est `queued`, `retrying` ou `running`. Un run terminé n'est jamais
   réexécuté ;
2. il lit la **définition actuelle** du workflow et les étapes déjà enregistrées ;
3. il parcourt la chaîne principale, puis la branche que la condition a choisie. Un nœud déjà réussi n'est pas refait :
   ses clés publiées sont relues en base ;
4. il s'arrête au premier échec. Le code d'erreur décide de la suite : nouvel essai, dead letter ou attente
   ([sémantique d'échec](failure-semantics.md), §4).

À l'arrêt (`docker compose stop worker`), il ne prend plus de tâche, et laisse 8 s aux runs en cours pour finir. Il
coupe ensuite ceux qui restent, qui ont 3 s pour enregistrer leur échec. Les tâches en file attendent son retour.

## 6. Connecteurs

Le planificateur et le worker ne voient des connecteurs que leur API interne (`server/contracts/connectors.yaml`,
ADR 0022). Elle n'est pas publiée sur l'hôte. Chaque appelant a son jeton, et chaque opération a la liste de ses
appelants :

| Opération | Appelant | Sert à |
| --------- | -------- | ------ |
| `pollAction` | planificateur | interroger une Action |
| `executeReaction` | worker | exécuter une REAction |
| `validateWorkflow`, `getAbout` | API | valider un workflow contre le catalogue, servir `about.json` |
| `buildAuthorizationURL`, `linkSubscription` | API | relier un service (ADR 0016) |
| `getHealth` | API | état des connecteurs |

Pour chaque appel à un nœud, les connecteurs trouvent la Subscription de l'utilisateur, déchiffrent son jeton, le
renouvellent s'il va expirer ou si le service le refuse, et le donnent au nœud dans un client HTTP déjà prêt. Le nœud
ne lit jamais le jeton. Un jeton refusé pour de bon met la Subscription à reconnecter.

**Ajouter un type de nœud ne change pas le moteur** (ENG-EXT). Un type implémente `node.Node` et, selon son genre,
`node.Action` (`Poll`) ou `node.Reaction` (`Execute`). Il est listé dans son service, et les services dans
`connectors.NewRegistry`. Le registre vérifie les déclarations au démarrage, puis les paramètres et les clés publiées à
chaque appel. `about.json` est construit depuis ce même registre.

## 7. Délais

Chaque délai est plus court que celui de l'étage qui l'attend. Le worker ne coupe donc jamais une REAction que les
connecteurs exécutent encore, ce qui la ferait exécuter deux fois au nouvel essai.

| Attente | Borne | Où elle est fixée |
| ------- | ----- | ----------------- |
| connexion à un service tiers | 5 s | `OUTBOUND_CONNECT_TIMEOUT` |
| en-têtes de sa réponse | 10 s | `OUTBOUND_HEADER_TIMEOUT` |
| un appel à un service tiers, en entier | 15 s, au plus | `OUTBOUND_TIMEOUT` |
| une REAction ou une interrogation, tous ses appels compris | 12 s | `config.ReactionTimeout` |
| la réponse du serveur des connecteurs | 15 s | `httpserver.WriteTimeout` |
| l'attente du worker ou du planificateur | 30 s | `requestTimeout`, `server/internal/connectorsclient` |
| la validation d'un workflow et la lecture du catalogue, vues de l'API | 5 s | `ValidateTimeout`, `AboutTimeout` |
| un essai de run | 5 min | `jobs.RunTimeout` |
| l'arrêt du worker | 8 s, puis 3 s | `server/internal/worker/run.go`, sous les 15 s de `stop_grace_period` |

Les 12 s s'appliquent à tout le nœud : un appel seul est donc coupé avant ses 15 s.

## 8. Structures de données

Ce que les services s'échangent et gardent, au-delà des colonnes décrites dans [le modèle de
persistance](persistence-model.md) :

| Structure | Forme | Rôle |
| --------- | ----- | ---- |
| `workflow_node.params` | objet JSON : identifiant du paramètre → valeur, ou texte avec des key paths. Pour la condition : `left`, `operator`, `right` | la définition, telle que l'utilisateur l'a enregistrée |
| `watch.params` | les paramètres du trigger, sans ceux qui sont facultatifs et vides | deux triggers identiques donnent la même valeur `jsonb`, donc une seule surveillance |
| `run.trigger_outputs`, `run_step.outputs` | objet JSON : clé publiée → valeur. Une `datetime` y est un texte RFC 3339, une `string_list` un tableau | les données qui passent d'un nœud au suivant |
| `river_job.args` | `{"run_id": "…"}` | la tâche |
| `node.Spec` | paramètres, clés publiées, textes traduits | la déclaration d'un type, d'où viennent `about.json` et toutes les validations |
| `node.Occurrence` | identifiant stable dans le service, date, clés publiées | un élément trouvé par une Action |
| `node.Scope` | identifiant du nœud → ce qu'il a publié | ce qu'un nœud peut lire : le worker n'y met que le trigger et les nœuds déjà passés sur le chemin |

Deux choix à défendre :
- **un nœud par ligne, et non un workflow en un seul document JSON** : la base refuse elle-même un second trigger ou une
  condition imbriquée (ADR 0007). Le coût est d'écrire toutes les lignes à chaque modification ;
- **des valeurs en `jsonb`, et non une colonne par clé** : chaque type de nœud publie ses propres clés, et un nouveau
  type ne demande aucune migration. Le coût est que la base ne connaît pas leurs types. Le registre les vérifie avant
  l'écriture.

## 9. Observer le moteur

Sur la stack du compose, avec les noms de `.env.example` :

```bash
# Les surveillances, et jusqu'où chacune a lu
docker compose exec db psql -U area_admin -d area -c "SELECT s.service, s.state, w.action, w.params, w.cursor FROM watch w JOIN subscription s ON s.id = w.subscription_id"
# La file
docker compose exec db psql -U area_admin -d area -c "SELECT state, count(*) FROM river_job WHERE kind = 'run' GROUP BY state"
# Les derniers runs, puis les étapes de l'un d'eux
docker compose exec db psql -U area_admin -d area -c "SELECT id, status, trigger_type, occurred_at, created_at, finished_at FROM run ORDER BY created_at DESC LIMIT 10"
docker compose exec db psql -U area_admin -d area -c "SELECT seq, node_id, status, attempts, error_code FROM run_step WHERE run_id = '<id du run>' ORDER BY seq"
# La fin de ce run dans les journaux : statut, nœud et code d'erreur
docker compose logs worker | grep '<id du run>'
```

Un utilisateur voit la même chose dans l'historique des runs, sur le web et le mobile (`GET /api/runs` et
`GET /api/runs/{run_id}`).

| Comportement | Tests (`server/internal/database/`) |
| ------------ | ----------------------------------- |
| un élément relu ne crée qu'un run | `TestSchedulerRunsAnItemSeenTwiceOnce` |
| une surveillance partagée, des activations respectées | `TestSchedulerSharesAWatchAndFollowsActivations` |
| une interrogation en échec garde le curseur | `TestSchedulerKeepsTheCursorWhenAPollFails` |
| les runs d'une pause attendent, puis partent ou sont ignorés | `TestSchedulerHoldsRunsDuringAPause`, `TestSchedulerIgnoresWhatCameDuringAPause` |
| un run mis en file est exécuté par le worker | `TestWorkerExecutesTheQueuedRuns` |
| la capacité configurée est respectée | `TestWorkerRunsAtMostMaxRunsAtOnce` |
| un arrêt laisse finir les runs en cours | `TestWorkerLetsRunsInProgressFinishOnStop` |
| un essai reprend au premier nœud non réussi | `TestExecutorResumesAtTheFirstNodeNotSucceeded` |

Ils se lancent comme ceux du [modèle de persistance](persistence-model.md) (§8). Tous passaient le 29/12/2026, sur
PostgreSQL 17.

## 10. Limites

- **La détection a un retard** : au pire l'intervalle, plus la durée du cycle. C'est le prix du polling, choisi parce
  qu'il marche de la même façon pour tous les services (ADR 0010).
- **Les surveillances sont interrogées l'une après l'autre.** Un service lent retarde les suivantes, jusqu'à 12 s par
  surveillance. Une interrogation qui dépasse toujours ces 12 s se bloque sans avancer (#245, et #299 pour Gmail).
- **Un seul planificateur.** Une seconde instance ne créerait pas de doublon, grâce aux contraintes `UNIQUE`, mais
  doublerait les appels aux services.
- **Un worker tué en plein run bloque ce run jusqu'à une heure** : c'est le délai par défaut de River avant de
  reprendre une tâche abandonnée. Tué pendant le dernier essai, il laisse le run `running` pour de bon. La tâche qui
  le rattraperait n'est pas encore écrite (#91, [sémantique d'échec](failure-semantics.md), §8).
- **Une REAction peut être exécutée deux fois** si le worker ou le réseau tombe après l'effet et avant
  l'enregistrement (ADR 0013).
- **PostgreSQL porte les données et la file** : sa panne arrête aussi les hooks (ADR 0005, ADR 0010).
- **Le nombre de nœuds d'un workflow n'est pas borné** (#221) : un très long workflow est coupé au bout de 5 minutes,
  puis reprend à l'essai suivant, dans la limite de ses 5 essais.
