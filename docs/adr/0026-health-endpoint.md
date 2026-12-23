# 0026. Endpoint de santé : une vérification par dépendance, bornée dans le temps

- **Statut :** Accepté le 2026-12-17 (#256)
- **Date :** 2026-12-17
- **Décideurs :** Guillaume (SYS-HEALTH), à valider par Thiago (serveur, base, hooks) et Orion (serveur)
- **Relations :** ajoute une opération au contrat public (ADR 0006) ; complète le tableau des droits de l'ADR 0010
  (corrigé par l'ADR 0017) d'un droit du rôle de l'API, dans le cadre des rôles par service de l'ADR 0005 ; la
  migration accorde ce droit elle-même, comme le prévoit l'ADR 0014 ; s'appuie sur River (ADR 0010) pour savoir si les
  hooks tournent ; vérifie les connecteurs par leur opération interne `getHealth`, avec le jeton de l'appelant `api`
  (ADR 0022) ; journalise les échecs selon l'ADR 0015.
- **Pourquoi un ADR :** l'endpoint fixe ce que l'équipe appelle « en bonne santé », ce qui fait échouer la réponse,
  et la façon de savoir si les hooks tournent. Le compose et la démonstration de SYS-HEALTH en dépendent.

## Contexte

Critères de SYS-HEALTH (sujet) :
- un endpoint HTTP lisible par une machine rapporte chaque dépendance séparément : au moins la base, les fournisseurs
  d'authentification tiers et ce qui fait tourner les hooks ;
- l'échec d'une dépendance requise fait échouer la réponse ;
- l'évaluateur arrête le conteneur de la base et la voit identifiée ;
- les vérifications sont bornées : la réponse arrive en moins d'une seconde, même si une dépendance ne répond pas ;
- aucun secret, aucune chaîne de connexion ni trace d'erreur n'est exposé.

Ce qui existe :
- quatre services (ADR 0005) : `api`, `connectors`, `scheduler`, `worker`. Les hooks tournent par le planificateur,
  qui interroge les Actions, et par le worker, qui exécute les runs mis en file dans River, dans PostgreSQL
  (ADR 0010) ;
- les connecteurs ont déjà une opération de santé interne, appelée par l'API au démarrage ;
- la connexion OIDC n'existe pas encore (#80).

## Options envisagées

Pour savoir si les hooks tournent :

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Bail de leader River encore valide** (`river_leader.expires_at` dans le futur) | River renouvelle ce bail tout seul tant qu'un worker tourne : aucune migration de schéma, aucun code dans le worker | le planificateur n'est pas vérifié directement ; un worker arrêté n'est vu qu'à l'expiration du bail, quelques secondes plus tard ; l'API doit pouvoir lire `river_leader` |
| Battement de cœur : chaque service écrit l'heure de son dernier tour dans une table | vérifie aussi le planificateur | une table et du code dans deux services de plus, pour un seul critère |
| Tables de River joignables seulement | le plus simple | un worker arrêté passe inaperçu : le critère n'est pas vraiment rempli |

Pour la forme de l'endpoint :

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Un seul endpoint, une entrée par dépendance, `200` ou `503`** | une seule adresse pour l'évaluateur et pour le compose ; le code HTTP suffit à un outil de supervision | une page publique dit quelle dépendance est tombée |
| Un endpoint par service | chaque service se décrit lui-même | l'évaluateur doit en interroger quatre, et aucun ne voit les autres |

## Décision

> `GET /api/health`, public, répond `200` quand toutes les dépendances requises vont bien, `503` sinon, avec une
> entrée par dépendance. Chaque vérification est bornée à 300 ms, et toutes tournent en parallèle.

Les dépendances vérifiées :

| Nom | Vérification | Requise |
| --- | ------------ | ------- |
| `database` | une requête triviale sur la base | oui |
| `connectors` | l'opération de santé interne des connecteurs | oui |
| `hooks` | un bail de leader River encore valide, comparé en SQL (`expires_at > now()`) : au moins un worker tourne | oui |
| `oidc` | `not_configured` tant que #80 n'est pas fait ; ensuite, le document de découverte du fournisseur | oui, une fois configuré |

Chaque entrée donne son nom, son état (`ok`, `failing` ou `not_configured`), si elle est requise, la durée de la
vérification et, en cas d'échec, un **code fixe** (`unreachable`, `timeout`, `no_worker`). Jamais le texte d'une
erreur : il pourrait contenir une adresse ou un nom d'utilisateur de la base.

Précisions :
- **`hooks` et l'horloge** : River écrit `expires_at` avec l'heure de la base. La comparaison se fait donc dans la
  requête, avec `now()` de la base, jamais avec l'heure de l'API : un décalage d'horloge entre conteneurs ne fausse
  pas le résultat.
- **Seul le worker tient le bail** : le planificateur crée un client River sans file et ne le démarre pas, il ne
  participe pas à l'élection (`internal/scheduler`).
- **Base arrêtée** : `hooks` lit `river_leader` dans la base, il échoue donc aussi. L'évaluateur voit deux entrées
  `failing` pour une seule panne : `database`, la cause, et `hooks`, qui ne peut plus rien affirmer. Le code dépend de
  la panne (précision de #102, mesurée) : `unreachable` quand la connexion est refusée tout de suite
  (`docker compose stop db`), `timeout` quand la base ne répond plus sans refuser (`docker compose pause db`, réseau
  coupé). Un pool de connexions de l'API saturé apparaît lui aussi comme un `timeout` de la base, et un jeton de
  l'API refusé par les connecteurs comme `connectors` en `unreachable` : les journaux donnent la cause.
- **Résultat gardé 2 secondes** : les appels qui arrivent dans les 2 secondes suivant une vérification reçoivent son
  résultat, et un seul jeu de vérifications tourne à la fois. Un flot d'appels anonymes coûte au plus une
  vérification toutes les 2 secondes à la base, aux connecteurs et, après #80, au fournisseur OIDC. Le healthcheck du
  compose appelle aussi l'endpoint toutes les 30 s : les vérifications tournent donc au moins à ce rythme, une panne
  est journalisée en 30 s au plus même sans appel extérieur, et après #80 le fournisseur OIDC reçoit un appel toutes
  les 30 s.
- **Healthcheck du compose (#102)** : il vérifie que l'API sert, pas l'état de ses dépendances. Il accepte `200` et
  `503`. L'image de l'API n'a ni shell ni client HTTP : le programme lui-même fait la vérification
  (`api healthcheck`), et le compose le lance. `/api/health` reste le rapport détaillé, pour l'évaluateur et la
  supervision. Sinon, une panne d'un service tiers ou une machine sans internet ferait échouer
  `docker compose up --wait`.

- **Fournisseurs d'authentification** : seul le fournisseur OIDC est vérifié. GitHub et Discord donnent un accès
  délégué en OAuth2, pas une authentification (ADR 0008) : ils ne sont pas des fournisseurs d'authentification au sens
  du critère, et leur panne n'empêche personne de se connecter.
- **Où trouver la cause d'un échec** : la réponse ne porte qu'un code fixe. Le texte de l'erreur est journalisé par
  l'API avec `slog`, sous le filtre des clés sensibles de l'ADR 0015, **seulement quand l'état d'une dépendance
  change** (de `ok` à `failing`, ou l'inverse) : une base arrêtée écrit une ligne à la panne et une au retour, pas une
  toutes les 2 secondes.

Options écartées, pour ce projet :
- **Battement de cœur dans une table** : il vérifierait aussi le planificateur, mais demande une table et du code dans
  deux services de plus pour un seul critère, que le bail River remplit déjà sans rien ajouter.
- **Tables de River seulement joignables** : un worker arrêté passerait inaperçu, alors que le critère vise ce qui
  fait tourner les hooks.
- **Un endpoint par service** : l'évaluateur devrait en interroger quatre, et aucun ne verrait les autres.

Le rôle de l'API reçoit le droit de lire `river_leader` (une migration). Cette table ne contient ni donnée
d'utilisateur ni secret : seulement l'identifiant du worker leader et l'échéance de son bail.

## Conséquences

- **Positives :**
  - l'évaluateur arrête la base, recharge `/api/health`, et lit `database` en `failing` avec la réponse en `503`,
    en moins d'une seconde ;
  - le compose s'appuie sur la même adresse pour le healthcheck de l'API (#102), sans dépendre des services tiers ;
  - aucune table ni code nouveau dans le worker.
- **Négatives :**
  - **le planificateur n'est pas vérifié directement.** Arrêté, il n'apparaît pas dans `/api/health` : seuls ses
    journaux et `docker compose ps` le montrent. Il n'a pas de healthcheck dans le compose, et son image distroless
    n'a pas de shell pour en lancer un. Nous l'acceptons, puisque le critère vise les hooks et que le worker, qui
    exécute les runs, est vérifié ;
  - **un worker tué n'est vu qu'à l'expiration de son bail** : avec les valeurs par défaut de River v0.51
    (`ElectInterval` de 5 s, plus une marge de 10 s), jusqu'à **15 secondes** après un arrêt brutal. Un arrêt propre
    (`docker compose stop worker`, SIGTERM) libère le bail en supprimant la ligne : il se voit au prochain appel ;
  - **la réponse peut dater de 2 secondes**, à cause du résultat gardé : une base arrêtée apparaît au plus 2 secondes
    plus tard que sans ce délai ;
  - **un healthcheck du compose vert ne dit pas que tout va bien** : il dit que l'API répond. Il faut lire
    `/api/health` pour l'état des dépendances ;
  - **l'endpoint est public** : n'importe qui voit quelle dépendance est en panne. Il ne donne ni adresse ni
    version, et l'information n'aide pas à attaquer ;
  - **le rôle de l'API gagne un droit** sur une table de River, qu'il faudra garder dans le test des droits. Si une
    mise à jour de River recrée `river_leader`, le droit est perdu : `TestRiverSchemaGrants` le détecte, et la
    vérification `hooks` échouerait en `unreachable` ;
  - **SYS-HEALTH n'est complète qu'avec #80.** Tant que `oidc` vaut `not_configured`, le critère « fournisseurs
    d'authentification tiers » n'est pas observable. C'est un risque pour M3 : si la connexion OIDC n'est pas livrée,
    ce critère tombe avec elle.
- **Neutres :**
  - d'ici #80, l'entrée `oidc` vaut `not_configured` et ne fait pas échouer la réponse.
