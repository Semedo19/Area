# 0010. Exécution des hooks : file de travail et déduplication des événements

- **Statut :** Proposé ; complété par l'ADR 0013 (run en attente d'un workflow désactivé) ;
  tableau des droits modifié par l'ADR 0013 (statut d'un run rejoué), corrigé par l'ADR 0017 (droits des tâches
  River) et complété par l'ADR 0026 (lecture du bail du leader River par l'API) ; complété par l'ADR 0035 : aucun run,
  polling ni sortie d'attente pour un compte ou un service désactivé, et les droits de lecture qu'il faut pour le savoir
- **Date :** 2026-12-04
- **Décideurs :** Thiago (proposition), à valider par Lucas (connecteurs), Guillaume (ADR 0005) et Orion (modèle de
  workflow, rétention)
- **Pourquoi un ADR :** le sujet laisse au groupe la façon d'identifier, de planifier et de persister les événements
  des hooks, et demande de la défendre. Ce choix fixe le schéma des occurrences et des runs, le passage du travail
  entre le planificateur et le worker, et ce que chaque connecteur doit fournir. Le changer plus tard voudrait dire
  migrer des données et reprendre tous les connecteurs.

## Contexte

- Les hooks détectent les Actions et lancent les workflows sans client ouvert. Une même occurrence ne doit pas être
  retraitée indéfiniment comme un nouvel événement.
- ENG-ASYNC demande une file ou un broker **existant**, justifié, et un worker qu'on peut arrêter puis relancer sans
  perdre le travail en attente, avec une capacité réglée par configuration. ENG-RETRY demande des retries sans broker,
  une dead letter et le rejeu.
- L'ADR 0005 découpe le serveur en API, planificateur (un seul exemplaire), worker et connecteurs, sur une base
  PostgreSQL partagée (ADR 0002). Le travail passe du planificateur au worker par la file choisie ici.
- L'ADR 0002 prévoit `UNIQUE (service, external_id)`. Telle quelle, cette contrainte refuse l'occurrence du deuxième
  utilisateur qui surveille le même dépôt.
