# 0010. Exécution des hooks : file de travail et déduplication des événements

- **Statut :** Proposé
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
- tables `watch` (`UNIQUE (subscription_id, action, params_hash)`, avec le curseur de polling), `watch_workflow`
  (workflows actifs et leur seuil), `occurrence` (`UNIQUE (watch_id, occurrence_id)`) et `run`
  (`UNIQUE (workflow_id, occurrence_id)`). Ces contraintes remplacent celle de l'ADR 0002 ;
- en **une transaction**, le planificateur enregistre les nouvelles occurrences, crée les runs et leurs tâches River,
  et avance le curseur. S'il s'arrête au milieu, rien n'est écrit et les contraintes absorbent le polling suivant ;
- les tâches ne portent qu'un `run_id`, jamais de jeton ni de donnée personnelle. La capacité du worker vient d'une
  variable d'environnement ;
- chaque workflow a un seuil dans `watch_workflow`, qui vaut sa date d'activation. Un élément antérieur au seuil ne
  crée pas de run pour ce workflow. À la reconnexion d'une Subscription, le curseur de la surveillance reprend là où
  il s'était arrêté : un workflow réglé sur « ignorer » voit son seuil avancé à la date de reconnexion, un workflow
  réglé sur « traiter » garde le sien. Le réglage est un champ du workflow, modifiable dans le builder ;
- les occurrences sont purgées au-delà d'une fenêtre configurable (30 jours). Un élément plus ancien que cette
  fenêtre est ignoré, pour qu'une occurrence purgée ne revienne pas comme nouvelle ;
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
  workflow coûte peu, puisqu'il ne fait que déplacer le seuil déjà prévu pour l'activation.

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
- un élément renvoyé par plusieurs pollings ne crée qu'une occurrence, et un run par workflow ;
- après une pause, un élément arrivé pendant la pause déclenche un workflow réglé sur « traiter », pas un workflow
  réglé sur « ignorer ».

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
  - **plus de code qu'une déduplication par workflow** : regroupement à l'activation, seuil par workflow,
    surveillances vides à supprimer. Nous couvrons ces cas par des tests dédiés.
  - **exécution au moins une fois** : une tâche interrompue après un effet de bord est reprise. L'idempotence des
    REActions (#48, #136) évite de répéter l'effet.
  - **ce qui arrive pendant une désactivation est ignoré**, comme tout élément plus vieux que la fenêtre de
    rétention. Nous le disons dans l'interface et dans la doc.
  - **le réglage de la pause touche plusieurs zones** : un champ dans le modèle de workflow (ADR 0007), le contrat
    OpenAPI, le builder et ses traductions. Avec « traiter », par défaut, une longue pause produit une rafale de runs
    à la reconnexion, bornée par la fenêtre de rétention.
- **Neutres :**
  - les rôles PostgreSQL de l'ADR 0005 doivent inclure les tables de River ;
  - l'intervalle de polling par Action est configurable ;
  - les Actions qui passent par le bot Discord commun n'ont pas d'abonnement propre : leur rattachement à une
    surveillance reste à préciser avec #85 ;
  - la politique de retry relève de l'ADR sur la sémantique d'échec (#25) et d'ENG-RETRY (#135).