- Les Actions sont détectées par polling (#49, #50) : sous Docker Compose, le serveur n'a pas d'adresse publique pour
  recevoir des webhooks. La liste des workflows de démo peut encore évoluer d'ici M3.

## Options envisagées

### File de travail

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **River** (bibliothèque Go, file stockée dans PostgreSQL) | aucun service en plus ; occurrence, run et tâche écrits dans la même transaction ; retries, tâches abandonnées et rejeu fournis | la base porte aussi la file ; pas un broker au sens strict |
| NATS JetStream | vrai broker, écrit en Go, image légère | un conteneur de plus ; double écriture base + broker, donc une outbox à écrire |
| RabbitMQ | le broker le plus répandu ; interface d'administration | mêmes défauts que NATS ; image d'environ 200 Mo |
| Table maison (`FOR UPDATE SKIP LOCKED`) | rien à apprendre | pas une file existante ; retries et dead letter à réécrire |

### Déduplication

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Par workflow : `UNIQUE (workflow_id, occurrence_id)` | le plus simple : un workflow, un curseur, une mémoire | la même chose est interrogée une fois par workflow qui la surveille |
| **Par surveillance partagée** : un polling par (abonnement, Action, paramètres), puis un run par workflow | un seul appel par chose surveillée ; même modèle que des webhooks | regroupement des workflows et seuil d'activation par workflow à gérer |

### Éléments déjà présents à l'activation d'un workflow

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Tout traiter | rien n'est manqué | une rafale de runs à chaque activation |
| Point de départ au premier polling | pas de rafale | manque ce qui arrive juste après l'activation ; inapplicable à un workflow qui rejoint une surveillance existante |
| **Date d'activation comme seuil** | pas de rafale, rien de manqué après l'activation | chaque Action doit fournir une date fiable |

### Éléments arrivés pendant une pause

L'ADR 0008 met en pause les workflows d'une Subscription dont le jeton est refusé, jusqu'à la reconnexion, et renvoie
ici le sort des éléments arrivés pendant la pause. Un workflow en pause reste actif : sa date d'activation ne change
pas.

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Toujours traiter à la reprise | rien n'est perdu : la pause est un accident, pas un choix de l'utilisateur | une rafale de REActions à la reconnexion, même pour un workflow d'alertes devenues inutiles |
| Toujours ignorer, comme une désactivation | pas de rafale ; même règle que la désactivation | l'utilisateur perd les éléments de la pause sans l'avoir demandé |
| **Au choix de l'utilisateur, par workflow** | chaque workflow suit son usage : rattraper un archivage, ignorer des alertes périmées | un réglage de plus dans le modèle de workflow, le contrat et le builder |

## Décision

> Le planificateur transmet le travail au worker par une file **River**, stockée dans PostgreSQL. Il interroge chaque
> **surveillance** (abonnement, Action, paramètres) **une seule fois**, quel que soit le nombre de workflows qui la
> partagent. Chaque élément détecté n'est **enregistré qu'une fois par surveillance**, même s'il revient à chaque
> polling, puis un run est créé pour chaque workflow de la surveillance. Un élément ne déclenche un workflow que s'il
> est **postérieur à l'activation** de ce workflow. Les éléments arrivés **pendant une pause** sont traités à la
> reprise ou ignorés, **au choix de l'utilisateur pour chaque workflow** ; par défaut, ils sont traités.

Mise en œuvre :
- tables `watch` (`UNIQUE (subscription_id, action, params)`, avec le curseur de polling), `occurrence`
  (`UNIQUE (watch_id, external_id)`, l'identifiant de l'élément dans le service) et `run` (`UNIQUE (workflow_id, occurrence_id)`). Ces contraintes remplacent
  celle de l'ADR 0002. Aucune table ne relie un workflow à sa surveillance : la création des runs retrouve les
  workflows concernés à partir de leur trigger ;
- `watch.params` contient les paramètres du trigger sous une forme canonique, en `JSONB` : les paramètres facultatifs
  absents, vides (`""`, `[]`) ou `null` sont retirés, et le serveur n'ajoute aucune valeur par défaut. `JSONB`
  normalise déjà l'ordre des clés et les espaces. Deux workflows qui surveillent la même chose partagent ainsi la
  surveillance, même si l'un précise un paramètre facultatif vide, et l'ajout d'un paramètre facultatif à une Action,
  compatible selon l'ADR 0012, ne sépare pas les surveillances existantes. Les paramètres du trigger
  ne contiennent jamais de key path, puisque le trigger est le premier nœud (ADR 0007). L'API enregistre ces
  paramètres sous la même forme canonique, quand elle les valide contre le catalogue à l'enregistrement du workflow :
  un workflow correspond à une surveillance par simple égalité ;
- l'API écrit seulement `active` et `activated_at` sur le workflow, et les connecteurs `reconnected_at` sur la
  Subscription. Le planificateur est le seul à écrire `watch` : à chaque cycle, il crée une surveillance pour chaque
  trigger actif qui n'en a pas, avec un curseur initial qui couvre l'`activated_at` du workflow, et supprime celles
  qui n'ont plus de workflow actif ;
- chaque polling relit une marge avant le curseur (une minute, configurable). Les contraintes `UNIQUE` absorbent ce
  qui a déjà été vu, et un workflow qui avait manqué un élément le rattrape au polling suivant : une activation
  validée juste après la création des runs, ou un service qui publie ses éléments avec retard ;
- en **une transaction**, le planificateur enregistre les nouvelles occurrences, crée les runs qui manquent pour les
  occurrences relues, avec leurs tâches River, et avance le curseur. S'il s'arrête au milieu, rien n'est écrit et les
  contraintes absorbent le polling suivant ;
- la requête qui crée les runs lit, **au moment de la création**, tous les workflows actifs dont le trigger
  correspond à la surveillance : même Subscription, même Action, mêmes paramètres canoniques. Pour chacun, elle
  calcule le seuil à partir des dates notées par l'API et les connecteurs :
  - réglé sur « traiter » : `activated_at` ;
  - réglé sur « ignorer » : le plus récent de `activated_at` et du dernier `reconnected_at` de ses Subscriptions, qui
    marque la fin de sa dernière pause.

  Un élément antérieur au seuil ne crée pas de run pour ce workflow. Aucune copie de ces informations ne peut avoir
  de retard sur elles, et aucun ordre n'est à respecter entre le polling et la prise en compte d'une activation ou
  d'une reconnexion ;
- les tâches ne portent qu'un `run_id`, jamais de jeton ni de donnée personnelle. La capacité du worker vient d'une
  variable d'environnement ;
- un workflow est en pause tant qu'une des Subscriptions qu'il utilise est « à reconnecter » (ADR 0008) :
  - si c'est la Subscription du trigger, la surveillance n'est plus interrogée et son curseur ne bouge pas. À la
    reconnexion, le polling reprend à ce curseur et retrouve les éléments de la pause ;
  - si c'est la Subscription d'une réaction, la surveillance continue d'avancer pour les autres workflows qui la
    partagent. Le planificateur crée quand même le run du workflow en pause, avec le statut « en attente », sans
    tâche River. Sans cela, le curseur dépasserait les éléments de la pause et ils seraient perdus ;
- à chaque cycle, pour chaque workflow qui n'a plus aucune Subscription « à reconnecter », le planificateur applique
  le réglage de la pause à ses runs en attente : avec « traiter », ils reçoivent leur tâche River ; avec « ignorer »,
  ils sont marqués ignorés. Si le workflow est désactivé à ce moment, ils sont marqués ignorés quel que soit le
  réglage, puisque ce qui arrive pendant une désactivation est ignoré (ADR 0013) ;
- à chaque cycle aussi, un run en attente dont l'élément est plus ancien que la fenêtre de rétention est marqué
  ignoré, même avec « traiter », comme un élément trop ancien retrouvé par le polling. La rafale à la reconnexion
  reste ainsi bornée à la fenêtre de rétention, que la pause vienne de la Subscription du trigger ou d'une réaction ;
- le réglage de la pause est un champ du workflow. Il échappe au `409` de l'ADR 0007, qui refuse toute modification
  d'un workflow actif : ce refus protège un run qui relirait une définition modifiée entre deux nœuds, or le worker
  ne lit jamais ce réglage. Seul le planificateur le lit, pour calculer le seuil et traiter les runs en attente.
  L'utilisateur peut donc le changer pendant la pause, au moment où il en a besoin. Changé après la reconnexion, il
  ne vaut que pour la pause suivante ;
- les données publiées par le trigger (`subject`, `from`, `snippet`…) sont copiées dans le run, comme résultat de
  son étape trigger : l'ADR 0007 fait déjà enregistrer à chaque étape son propre résultat. L'occurrence ne garde que
  son identifiant et sa date, qui suffisent à la déduplication. Les données personnelles venues des services ne
  sont donc que dans `run` ;
- les occurrences sont purgées au-delà d'une fenêtre configurable (30 jours). Un élément plus ancien que cette
  fenêtre est ignoré, pour qu'une occurrence purgée ne revienne pas comme nouvelle. Le lien d'un run vers son
  occurrence passe alors à `NULL` (`ON DELETE SET NULL`) : la purge ne touche ni l'historique des runs ni les runs
  en dead letter. `UNIQUE (workflow_id, occurrence_id)` l'accepte, PostgreSQL tenant les `NULL` pour distincts ;
- la dead letter d'ENG-RETRY est le run, pas la tâche River, que River supprime lui-même après un délai réglable.
  Rejouer un run crée une nouvelle tâche pour son `run_id`, quel que soit son âge. La durée de conservation des
  runs relève de l'ADR SEC-GDPR ; le rejeu d'un run après une modification du workflow, de l'ADR 0013 et de #281 ;
- chaque Action fournit un identifiant et une date d'occurrence :

| Action | Identifiant d'occurrence | Date |
| ------ | ------------------------ | ---- |
| GitHub, nouvelle issue / run en échec | id de l'issue / du run | création / fin du run |
| Gmail, mail reçu | id du message | réception |
| Google Calendar, événement qui commence | id de l'événement + heure de début | heure de début |
| Spotify, titre liké | id du titre + `added_at` | `added_at` |
| Discord, nouveau message | id du message | horodatage du message |

Raisons qui ont tranché :
- **Ni perte ni doublon entre détection et exécution** : avec River, occurrence, run et tâche sont écrits ensemble ou
  pas du tout. Un broker demanderait une outbox pour la même garantie.
- **ENG-RETRY sans broker** : River fournit déjà les retries à délais croissants, les tâches abandonnées et leur
  rejeu.
- **Une liste de workflows qui évolue** : un nouveau workflow sur une chose déjà surveillée ne coûte aucun appel de
  plus, et la distribution se résume à créer des runs.

Options écartées, pour ce projet :
- **NATS JetStream** : le broker le plus léger, mais un conteneur et une outbox de plus, et les retries resteraient
  en base. Pour diffuser des événements à de nombreux consommateurs, il s'imposerait.
- **RabbitMQ** : mêmes défauts que NATS, avec une image plus lourde.
- **Table maison** : elle ne répond pas au critère d'une file existante.
- **Déduplication par workflow** : la plus simple, mais elle multiplie les appels quand plusieurs workflows
  surveillent la même chose, et un passage aux webhooks demanderait d'ajouter la distribution.
- **Tout traiter** ou **point de départ au premier polling** : une rafale de REActions dans le premier cas, des
  éléments manqués dans le second.
- **Une seule règle pour la pause**, traiter ou ignorer : aucune ne convient à tous les workflows. Le réglage par
  workflow coûte peu, puisqu'il ne fait que déplacer le seuil déjà prévu pour l'activation, ou libérer des runs en
  attente.
- **Distribution par le worker** : le planificateur n'écrirait que l'occurrence et une tâche « distribuer », et le
  worker créerait les runs. La table des rôles de l'ADR 0005 resterait presque intacte, au prix d'une étape et d'un
  type de tâche de plus. Nous préférons une seule transaction, du polling jusqu'aux tâches.
- **Table `watch_workflow`** des workflows rattachés à chaque surveillance, avec leur seuil :
  - tenue par le planificateur à chaque cycle, elle a un cycle de retard. Un élément arrivé entre l'activation d'un
    workflow et son rattachement passe derrière le curseur sans le déclencher, et un polling fait avant la prise en
    compte d'une reconnexion traite des éléments que l'utilisateur voulait ignorer ;
  - tenue par l'API et les connecteurs, au moment de l'activation ou de la reconnexion, elle serait écrite par
    plusieurs services, avec des courses et des droits en plus pour le service qui détient les jetons.
- **Ordre fixe dans le cycle**, le réglage de la pause appliqué avant tout polling : juste aujourd'hui, mais une
  règle d'ordre qu'une modification du code peut casser en silence. Un seuil calculé dans la requête ne dépend
  d'aucun ordre.
- **Rattrapage depuis les occurrences** après la pause d'une Subscription de réaction, au lieu de runs en attente :
  l'occurrence devrait garder les données du trigger pendant toute la fenêtre de rétention, et l'historique ne
  montrerait pas ce qui a été retenu pendant la pause.
- **Empreinte des paramètres (`params_hash`)** au lieu de `JSONB` canonique : même forme canonique à définir, et une
  valeur illisible en base.
- **Données du trigger dans `occurrence`**, liées aux runs par une clé étrangère stricte : la purge à 30 jours serait
  bloquée, ou supprimerait l'historique des runs.

### Droits par service

Cet ADR **modifie la table des rôles de l'ADR 0005**. Le planificateur y écrivait seulement les occurrences, et seul
le worker écrivait les runs. Ici, le planificateur crée aussi les runs et leurs tâches River, pour tout écrire dans
une seule transaction. Droits de chaque rôle PostgreSQL sur les tables concernées :

| Table | API | Planificateur | Worker | Connecteurs |
| ----- | --- | ------------- | ------ | ----------- |
| `watch` | — | lecture, écriture | — | — |
| `occurrence` | — | lecture, écriture | — | — |
| `run` | lecture ; statut d'un run rejoué, de `failed` à `queued` (ADR 0013) | création ; statut des runs en attente | lecture, écriture | — |
| tâches River | insertion, pour le rejeu (#281) ; lecture du bail du leader, pour `GET /health` (ADR 0026) | insertion | lecture, écriture | — |
| workflow : `active`, `activated_at`, réglage de la pause, trigger | lecture, écriture | lecture | lecture | — |
| Subscription : état, `reconnected_at`, sans les jetons | lecture | lecture | — | lecture, écriture |
| compte et service désactivés ou réactivés (ADR 0035) | lecture, écriture | lecture | lecture, service seulement | — |

Le worker n'a plus besoin de lire `occurrence`, puisque le run porte les données du trigger. Le planificateur lit
l'état des Subscriptions pour savoir quels workflows sont en pause (ADR 0008), sans accès aux colonnes des jetons.
L'ADR 0017 corrige la ligne des tâches River : River renvoie la ligne insérée et met à jour une tâche unique déjà
présente, donc un rôle qui insère des tâches reçoit `INSERT`, `SELECT` et `UPDATE` sur `river_job`, plus `USAGE` sur
sa séquence. La liste exacte des tables de River et leurs droits rôle par rôle sont écrits avec leurs migrations
(#45) : le PoC tournait en superutilisateur.

### Preuve

La question d'architecture M1 (`docs/architecture/questions/thiago.md`) prévoyait un PoC par option, avec le même
scénario. Ce plan a été abandonné : la prise en main de Go et un retard sur d'autres tâches ne laissaient pas le
temps d'écrire trois adaptateurs. Les trois files ont donc été comparées sur leur documentation (tableau ci-dessus),
et seule l'option qui en sortait la meilleure a été prototypée, pour vérifier qu'elle est réalisable. Les
inconvénients prêtés à NATS et RabbitMQ (outbox, conteneur de plus) viennent de leur documentation et n'ont pas été
mesurés.

Le PoC (`spikes/work-queue/POC.md`) met en file des runs avec River, sur le compose, puis :
- arrête le worker, met 20 runs en file, le relance et compte les runs perdus et exécutés deux fois ;
- tue le worker en plein run, le relance et mesure le délai de reprise des runs interrompus ;
- arrête le worker en plein run, sans le relancer, et vérifie que les runs en cours ont fini avant l'arrêt.

Résultats sur trois lancements, le 06/12 :

| Mesure | Résultat |
| ------ | -------- |
| Runs perdus après arrêt et relance du worker | 0 sur 20 |
| Runs exécutés deux fois | 0 |
| Worker tué en plein run : runs repris | 4 sur 4, 13 à 14 s après la relance du worker |
| Worker arrêté en plein run : runs terminés avant l'arrêt | 4 sur 4, arrêt en 1 à 2 s |
| Run et tâche validés dans la même transaction | oui (`InsertTx`) |
| Conteneurs | 2 (PostgreSQL et worker), aucun pour la file |

Le PoC a aussi montré qu'il faut régler River : par défaut, il attend 1 h avant de reprendre une tâche abandonnée.
Le PoC règle ce délai à 15 s.

Il ne couvre pas la déduplication. Avant de passer en « Accepté », il reste à montrer :
- deux workflows sur la même surveillance, activés à des dates différentes : un élément situé entre les deux ne
  déclenche que le premier ;
- un workflow activé sur une surveillance déjà active est déclenché par un élément arrivé entre son activation et
  le cycle suivant, et par un élément qu'un polling a vu avant que son activation soit validée, grâce à la marge ;
- un workflow réglé sur « ignorer », reconnecté juste avant un polling, ne crée aucun run pour les éléments de la
  pause ;
- un run en attente plus ancien que la fenêtre de rétention est marqué ignoré, même avec « traiter » ;
- un élément renvoyé par plusieurs pollings ne crée qu'une occurrence, et un run par workflow ;
- après la pause de la Subscription du trigger, un élément arrivé pendant la pause déclenche un workflow réglé sur
  « traiter », pas un workflow réglé sur « ignorer » ;
- pendant la pause de la Subscription d'une réaction, alors qu'un autre workflow fait avancer la surveillance, un
  élément crée un run en attente, qui part dans la file à la reconnexion avec « traiter » et est marqué ignoré avec
  « ignorer » ;
- deux workflows sur le même dépôt, l'un avec un paramètre facultatif vide et l'autre sans, partagent la même
  surveillance ;
- une occurrence purgée laisse son run intact, et un run en dead letter se rejoue après la suppression de sa tâche
  River ;
- tout cela avec les rôles PostgreSQL du tableau des droits, et non en superutilisateur.

#### Ce que montrent les tests du planificateur (11/12/2026)

Le planificateur (#49) est testé dans `server/internal/database/scheduler_test.go`, en `area_scheduler`, sur les
vraies migrations, avec une fausse Action qui renvoie les éléments postérieurs au `since` demandé. Point par point :

| À montrer | Test | État |
| --------- | ---- | ---- |
| deux workflows sur la même surveillance, activés à des dates différentes | `TestSchedulerSharesAWatchAndFollowsActivations` | montré |
| un élément arrivé entre l'activation et le cycle suivant déclenche le workflow | `TestSchedulerSharesAWatchAndFollowsActivations` | montré |
| un élément vu avant que l'activation soit validée est rattrapé grâce à la marge | `TestSchedulerCatchesUpAWorkflowActivatedAroundAPoll` : avec 1 min de marge, le run est créé ; sans marge, il ne l'est pas | montré |
| « ignorer », reconnecté juste avant un polling : aucun run pour les éléments de la pause | `TestSchedulerIgnoresWhatCameDuringAPause` | montré |
| run en attente plus ancien que la rétention : ignoré, même avec « traiter » | `TestSchedulerAppliesTheRetention` | montré |
| un élément renvoyé par plusieurs pollings : une occurrence, un run par workflow | `TestSchedulerRunsAnItemSeenTwiceOnce`, critère de #49 | montré |
| pause de la Subscription du trigger : élément de la pause traité avec « traiter », pas avec « ignorer » | `TestSchedulerKeepsTheCursorWhileTheTriggerIsPaused` (curseur figé) et `TestSchedulerIgnoresWhatCameDuringAPause` (seuil à la reconnexion) | montré |
| pause de la Subscription d'une réaction : run en attente, mis en file avec « traiter », ignoré avec « ignorer » | `TestSchedulerHoldsRunsDuringAPause`, avec un seul workflow : le curseur avance de toute façon | montré |
| run en attente d'un workflow désactivé à la reconnexion : ignoré ; réactivé pendant l'attente : repris (ADR 0013) | `TestSchedulerSettlesHeldRunsByTheStateAtTheReconnection` | montré |
| paramètre facultatif vide ou absent : même surveillance | la base compare des `jsonb` (`TestWatchSchemaRejectsInvalidRows` : mêmes clés dans un autre ordre) ; l'API retire les paramètres vides à l'enregistrement (#219, `TestAWorkflowFromCreationToDeletion`) | montré |
| une occurrence purgée laisse son run intact | `TestRunSchemaCascades` et `TestSchedulerAppliesTheRetention` | montré |
| un run en dead letter se rejoue après la suppression de sa tâche River | relève du rejeu (#281) | à montrer |
| avec les rôles du tableau des droits | tous les tests ci-dessus tournent en `area_scheduler` ; les droits sont vérifiés par `TestWatchSchemaGrants`, `TestOccurrenceSchemaGrants` et `TestRunSchemaGrants` | montré |

Un point reste donc à montrer, avec le rejeu (#281). Le statut de cet ADR ne change pas ici : son passage en
« Accepté » se décide en équipe.

## Conséquences

- **Positives :**
  - le travail détecté survit à l'arrêt du worker : la démo d'ENG-ASYNC tient en `docker compose stop worker` et une
    requête SQL ;
  - un seul appel par chose surveillée, et une structure prête pour des webhooks ;
  - aucune donnée sensible dans la file.
- **Négatives :**
  - **la base porte aussi la file** : plus de charge, et une panne de PostgreSQL arrête aussi les hooks. Ce point de
    panne est déjà accepté dans l'ADR 0005 ; SYS-HEALTH le signale, avec le nombre de tâches en attente.
  - **River n'est pas un broker** : nous défendons qu'il répond à la partie « job queue » du critère d'ENG-ASYNC.
    S'il était refusé, NATS le remplacerait au prix d'une outbox.
  - **plus de code qu'une déduplication par workflow** : surveillances créées et supprimées à chaque cycle, seuil
    calculé par workflow, marge de recouvrement, runs en attente pendant une pause. Nous couvrons ces cas par des
    tests dédiés.
  - **une requête de création des runs plus lourde** : à chaque polling, elle joint les workflows actifs, leur
    trigger et leurs Subscriptions, au lieu de lire une liste prête. À notre échelle, quelques dizaines de workflows,
    le coût est négligeable ; au-delà, il faudrait un index sur les triggers.
  - **la marge de recouvrement relit des éléments déjà vus** : un peu plus de quota consommé auprès des services à
    chaque polling.
  - **la table des rôles de l'ADR 0005 change** : le planificateur crée désormais les runs, et l'API insère des
    tâches River pour le rejeu. 0005 doit renvoyer au tableau des droits de cet ADR.
  - **une copie des données du trigger par run** : une surveillance partagée par plusieurs workflows stocke les mêmes
    données une fois par workflow.
  - **des équivalences propres à un service ne sont pas reconnues** : `Owner/Repo` et `owner/repo` désignent le même
    dépôt GitHub, mais donnent deux surveillances. Le coût est un polling de plus, sans doublon de run.
  - **exécution au moins une fois** : une tâche interrompue après un effet de bord est reprise. L'idempotence des
    REActions (#48, #136) évite de répéter l'effet.
  - **ce qui arrive pendant une désactivation est ignoré**, comme tout élément plus vieux que la fenêtre de
    rétention. Nous le disons dans l'interface et dans la doc.
  - **le réglage de la pause touche plusieurs zones** : un champ dans le modèle de workflow (ADR 0007), avec une
    exception à son `409`, le contrat OpenAPI, le builder et ses traductions. Avec « traiter », par défaut, une longue
    pause produit une rafale de runs à la reconnexion, bornée par la fenêtre de rétention ; ce qui la dépasse est
    ignoré sans que l'utilisateur l'ait choisi.
- **Neutres :**
  - le statut « en attente » d'un run s'ajoute à ceux de l'ADR 0013, qui le nomme `held` ;
  - l'intervalle de polling est configurable (`SCHEDULER_INTERVAL`), comme la marge de recouvrement. Il est le même
    pour toutes les Actions : un intervalle par Action, prévu ici au départ, n'a pas été retenu (#49), rien dans le
    MVP ne le demandant ;
  - l'Action du bot Discord commun se rattache à une surveillance comme les autres (#85) : la Subscription Discord de
    l'utilisateur, qui retient son serveur (ADR 0019), en est la Subscription ;
  - la politique de retry relève de l'ADR 0013 et d'ENG-RETRY (#135).
