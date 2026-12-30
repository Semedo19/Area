# Modèle de persistance

État au 30/12/2026. Cette page décrit les tables créées par les migrations de `server/migrations/`, leurs
contraintes, leurs cascades et les droits de chaque service. Elle suit les ADR 0002 (PostgreSQL), 0007 (modèle de
workflow), 0008 (sessions et Subscriptions), 0010 (hooks et droits par service), 0013 (étapes d'un run), 0014 (rôles et
`GRANT`), 0016 (liaison d'un service), 0017 (pilote et migrations), 0019 (compte Discord), 0020 (hachage des mots de
passe), 0026 (santé), 0027 et 0031 (chiffrement des jetons et rotation de la clé), 0029 (connexion OIDC) et 0030
(confirmation d'un compte). La forme d'un workflow et ses règles sont expliquées dans [le modèle de
workflow](workflow-model.md), le contenu des colonnes `jsonb` dans [le moteur](engine.md) (§8).

## 1. En bref

- Une base PostgreSQL 17, partagée par les quatre services, chacun avec son rôle (ADR 0005, ADR 0014).
- Un workflow est stocké en **lignes** : un en-tête dans `workflow`, une ligne par nœud dans `workflow_node`
  (ADR 0007). La base refuse seule les formes interdites qui tiennent dans une ligne, même si le code a un bug.
  Les règles qui portent sur plusieurs lignes restent au serveur (§3).
- Tous les identifiants sont des **uuid**, tirés par PostgreSQL (`gen_random_uuid()`).
- Supprimer un compte supprime ses sessions et ses workflows, puis leurs nœuds, **sans code** : `ON DELETE CASCADE`.
- La base ne garde d'un mot de passe que son haché Argon2id (ADR 0020), et d'une session que l'empreinte SHA-256 de
  son jeton (ADR 0008) : une copie des tables n'ouvre aucune session et ne donne aucun mot de passe en clair.

Tables présentes à ce jour :

| Migration | Tables | Tâche |
| --------- | ------ | ----- |
| `00001_create_workflows.sql` | `user_account` (clé seule), `workflow`, `workflow_node` | #30 |
| `00002_river_002.sql` à `00008_river_008.sql` | `river_job`, `river_leader`, `river_queue`, `river_notification` : la file de travail, reprise de River v0.51.2, une migration par version de son schéma (ADR 0017) | #45 |
| `00009_create_accounts_and_sessions.sql` | colonnes de `user_account`, `user_session` | #37 |
| `00010_create_subscriptions.sql` | `subscription`, sans les colonnes des jetons | #49 |
| `00011_create_watches.sql` | `watch` | #49 |
| `00012_create_occurrences.sql` | `occurrence` | #49 |
| `00013_create_runs.sql` | `run`, sans les étapes | #49 |
| `00014_add_subscription_tokens_and_oauth_states.sql` | colonnes des jetons de `subscription`, `oauth_state` | #39 |
| `00015_create_run_steps.sql` | `run_step` : le résultat de chaque nœud d'un run | #48 |
| `00016_add_subscription_account.sql` | colonne `account` de `subscription` : le serveur Discord relié | #52 |
| `00017_index_run_history.sql` | aucune : l'index `run_history_idx` de l'historique des runs | #73 |
| `00018_encrypt_subscription_tokens.sql` | jetons de `subscription` chiffrés : effacement de ceux en clair, contraintes du format (ADR 0027) | #75 |
| `00019_grant_api_read_river_leader.sql` | aucune : l'API lit le bail du leader de River (ADR 0026) | #67 |
| `00020_create_oidc_identities_and_logins.sql` | `user_identity` : les identités OIDC des comptes ; `oidc_login` : les connexions OIDC en cours (ADR 0029) | #80 |
| `00021_add_account_confirmation.sql` | colonne `confirmed_at` de `user_account` ; `account_confirmation` : le lien de confirmation d'un compte (ADR 0030) | #79 |
| `00023_create_administration.sql` | colonnes `is_admin`, `disabled_at` et `enabled_at` de `user_account` ; `service_state` : les services désactivés ; `admin_audit` : le journal d'administration (ADR 0035) | #130 |

```mermaid
erDiagram
  user_account ||--o{ workflow : "possède (cascade)"
  user_account ||--o{ user_session : "ouvre (cascade)"
  user_account ||--o| account_confirmation : "à confirmer par (cascade)"
  user_account ||--o{ subscription : "relie (cascade)"
  user_account ||--o{ oauth_state : "ouvre une liaison (cascade)"
  user_account ||--o{ user_identity : "se connecte par (cascade)"
  user_account |o--o{ service_state : "désactive (SET NULL)"
  user_account |o--o{ admin_audit : "agit (SET NULL)"
  workflow ||--|{ workflow_node : "contient (cascade)"
  subscription ||--o{ watch : "surveillée par (cascade)"
  watch ||--o{ occurrence : "a vu (cascade)"
  workflow ||--o{ run : "historique (cascade)"
  occurrence |o--o{ run : "déclenche (SET NULL)"
  run ||--o{ run_step : "étapes (cascade)"
  user_account {
    uuid id PK
    text email
    text password_hash
    timestamptz created_at
    timestamptz confirmed_at
    boolean is_admin
    timestamptz disabled_at
    timestamptz enabled_at
  }
  service_state {
    text service PK
    timestamptz disabled_at
    uuid disabled_by FK
    timestamptz enabled_at
  }
  admin_audit {
    uuid id PK
    timestamptz at
    uuid actor_id FK
    text actor
    text action
    text target
  }
  account_confirmation {
    uuid user_id PK
    bytea token_hash
    timestamptz expires_at
  }
  user_session {
    bytea token_hash PK
    uuid user_id FK
    timestamptz created_at
    timestamptz last_seen_at
  }
  user_identity {
    text issuer PK
    text subject PK
    uuid user_id FK
    timestamptz created_at
  }
  subscription {
    uuid id PK
    uuid user_id FK
    text service
    text state
    timestamptz reconnected_at
    bytea access_token
    bytea refresh_token
    timestamptz access_token_expires_at
    text account
  }
  oauth_state {
    bytea state_hash PK
    uuid user_id FK
    text service
    text client
    text code_verifier
    timestamptz expires_at
  }
  oidc_login {
    bytea state_hash PK
    bytea binding_hash
    text client
    text nonce
    text code_verifier
    timestamptz expires_at
  }
  workflow {
    uuid id PK
    uuid user_id FK
    text name
    integer version
    boolean active
    timestamptz activated_at
    text pause_policy
    integer next_node_seq
    timestamptz created_at
    timestamptz updated_at
  }
  watch {
    uuid id PK
    uuid subscription_id FK
    text action
    jsonb params
    timestamptz cursor
  }
  occurrence {
    uuid id PK
    uuid watch_id FK
    text external_id
    timestamptz occurred_at
  }
  run {
    uuid id PK
    uuid workflow_id FK
    uuid occurrence_id FK
    text status
    text trigger_type
    jsonb trigger_outputs
    timestamptz occurred_at
    timestamptz created_at
    timestamptz finished_at
  }
  run_step {
    uuid run_id PK, FK
    text node_id PK
    integer seq
    text kind
    text node_type
    text status
    integer attempts
    timestamptz started_at
    timestamptz finished_at
    jsonb outputs
    text[] missing_values
    text branch
    boolean left_missing
    text error_code
    text error_message
  }
  workflow_node {
    uuid workflow_id PK, FK
    text node_id PK
    text kind
    text branch
    integer position
    text type
    jsonb params
  }
```

`oidc_login` n'a aucun lien : pendant une connexion OIDC, l'utilisateur n'est pas encore connu.

## 2. Tables

### `user_account`

Le compte d'un utilisateur, qui possède ses workflows et ses sessions. #30 a créé sa clé seule, pour que
`workflow.user_id` soit une vraie clé étrangère dès la première migration ; #37 ajoute les autres colonnes par
`ALTER TABLE`.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire | contrat |
| `email` | `text` | | non nul ; 3 à 254 caractères ; unique sans tenir compte de la casse | contrat |
| `password_hash` | `text` | | haché Argon2id au format PHC (`$argon2id$…`) ; vide pour un compte OIDC, sans mot de passe | ADR 0020, ADR 0008 |
| `created_at` | `timestamptz` | `now()` | non nul | contrat |
| `confirmed_at` | `timestamptz` | | vide tant que le lien reçu par e-mail n'a pas été ouvert : le compte ne se connecte pas | ADR 0030 |
| `is_admin` | `boolean` | `false` | non nul ; écrit par la seule commande `migrate admin`, jamais par l'API | ADR 0035 |
| `disabled_at` | `timestamptz` | | vide tant que le compte est actif | ADR 0035 |
| `enabled_at` | `timestamptz` | | dernière réactivation, vide s'il n'y en a jamais eu ; seuil du planificateur | ADR 0035 |

- L'adresse est gardée telle que saisie. L'index unique `user_account_email_key` porte sur `lower(email)` :
  `Alice@example.com` et `alice@example.com` désignent le même compte. Il sert aussi à la connexion, qui cherche par
  `lower(email)`.
- Un compte créé par OIDC est confirmé dès sa création : le fournisseur a vérifié l'adresse (ADR 0029). Les comptes
  créés avant 00021 le sont à la date de leur création.
- S'inscrire avec l'adresse d'un compte jamais confirmé réécrit ce compte (adresse, haché, date de création) et son lien,
  en une seule instruction. Il n'a jamais ouvert de session : il ne possède rien.
- `enabled_at` joue le rôle de `reconnected_at` pour une Subscription : ce qui est arrivé pendant la désactivation ne
  lance aucun workflow.

### `service_state`

L'état des services, pour tous les utilisateurs (ADR 0035). Un service sans ligne n'a jamais été désactivé. La ligne
reste après la réactivation, pour garder sa date.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `service` | `text` | | clé primaire ; identifiant du catalogue, comme `github` | ADR 0035 |
| `disabled_at` | `timestamptz` | | vide tant que le service est actif | ADR 0035 |
| `disabled_by` | `uuid` | | l'administrateur ; vide si le service est actif ou si son compte est supprimé | ADR 0035 |
| `enabled_at` | `timestamptz` | | dernière réactivation ; même seuil que pour un compte | ADR 0035 |

### `admin_audit`

Le journal des actions d'administration qui ont changé un état (ADR 0035). Aucun service ne peut le modifier ni
l'effacer.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire | contrat |
| `at` | `timestamptz` | `now()` | non nul | contrat |
| `actor_id` | `uuid` | | l'administrateur ; vide pour la commande de l'exploitant, ou si son compte est supprimé | ADR 0035 |
| `actor` | `text` | | non nul ; 1 à 254 caractères ; son adresse au moment de l'action, ou `operator` | contrat |
| `action` | `text` | | non nul ; l'une des six actions du contrat (`AuditAction`) | contrat |
| `target` | `text` | | non nul ; 1 à 254 caractères ; adresse du compte ou identifiant du service visé | contrat |

- Les adresses sont copiées : le journal se lit encore après la suppression d'un compte. Il garde donc une adresse
  personnelle, à traiter par SEC-GDPR.
- L'index `admin_audit_at_idx` sert la page du journal, du plus récent au plus ancien.

### `account_confirmation`

Le lien de confirmation d'un compte (ADR 0030), un au plus : un nouveau lien remplace l'ancien. Seule l'API la lit et
l'écrit.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `user_id` | `uuid` | | clé primaire ; compte existant ; supprimé avec lui | ADR 0030 |
| `token_hash` | `bytea` | | non nul ; unique ; 32 octets, le SHA-256 du jeton du lien | ADR 0030 |
| `expires_at` | `timestamptz` | | non nul ; 24 heures après la création du lien | ADR 0030 |

- La base ne garde que l'empreinte du jeton : une copie de la table ne confirme aucun compte.
- Le mot de passe de l'inscription est vérifié d'abord ; incorrect, il laisse la ligne en place (ADR 0030).
- Confirmer supprime la ligne et date `confirmed_at`, en une seule instruction : le lien ne sert qu'une fois. Le
  compte est verrouillé d'abord, puis relu : un lien remplacé au même moment par une autre inscription est refusé.
- Un lien expiré reste en base jusqu'au suivant, une ligne par compte au plus. Rien ne purge encore les comptes jamais
  confirmés.

### `user_session`

Une session ouverte par un client, web ou mobile (ADR 0008).

| Colonne | Type | Défaut | Règle |
| ------- | ---- | ------ | ----- |
| `token_hash` | `bytea` | | clé primaire ; SHA-256 du jeton, 32 octets |
| `user_id` | `uuid` | | compte existant ; supprimée avec lui |
| `created_at` | `timestamptz` | `now()` | non nul ; date de la connexion |
| `last_seen_at` | `timestamptz` | `now()` | non nul ; dernière utilisation, réécrite au plus une fois par heure |

- Le client reçoit 32 octets aléatoires, la base n'en garde que l'empreinte : une copie de la table n'ouvre aucune
  session.
- L'expiration se calcule à la lecture, par l'API : 14 jours sans utilisation, ou 30 jours après `created_at`. Une
  session trouvée expirée est supprimée sur le moment. Une session expirée jamais relue reste en base : aucune tâche ne
  purge encore la table.
- Une connexion web réussie supprime la session du cookie qu'elle remplace : le navigateur perd ce jeton et ne
  pourrait plus la fermer.
- Une fois la session lue, la réponse ne dépend plus d'une écriture : si `last_seen_at` ne peut pas être réécrit, ou
  une session expirée ou remplacée supprimée, l'API le journalise et la requête continue.
- Un index `user_session_user_id_idx` sert la cascade à la suppression d'un compte, et la suppression de toutes ses
  sessions quand il est désactivé (ENG-ADMIN).

### `subscription`

Le lien d'un utilisateur à un service (ADR 0008) : une Subscription par utilisateur et par service, donc deux pour
Gmail et Calendar. 00010 crée les colonnes que l'API et le planificateur lisent ; 00014 ajoute celles des jetons, en
clair jusqu'à 00018, pour que #74 garde le dump « avant » de SEC-CRYPTO ([note de preuve](../security/SEC-CRYPTO.md),
§4). 00016 ajoute le compte relié, fermé lui aussi à l'API et au planificateur. 00018 efface les jetons écrits en clair
et n'accepte plus que des jetons chiffrés (ADR 0027). Seuls les connecteurs écrivent la table, à la fin d'une liaison
(ADR 0016).

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire ; référencée par les surveillances (`watch`) | ADR 0010 |
| `user_id` | `uuid` | | non nul ; compte existant ; supprimée avec lui | ADR 0008 |
| `service` | `text` | | non nul ; identifiant du catalogue, `^[a-z][a-z0-9_]*$` | contrat, `ServiceId` |
| `state` | `text` | `'active'` | `active` ou `needs_reconnect` | contrat, `SubscriptionState` |
| `reconnected_at` | `timestamptz` | | vide tant qu'il n'y a pas eu de reconnexion | ADR 0010 |
| `access_token` | `bytea` | | jeton d'accès délégué, chiffré : commence par l'octet `01`, 33 octets au moins ; vide pour un service relié sans jeton d'utilisateur (bot Discord) | ADR 0008, ADR 0019, ADR 0027 |
| `refresh_token` | `bytea` | | chiffré comme `access_token` ; vide quand le service n'en donne pas (OAuth App GitHub) | ADR 0008, ADR 0027 |
| `access_token_expires_at` | `timestamptz` | | vide quand le jeton d'accès n'expire pas | ADR 0008 |
| `account` | `text` | | compte relié, lu dans la réponse de la liaison, jamais fourni par l'utilisateur : le serveur Discord où le bot a été ajouté ; vide pour les autres services, jamais une chaîne vide | ADR 0019 |

- `UNIQUE (user_id, service)` impose la règle « une par utilisateur et par service ». Son index commence par
  `user_id` : il sert aussi la cascade à la suppression d'un compte et la liste des Subscriptions d'un utilisateur,
  sans index de plus.
- `needs_reconnect` met en pause tous les workflows qui utilisent le service, sans changer leur état (ADR 0008). Le
  planificateur le lit pour ne plus interroger une surveillance, ou pour créer des runs en attente (ADR 0010).
- `reconnected_at` est écrit par les connecteurs quand ils remettent `state` à `active`. Pour un workflow réglé sur
  `ignore`, le seuil est le plus récent de `workflow.activated_at` et des `reconnected_at` de toutes les Subscriptions
  qu'il utilise, trigger et réactions (ADR 0010). Un `reconnected_at` vide, celui d'une Subscription jamais
  reconnectée, est ignoré.
- Les jetons sont chiffrés par les connecteurs, AES-256-GCM, avec une clé que la base ne voit jamais (ADR 0027).
  Chaque chiffré est lié à son utilisateur, à son service et à sa colonne : copié ailleurs, il ne s'ouvre plus. Les
  contraintes `subscription_access_token_sealed` et `subscription_refresh_token_sealed` refusent une valeur qui n'a pas
  la forme d'un chiffré, un jeton en clair compris. L'API et le planificateur ne lisent que les 5 colonnes de 00010,
  par un `GRANT` par colonne : les jetons leur restent fermés.
- Un jeton altéré en base fait échouer le nœud en `token_rejected` et met la Subscription en pause ; un jeton chiffré
  par une clé que les connecteurs n'ont pas est une erreur des connecteurs, qui ne touche à rien (ADR 0027).
- La rotation de la clé (`connectors rotate-token-key`, ADR 0031) réécrit les jetons ligne par ligne, sous
  `FOR UPDATE`, avec le rôle `area_connectors`. Elle ne change aucune autre colonne, sauf pour un jeton altéré : il est
  effacé, et la Subscription passe `needs_reconnect`.
- Relier un service déjà relié remplace ses jetons. S'il était `needs_reconnect`, il redevient `active` et
  `reconnected_at` note la fin de la pause, dans la même instruction.

### `oauth_state`

Une liaison en cours (ADR 0016) : le `state` donné à la page de consentement, lié à un utilisateur et à un service, à
usage unique et valable 10 minutes. Seule l'API la lit et l'écrit.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `state_hash` | `bytea` | | clé primaire ; 32 octets, le SHA-256 du `state` | ADR 0016 |
| `user_id` | `uuid` | | non nul ; compte existant ; supprimée avec lui | ADR 0016 |
| `service` | `text` | | non nul ; identifiant du catalogue, `^[a-z][a-z0-9_]*$` | contrat, `ServiceId` |
| `client` | `text` | | `web` ou `mobile` : le client vers lequel renvoyer le navigateur | contrat, `AuthorizeInput` |
| `code_verifier` | `text` | | vérificateur PKCE, 43 à 128 caractères de la RFC 7636 | RFC 7636 |
| `expires_at` | `timestamptz` | | non nul | ADR 0016 |

- Comme pour les sessions, la base ne garde que l'empreinte du `state` : une copie de la table ne donne aucun `state`
  qu'une liaison accepterait.
- Le retour du fournisseur lit le client sans consommer le `state`. La fin de la liaison le supprime, en une seule
  instruction (`DELETE … RETURNING`), seulement pour l'utilisateur de la session et le service du chemin : un `state`
  rejoué, ou ouvert par un autre utilisateur, n'est pas trouvé.
- Ouvrir une liaison supprime les `state` expirés de l'utilisateur. L'index `oauth_state_user_id_idx` sert ce
  nettoyage et la cascade à la suppression d'un compte.

### `user_identity`

L'identité OIDC d'un compte (ADR 0008) : le couple (émetteur, `sub`) qui le retrouve à la connexion, jamais l'adresse.
Seule l'API la lit et l'écrit.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `issuer` | `text` | | 1 à 255 caractères ; l'émetteur de la configuration (`OIDC_ISSUER`), pas celui écrit dans le jeton | ADR 0029 |
| `subject` | `text` | | 1 à 255 caractères ; le `sub` du jeton d'identité | OIDC Core, §2 |
| `user_id` | `uuid` | | non nul ; compte existant ; supprimée avec lui | ADR 0008 |
| `created_at` | `timestamptz` | `now()` | non nul | |

- La clé primaire est le couple (`issuer`, `subject`) : une identité n'appartient qu'à un compte. Deux premières
  connexions simultanées de la même identité : la seconde se heurte à la clé, et retrouve le compte de la première.
- La première connexion d'une identité inconnue crée le compte, sans mot de passe, et son identité, en une seule
  instruction : un compte ne reste jamais sans le seul moyen de s'y connecter. Si l'adresse a déjà un compte, rien
  n'est créé (`409 email_already_registered`) : relier une identité à un compte existant relève de #81.
- L'index `user_identity_user_id_idx` sert la cascade à la suppression d'un compte.

### `oidc_login`

Une connexion OIDC en cours (ADR 0029) : le `state` donné à la page de connexion du fournisseur, lié au client qui l'a
lancée par un secret que lui seul détient, à usage unique et valable 10 minutes. Il n'y a pas encore d'utilisateur.
Seule l'API la lit et l'écrit.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `state_hash` | `bytea` | | clé primaire ; 32 octets, le SHA-256 du `state` | ADR 0029 |
| `binding_hash` | `bytea` | | non nul ; 32 octets, le SHA-256 du secret de liaison (cookie `area_oidc` du web, `binding` du mobile) | ADR 0029 |
| `client` | `text` | | `web` ou `mobile` : le client vers lequel renvoyer le navigateur, et le seul qui peut terminer | contrat, `AuthorizeInput` |
| `nonce` | `text` | | 43 caractères base64url ; comparé à celui du jeton d'identité, qui le porte en clair | OIDC Core, §3.1.2.1 |
| `code_verifier` | `text` | | vérificateur PKCE, 43 à 128 caractères de la RFC 7636 | RFC 7636 |
| `expires_at` | `timestamptz` | | non nul | ADR 0029 |

- La base ne garde que l'empreinte du `state` et celle du secret : une copie de la table ne termine aucune connexion.
- Le retour du fournisseur lit le client sans consommer le `state`. La fin de la connexion le supprime en une seule
  instruction (`DELETE … RETURNING`), seulement si le client et l'empreinte du secret correspondent : un lien de
  retour ouvert par quelqu'un d'autre ne consomme rien, et le client qui a lancé la connexion peut toujours la finir.
- Personne ne possède une connexion en cours : chaque nouvelle connexion supprime toutes celles qui ont expiré, par
  l'index `oidc_login_expires_at_idx`. Des appels sans session peuvent encore la
  remplir, dans la limite de 60 par quart d'heure et par adresse (ADR 0032).

### `workflow`

L'en-tête d'un workflow : une ligne par workflow.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire | contrat |
| `user_id` | `uuid` | | non nul ; compte existant ; supprimé avec lui | ADR 0005 |
| `name` | `text` | | 1 à 100 caractères | contrat |
| `version` | `integer` | `1` | ≥ 1 ; augmente à chaque modification de la définition | contrat, `workflow_modified` |
| `active` | `boolean` | `false` | un workflow actif a une date d'activation | ADR 0007 |
| `activated_at` | `timestamptz` | | vide tant que le workflow n'a jamais été activé | ADR 0010 |
| `pause_policy` | `text` | `'process'` | `process` ou `ignore` | ADR 0010 |
| `next_node_seq` | `integer` | `1` | ≥ 1 ; prochain N de `node_N` | ADR 0007 |
| `created_at` | `timestamptz` | `now()` | non nul | contrat |
| `updated_at` | `timestamptz` | `now()` | non nul ; date de la version actuelle de la définition, **écrite par l'API** | contrat |

- `paused` n'est pas une colonne : il se calcule à partir de l'état des Subscriptions du workflow (ADR 0008).
- `activated_at` est le seuil des hooks : seuls les éléments postérieurs déclenchent le workflow (ADR 0010). Il
  reste vide avant la première activation, puisqu'aucune date n'aurait de sens. La contrainte
  `active_has_activation_date` interdit en revanche un workflow actif sans date : le planificateur n'aurait pas de
  seuil.
- L'API réécrit `activated_at` à chaque activation, et le garde après une désactivation. Activer un workflow déjà
  actif ne le change pas : le contrat dit « sans effet ». C'est pourquoi les éléments arrivés pendant une
  désactivation sont ignorés : à la réactivation, ils sont antérieurs au nouveau seuil (ADR 0007, ADR 0010).
- `updated_at` est la date de la version actuelle de la définition (contrat : `Workflow.updated_at`). Il vaut
  `created_at` à la création. Seul `PUT /api/workflows/{workflow_id}` le change, dans la même requête que
  `version = version + 1`. Ni l'activation ni `pause_policy` ne le changent. Un run passé se relit avec la
  définition actuelle (ADR 0007), donc `updated_at > run.created_at` dit directement que la définition a changé
  depuis le run.
- `next_node_seq` : la base garantit seulement qu'il vaut au moins 1. Un `UPDATE` peut le faire redescendre sans
  erreur. C'est l'API qui garantit qu'il ne redescend jamais et qu'il reste au-dessus de tout `node_N` du workflow,
  pour qu'un identifiant supprimé ne soit jamais redonné.
- Un index `workflow_user_id_idx` porte sur `user_id`. PostgreSQL n'indexe pas une clé étrangère de lui-même : sans
  cet index, la liste des workflows d'un utilisateur et la suppression d'un compte parcourraient toute la table.

### `workflow_node`

Une ligne par nœud. Le workflow du MVP s'écrit ainsi :

| `node_id` | `kind` | `branch` | `position` | `type` |
| --------- | ------ | -------- | ---------- | ------ |
| `trigger` | trigger | main | 0 | `github.issue_opened` |
| `node_1` | condition | main | 1 | |
| `node_2` | reaction | then | 0 | `discord.send_message` |
| `node_3` | reaction | then | 1 | `github.comment_issue` |
| `node_4` | reaction | else | 0 | `github.comment_issue` |

| Colonne | Type | Défaut | Règle |
| ------- | ---- | ------ | ----- |
| `workflow_id` | `uuid` | | workflow existant ; supprimé avec lui |
| `node_id` | `text` | | `trigger` ou `node_N`, N ≥ 1 |
| `kind` | `text` | | `trigger`, `reaction` ou `condition` |
| `branch` | `text` | | `main`, `then` ou `else` |
| `position` | `integer` | | ≥ 0 ; ordre dans la branche |
| `type` | `text` | | identifiant du catalogue ; vide pour une condition, et seulement pour elle |
| `params` | `jsonb` | `'{}'` | un objet JSON ; son contenu est validé par le serveur contre le catalogue |

Clé primaire : `(workflow_id, node_id)`.

### `watch`

Une surveillance (ADR 0010) : une Action d'une Subscription, avec les paramètres du trigger. Les workflows qui
surveillent la même chose la partagent, et le service n'est interrogé qu'une fois pour tous. Seul le planificateur la
lit et l'écrit : à chaque cycle, il crée une surveillance pour chaque trigger actif qui n'en a pas, avec un curseur à
la plus ancienne activation de ses workflows, et supprime celles qu'aucun workflow actif n'utilise plus.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire | |
| `subscription_id` | `uuid` | | Subscription existante ; supprimée avec elle | ADR 0010 |
| `action` | `text` | | identifiant du catalogue, `service.nom` | contrat, `NodeType` |
| `params` | `jsonb` | `'{}'` | un objet JSON : les paramètres du trigger, sous la forme canonique enregistrée par l'API | ADR 0010 |
| `cursor` | `timestamptz` | | non nul ; l'interrogation suivante part du curseur moins la marge | ADR 0010 |

- `UNIQUE (subscription_id, action, params)` : un workflow retrouve sa surveillance par simple égalité. `jsonb`
  normalise l'ordre des clés et les espaces, et la forme canonique de l'API retire les paramètres facultatifs vides.
- Le curseur ne bouge pas tant que la Subscription est à reconnecter : à la reconnexion, l'interrogation reprend où
  elle s'était arrêtée.
- **Limite connue** : une surveillance a toujours une Subscription. Le trigger d'un service sans Subscription
  (`subscription: none` dans le catalogue) n'a donc pas de surveillance : il n'est jamais interrogé, et son
  workflow ne se déclenche jamais, sans erreur. Un service ajouté par ENG-EXT avec une telle Action doit d'abord
  lever cette limite. Discord n'est pas concerné : sa Subscription retient le serveur où le bot a été ajouté
  (ADR 0019).

### `occurrence`

Un élément trouvé en interrogeant une surveillance, enregistré une seule fois par surveillance même si plusieurs
interrogations le renvoient : c'est la déduplication des hooks. Elle ne garde que ce qui sert à la déduplication.

| Colonne | Type | Défaut | Règle |
| ------- | ---- | ------ | ----- |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire |
| `watch_id` | `uuid` | | surveillance existante ; supprimée avec elle |
| `external_id` | `text` | | 1 à 512 caractères ; l'identifiant de l'élément dans le service (tableau de l'ADR 0010) |
| `occurred_at` | `timestamptz` | | non nul ; date de l'élément dans le service, à sa première lecture |

- `UNIQUE (watch_id, external_id)` est la déduplication. L'ADR 0010 appelle cette colonne « identifiant
  d'occurrence » ; elle s'appelle `external_id` pour ne pas se confondre avec `run.occurrence_id`, qui pointe l'`id`
  de la ligne.
- La purge supprime les occurrences plus anciennes que la fenêtre de rétention (`OCCURRENCE_RETENTION`, 30 jours par
  défaut), par l'index `occurrence_occurred_at_idx`. Un élément plus ancien que la fenêtre est ignoré à
  l'interrogation, pour qu'une occurrence purgée ne revienne pas comme nouvelle.

### `run`

Un run d'un workflow (ADR 0007, ADR 0013), créé par le planificateur pour une occurrence. Il porte les données publiées
par le trigger, comme le `Run` du contrat (`trigger_type`, `trigger_outputs`) : les données personnelles venues d'un
service ne sont que dans `run`. Les étapes des autres nœuds sont dans `run_step`.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire ; seule donnée de la tâche River | ADR 0010 |
| `workflow_id` | `uuid` | | workflow existant ; supprimé avec lui | contrat |
| `occurrence_id` | `uuid` | | occurrence qui l'a déclenché ; vide une fois l'occurrence purgée | ADR 0010 |
| `status` | `text` | | `queued`, `running`, `retrying`, `succeeded`, `failed`, `held` ou `ignored` | contrat, `RunStatus` |
| `trigger_type` | `text` | | Action qui a déclenché le run, `service.nom` | contrat |
| `trigger_outputs` | `jsonb` | `'{}'` | un objet JSON : les clés publiées par le trigger | contrat |
| `occurred_at` | `timestamptz` | | non nul ; date de l'élément, gardée après la purge de l'occurrence | ADR 0010 |
| `created_at` | `timestamptz` | `now()` | non nul | contrat |
| `finished_at` | `timestamptz` | | rempli si et seulement si le run est terminé (`succeeded`, `failed`, `ignored`) | contrat |

- `UNIQUE (workflow_id, occurrence_id)` : un élément relu ne crée pas de second run. PostgreSQL tient les `NULL` pour
  distincts : les runs dont l'occurrence a été purgée ne se gênent pas.
- `run_history_idx`, sur `(workflow_id, created_at DESC, id DESC)`, sert l'historique d'un workflow
  (`GET /runs?workflow_id=…`, #73) : ses runs du plus récent au plus ancien, chaque page reprenant après le
  `(created_at, id)` du dernier run de la précédente. L'index de l'unicité trouve les runs d'un workflow, mais pas dans
  cet ordre : sans celui-ci, chaque page relirait et trierait tout l'historique du workflow. `id` départage les runs
  créés dans une même transaction du planificateur, qui ont le même `created_at`.
- **Limite acceptée** : `GET /runs` sans `workflow_id` trie les runs de tous les workflows de l'utilisateur, ordre
  qu'aucun index ne donne. Chaque page lit donc tous ses runs pour garder les plus récents, et rien ne purge `run` : le
  coût grandit avec l'historique. Sans gravité au volume de la démo (M3). Le lever demanderait `user_id` dans `run`,
  avec un index `(user_id, created_at DESC, id DESC)` : une colonne en double écrite par le planificateur, donc une
  décision de schéma à part.
- `occurred_at` sert à la rétention d'un run `held` : plus ancien que la fenêtre, il est ignoré, même réglé sur
  « traiter ». La date reste là quand l'occurrence est purgée.
- Un run `held` n'a pas de tâche River. Le planificateur la crée quand il le relâche.
- Deux index servent le planificateur et la purge : `run_occurrence_id_idx`, pour le `SET NULL` à la purge des
  occurrences, et `run_held_idx`, partiel, sur les seuls runs `held`, qu'il relit à chaque cycle. Il reste aussi
  petit que le nombre de runs en attente, quelle que soit la taille de l'historique.

### `run_step`

Le résultat d'un nœud dans un run (ADR 0013), écrit par l'exécuteur de run (#48) : le `RunStep` du contrat. Le trigger
n'a pas d'étape : ses données sont dans `run`. Une étape est écrite dès que son nœud se termine, dans sa propre
transaction : une réaction réussie n'est jamais refaite.

| Colonne | Type | Défaut | Règle | Source |
| ------- | ---- | ------ | ----- | ------ |
| `run_id` | `uuid` | | run existant ; supprimée avec lui | ADR 0013 |
| `node_id` | `text` | | `node_N` ; gardé quand le nœud est supprimé, sans clé étrangère (§4) | contrat |
| `seq` | `integer` | | ≥ 1, unique dans le run : l'ordre de première écriture des étapes, celui des `steps` du contrat | contrat |
| `kind` | `text` | | `reaction` ou `condition` | contrat |
| `node_type` | `text` | | `service.nom` de la réaction, tel qu'elle a tourné ; vide pour la condition | contrat |
| `status` | `text` | | `succeeded`, `failed` ou `skipped` | contrat, `StepStatus` |
| `attempts` | `integer` | | ≥ 0 ; 0 pour une étape `skipped` | contrat |
| `started_at`, `finished_at` | `timestamptz` | | dates du dernier essai, dans l'ordre ; vides pour une étape `skipped`, et seulement pour elle | contrat |
| `outputs` | `jsonb` | | un objet JSON, présent pour une réaction réussie et seulement pour elle | contrat |
| `missing_values` | `text[]` | `'{}'` | key paths manquants, sans accolades | ADR 0009 |
| `branch`, `left_missing` | `text`, `boolean` | | présents pour une condition réussie et seulement pour elle ; `then` ou `else` | contrat |
| `error_code`, `error_message` | `text` | | présents pour une étape `failed` et seulement pour elle ; un code de `StepErrorCode`, un message sans secret | contrat, `StepError` |

- Clé primaire `(run_id, node_id)` : un nœud a au plus une étape par run. Un nœud réessayé, ou repris au rejeu,
  remplace son étape, qui garde sa place (`seq`).
- `seq` est calculé par le worker à l'insertion (le plus grand du run, plus un). Un seul worker écrit les étapes d'un
  run à la fois : River ne donne qu'une tâche par run à un seul worker. La prise conditionnelle (ADR 0013, §4) ne suffit
  pas : elle accepte un run `running`, celui d'un essai coupé. Le calcul ne demande pas de séquence, donc aucun `USAGE`
  en plus.
- `seq` est l'ordre de **première écriture** de chaque étape, pas toujours l'ordre d'exécution : un nœud ajouté au
  rejeu avant le nœud en échec s'exécute avant lui, mais prend la place suivante. Le nœud en échec garde la sienne.
- La base ne vérifie pas que le code d'erreur est dans la liste fermée du contrat, seulement sa forme : la liste
  vit dans le contrat et dans `server/internal/node`, et l'agrandir ne demande pas de migration.

## 3. Ce que la base garantit

Chaque règle porte un nom. Une violation renvoie une erreur PostgreSQL qui le donne (`ConstraintName` dans pgx) :

| Contrainte | Refuse |
| ---------- | ------ |
| `workflow_node_pkey` | deux nœuds d'un workflow avec le même identifiant |
| `workflow_node_workflow_id_branch_position_key` | deux nœuds à la même place |
| `workflow_node_node_id_check` | un identifiant mal formé (`node_0`, `Node_1`) |
| `workflow_node_kind_check` | une sorte autre que `trigger`, `reaction` ou `condition` |
| `workflow_node_branch_check` | une branche autre que `main`, `then` ou `else` |
| `workflow_node_position_check` | une position négative |
| `trigger_is_named_trigger` | un trigger qui ne s'appelle pas `trigger`, ou l'inverse |
| `trigger_comes_first` | un trigger ailleurs qu'en tête de la chaîne principale, donc un second trigger |
| `branches_hold_reactions` | autre chose qu'une réaction dans `then` ou `else`, donc une condition imbriquée |
| `only_condition_untyped` | une condition avec un `type`, ou un autre nœud sans `type` |
| `one_condition_per_workflow` | une seconde condition (index unique partiel, sur les seules lignes `condition`) |
| `workflow_node_params_check` | des `params` qui ne sont pas un objet JSON |
| `workflow_node_workflow_id_fkey` | un nœud d'un workflow qui n'existe pas |
| `workflow_user_id_fkey` | un workflow d'un compte qui n'existe pas |
| `workflow_name_check` | un nom vide ou de plus de 100 caractères |
| `workflow_version_check` | une `version` inférieure à 1 |
| `workflow_next_node_seq_check` | un `next_node_seq` inférieur à 1 |
| `workflow_pause_policy_check` | une `pause_policy` autre que `process` ou `ignore` |
| `active_has_activation_date` | un workflow actif sans `activated_at` |
| `user_account_email_check` | une adresse de moins de 3 ou de plus de 254 caractères |
| `user_account_email_key` | deux comptes de même adresse, casse ignorée (index unique sur `lower(email)`) |
| `user_account_password_hash_check` | un mot de passe stocké autrement qu'en haché Argon2id, en clair par exemple |
| `account_confirmation_pkey` | deux liens de confirmation d'un même compte |
| `account_confirmation_token_hash_key` | un même jeton pour deux comptes |
| `account_confirmation_token_hash_check` | une empreinte qui ne fait pas 32 octets |
| `account_confirmation_user_id_fkey` | un lien d'un compte qui n'existe pas |
| `service_state_pkey` | deux états d'un même service |
| `service_state_service_check` | un identifiant de service hors du format du catalogue |
| `service_state_disabled_by_fkey` | un service désactivé par un compte qui n'existe pas |
| `service_state_disabled_by_active_check` | un service actif qui garde l'administrateur de sa désactivation |
| `admin_audit_action_check` | une action hors des six du journal |
| `admin_audit_actor_check` | une action sans acteur |
| `admin_audit_target_check` | une action sans cible |
| `user_session_pkey` | deux sessions de même jeton |
| `user_session_token_hash_check` | une empreinte qui ne fait pas 32 octets |
| `user_session_user_id_fkey` | une session d'un compte qui n'existe pas |
| `watch_subscription_id_action_params_key` | deux surveillances de la même chose, même avec les clés de `params` dans un autre ordre |
| `watch_action_check` | une Action qui n'est pas de la forme `service.nom` |
| `watch_params_check` | des `params` qui ne sont pas un objet JSON |
| `watch_subscription_id_fkey` | une surveillance d'une Subscription qui n'existe pas |
| `occurrence_watch_id_external_id_key` | deux occurrences du même élément pour une surveillance : la déduplication |
| `occurrence_external_id_check` | un identifiant vide ou de plus de 512 caractères |
| `occurrence_watch_id_fkey` | une occurrence d'une surveillance qui n'existe pas |
| `run_workflow_id_occurrence_id_key` | deux runs d'un workflow pour la même occurrence |
| `run_status_check` | un statut hors de `RunStatus` |
| `finished_when_over` | un run terminé sans `finished_at`, ou un run en cours avec |
| `run_trigger_type_check` | un type de trigger qui n'est pas de la forme `service.nom` |
| `run_trigger_outputs_check` | des données du trigger qui ne sont pas un objet JSON |
| `run_workflow_id_fkey` | un run d'un workflow qui n'existe pas |
| `run_occurrence_id_fkey` | un run d'une occurrence qui n'existe pas |
| `run_step_pkey` | deux étapes du même nœud dans un run |
| `run_step_run_id_seq_key` | deux étapes à la même place dans un run |
| `run_step_node_id_check`, `run_step_kind_check`, `run_step_node_type_check`, `run_step_status_check`, `run_step_branch_check`, `run_step_error_code_check` | une étape du trigger, une sorte, un type, un statut, une branche ou un code d'erreur hors de leur forme |
| `run_step_seq_check`, `run_step_attempts_check` | une place avant la première, un nombre d'essais négatif |
| `run_step_outputs_check` | des clés publiées qui ne sont pas un objet JSON |
| `type_of_reaction_only` | une réaction sans type, ou une condition avec |
| `skipped_never_tried`, `tried_has_dates`, `dates_in_order` | une étape `skipped` avec des essais ou des dates, une étape essayée sans dates, une fin avant le début |
| `error_when_failed` | une étape `failed` sans erreur, ou une autre avec |
| `outputs_of_succeeded_reaction` | une réaction réussie sans clés publiées, ou une autre étape avec |
| `branch_of_succeeded_condition` | une condition réussie sans branche, ou une autre étape avec |
| `run_step_run_id_fkey` | une étape d'un run qui n'existe pas |
| `subscription_user_id_service_key` | deux Subscriptions d'un compte au même service |
| `subscription_service_check` | un service vide, ou hors du motif du contrat (`GitHub`, `1password`) |
| `subscription_state_check` | un état autre que `active` ou `needs_reconnect` |
| `subscription_access_token_sealed`, `subscription_refresh_token_sealed` | un jeton qui n'a pas la forme d'un chiffré, en clair par exemple |
| `subscription_account_check` | un compte relié vide |
| `subscription_user_id_fkey` | une Subscription d'un compte qui n'existe pas |
| `oauth_state_pkey`, `oidc_login_pkey` | deux liaisons, ou deux connexions, de même `state` |
| `oauth_state_state_hash_check` | une empreinte qui ne fait pas 32 octets |
| `oauth_state_user_id_fkey` | un `state` d'un compte qui n'existe pas |
| `oauth_state_service_check` | un service hors du motif du contrat |
| `oauth_state_client_check` | un client autre que `web` ou `mobile` |
| `oauth_state_code_verifier_check` | un vérificateur hors de la RFC 7636 |
| `user_identity_pkey` | une identité (émetteur, `sub`) rattachée deux fois |
| `user_identity_issuer_check`, `user_identity_subject_check` | un émetteur ou un `sub` vide, ou de plus de 255 caractères |
| `user_identity_user_id_fkey` | une identité d'un compte qui n'existe pas |
| `oidc_login_state_hash_check`, `oidc_login_binding_hash_check` | une empreinte qui ne fait pas 32 octets |
| `oidc_login_client_check` | un client autre que `web` ou `mobile` |
| `oidc_login_nonce_check` | un `nonce` qui n'a pas la forme de ceux que l'API tire |
| `oidc_login_code_verifier_check` | un vérificateur hors de la RFC 7636 |

S'y ajoutent les clés primaires `id` des autres tables, et les contraintes propres aux tables de River, reprises de son
schéma.

Quand une ligne viole plusieurs contraintes, PostgreSQL rapporte la première dans cet ordre :
1. les `NOT NULL` ;
2. les `CHECK`, par ordre alphabétique de nom ;
3. les clés uniques, clé primaire et index unique partiel compris ;
4. les clés étrangères, vérifiées en fin d'instruction.

Les tests en dépendent. Par exemple, un trigger nommé `node_9` en `main`/0 est refusé par `trigger_is_named_trigger`
avant la clé unique sur `(branch, position)`. En position 9, il viole aussi `trigger_comes_first`, qui passe avant par
ordre alphabétique.

La base ne refuse que les formes interdites qui tiennent dans une ligne. Les règles suivantes portent sur plusieurs
lignes, ou sur la ligne du workflow et celles de ses nœuds. Elles restent à la validation du serveur, qui les vérifie
à l'enregistrement (ADR 0007, #42) :
- un trigger est présent : la forme de l'API l'impose, pas la base ;
- au moins une réaction ;
- la condition est le dernier nœud de la chaîne principale ;
- des branches seulement s'il y a une condition ;
- une branche vide au plus, jamais les deux ;
- des positions sans trou dans chaque branche, à partir de 0 ;
- `next_node_seq` ne redescend jamais, et reste au-dessus de tout `node_N` du workflow.

`TestWorkflowSchemaLeavesMultiRowRulesToTheServer` montre que la base accepte chacune de ces formes (§8). Les règles
qui dépendent du catalogue (types existants, paramètres, key paths) relèvent aussi du serveur, qui les demande aux
connecteurs (ADR 0023).

L'API (`server/internal/workflows`, #42) écrit les lignes à partir de l'arbre du contrat, qui n'a qu'un trigger et
place la condition en dernier : la place de la condition, les branches sans condition et les positions sans trou ne
dépendent donc que de cette écriture. Sa validation refuse un workflow sans réaction ou aux deux branches vides, et
l'écriture de `next_node_seq` passe par `GREATEST`, qui ne le fait jamais redescendre.

## 4. Cascades

```mermaid
flowchart LR
  a["DELETE user_account"] -->|"ON DELETE CASCADE"| w["ses workflows"] -->|"ON DELETE CASCADE"| n["leurs nœuds"]
  a -->|"ON DELETE CASCADE"| s["ses sessions"]
  a -->|"ON DELETE CASCADE"| st["ses liaisons en cours"]
  a -->|"ON DELETE CASCADE"| sub["ses Subscriptions"] -->|"ON DELETE CASCADE"| wa["leurs surveillances"] -->|"ON DELETE CASCADE"| o["leurs occurrences"]
  w -->|"ON DELETE CASCADE"| r["leurs runs"] -->|"ON DELETE CASCADE"| rs["leurs étapes"]
  o -.->|"ON DELETE SET NULL"| r
```

- Supprimer un compte supprime ses sessions, ses Subscriptions, ses workflows et leurs nœuds, dans la même
  instruction (ADR 0005, ADR 0008, SEC-GDPR). La révocation des jetons auprès des fournisseurs, avant cette
  suppression, relève des connecteurs (#128).
- Supprimer le compte d'un administrateur laisse le journal et l'état des services : `admin_audit.actor_id` et
  `service_state.disabled_by` passent à `NULL`.
- Supprimer un workflow supprime ses nœuds, ses runs et leurs étapes.
- Supprimer une Subscription supprime ses surveillances et leurs occurrences. Les runs restent : leur
  `occurrence_id` passe à `NULL`, comme lors de la purge des occurrences.
- **Aucune table ne doit pointer `workflow_node` par clé étrangère.** Enregistrer un workflow remplace toutes ses
  lignes de nœuds dans une transaction (ADR 0007). Une clé étrangère vers `workflow_node` aurait donc deux effets,
  aussi mauvais l'un que l'autre :
  - avec `ON DELETE CASCADE`, chaque modification supprimerait les étapes des runs passés ;
  - sans cascade, la modification serait refusée dès qu'un run existe.

  Une étape de run garde elle-même le `node_id` et le type du nœud (ADR 0007), et pointe au plus le run ou le
  workflow. `run_step` suit cette règle : elle ne pointe que `run`.

## 5. Droits par service

Chaque `GRANT` est écrit dans la migration qui crée la table (ADR 0014). Droits actuels, conformes au tableau de
l'ADR 0010, corrigé par l'ADR 0017 pour les tâches River :

| Table | `area_api` | `area_scheduler` | `area_worker` | `area_connectors` |
| ----- | ---------- | ---------------- | ------------- | ----------------- |
| `user_account` | lecture, `INSERT (email, password_hash, confirmed_at)`, `UPDATE (email, password_hash, created_at, confirmed_at, disabled_at, enabled_at)` | lecture de `id`, `disabled_at` et `enabled_at` | — | — |
| `service_state` | lecture, `INSERT`, `UPDATE (disabled_at, disabled_by, enabled_at)` | lecture | lecture | — |
| `admin_audit` | lecture, `INSERT` | — | — | — |
| `account_confirmation` | lecture, écriture | — | — | — |
| `user_session` | lecture, `INSERT`, `DELETE`, `UPDATE (last_seen_at)` | — | — | — |
| `subscription` | lecture des 5 colonnes de 00010 | lecture des 5 colonnes de 00010 | — | lecture, écriture |
| `oauth_state` | lecture, `INSERT`, `DELETE` | — | — | — |
| `user_identity` | lecture, `INSERT` | — | — | — |
| `oidc_login` | lecture, `INSERT`, `DELETE` | — | — | — |
| `workflow` | lecture, écriture | lecture | lecture | — |
| `workflow_node` | lecture, écriture | lecture | lecture | — |
| `watch` | — | lecture, écriture | — | — |
| `occurrence` | — | lecture, `INSERT`, `DELETE` | — | — |
| `run` | lecture | lecture, `INSERT`, `UPDATE (status, finished_at)` | lecture, `UPDATE (status, finished_at)` | — |
| `run_step` | lecture | — | lecture, `INSERT`, `UPDATE` | — |
| `river_job` | lecture, `INSERT`, `UPDATE (kind)` | lecture, `INSERT`, `UPDATE (kind)` | lecture, écriture | — |
| `river_leader` | lecture | — | lecture, écriture | — |
| `river_queue` | — | — | lecture, écriture | — |
| `river_notification` | — | — | — | — |

« Écriture » désigne `INSERT`, `UPDATE` et `DELETE`. Seule l'API lit les comptes et les sessions ; le
planificateur ne lit d'un compte que ses dates de désactivation et de réactivation. L'API ne modifie d'une session que
sa date de dernière utilisation, et d'un compte que ce que demandent sa confirmation, le remplacement d'une inscription
jamais confirmée et sa désactivation. Elle ne peut écrire `is_admin` ni à la création d'un compte ni après : 00023 a
remplacé l'`INSERT` sur toute la table, donné par 00009, par trois colonnes. Changer un mot de passe ou supprimer un compte (SEC-GDPR) ajoutera
ses droits avec sa tâche. PostgreSQL vérifie une clé étrangère avec les droits du propriétaire de la table, pas avec
ceux du rôle qui écrit : les autres services n'ont pas besoin de lire `user_account` pour écrire une ligne qui le
référence.

Les connecteurs enregistrent, renouvellent et suppriment les Subscriptions (ADR 0008). L'API et le planificateur ne
lisent que `id`, `user_id`, `service`, `state` et `reconnected_at`, par un `GRANT SELECT` colonne par colonne : une
colonne ajoutée plus tard, comme un jeton, leur reste fermée sans changer de `GRANT`. Ces deux rôles doivent donc
nommer les colonnes qu'ils lisent : un `SELECT *` sur `subscription` échoue.

Pour les tables de River :
- l'API (rejeu d'un run) et le planificateur (nouveaux runs) insèrent des tâches. L'insertion de River renvoie la
  ligne insérée, d'où la lecture en plus d'`INSERT` (ADR 0017). Chaque insertion fait
  `ON CONFLICT … DO UPDATE SET kind = river_job.kind`, et PostgreSQL vérifie `UPDATE` sur `kind` même sans conflit :
  ces deux rôles n'ont `UPDATE` que sur cette colonne
  (ADR 0014), et ne peuvent donc ni annuler ni terminer une tâche. Si une version de River change ce `SET`,
  `TestRiverInsertsAsTheServicesThatQueueWork` échoue avec `permission denied`. Ces deux rôles et le worker ont aussi `USAGE` sur `river_job_id_seq`, la séquence de la clé de
  `river_job` (un `bigserial`, ADR 0014) ;
- le worker exécute les tâches, élit le leader dans `river_leader` et tient `river_queue`. Leader, il fait aussi la
  maintenance de River : suppression des tâches terminées, reprise des tâches bloquées, suppression des files
  inutilisées. Il insérera aussi la tâche périodique qui rattrape les runs perdus par un worker (ADR 0013, #91), d'où
  `INSERT` sur `river_job` et `USAGE` sur sa séquence ;
- l'API lit `river_leader` : un bail encore valide prouve qu'un worker tourne (`GET /api/health`, ADR 0026) ;
- `river_notification` ne sert à River que sous SQLite : aucun rôle n'y a de droit ;
- le worker n'a pas `MAINTAIN` sur `river_job`, que demande le reindexer de River (`REINDEX`) : ce reindexer est
  désactivé dans la configuration River du worker, `worker.RiverConfig` (§6).

Pour les tables des hooks (ADR 0010) :
- le planificateur seul tient les surveillances et les occurrences. Il ne modifie jamais une occurrence : il
  l'enregistre, puis la purge ;
- le planificateur crée les runs, et ne change que le statut des runs en attente ; le worker lit les runs et écrit
  leur statut (#48). L'ADR 0010 donne au worker « lecture, écriture » : il n'a sur `run` que `UPDATE` sur `status`
  et `finished_at`, ce dont l'exécuteur a besoin. Il écrit les étapes (`run_step`), et les remplace quand un nœud est
  réessayé, sans jamais en supprimer. Le rejeu (#281) ajoutera ses droits avec sa tâche ;
- l'API lit l'historique des runs (#73).

## 6. Choix et coûts acceptés

- **uuid plutôt qu'entier.** Un identifiant ne se devine pas dans une URL (`/workflows/42` ne mène pas au voisin), et
  tous les identifiants ont le même type que ceux du contrat. Coût : 16 octets au lieu de 8, et des uuid v4
  aléatoires, qui s'insèrent n'importe où dans l'index au lieu de s'ajouter à la fin. L'index grossit un peu plus et
  les insertions ralentissent légèrement, sans effet mesurable à notre échelle. Les uuid v7, triés par date, éviteraient
  ce coût, mais `uuidv7()` n'existe qu'à partir de PostgreSQL 18.
- **La clé des comptes créée par #30.** La clé étrangère `workflow.user_id` existe dès la première migration, sans
  colonne à ajouter plus tard sur des données existantes. Coût : #30 fixe le nom (`user_account`) et le type de l'`id`
  d'une table qui relève des comptes (#37). `user` n'était pas possible : c'est un mot réservé de PostgreSQL.
- **`updated_at` : date de la définition, sans déclencheur.** Il change seulement quand la définition change, avec
  `version`, et pas à l'activation ni au changement de `pause_policy` (§2). L'historique des runs peut ainsi dire si
  la définition a changé depuis un run. Un déclencheur `BEFORE UPDATE` aurait suivi tout changement de la ligne,
  activation comprise, et fait croire à tort que la définition avait changé. Coût : l'API doit écrire `updated_at`
  elle-même, dans la requête qui augmente `version`. Une écriture qui l'oublie laisse une date fausse, sans erreur.
  `TestPostgresStoreReplacesTheDefinition` vérifie cette requête (#42).
- **Reindexer de River désactivé, plutôt que `MAINTAIN` pour le worker.** Chaque nuit, le leader de River reconstruit
  les index de `river_job` (`REINDEX INDEX CONCURRENTLY`), ce qui demande d'être propriétaire de la table ou d'avoir
  `MAINTAIN` (PostgreSQL 17). `MAINTAIN` permettrait aussi `VACUUM`, `ANALYZE`, `CLUSTER` et `LOCK TABLE` sur
  `river_job`, et un `REINDEX` interrompu laisserait un index que le worker ne peut pas supprimer. Le reindexer est
  donc désactivé dans `worker.RiverConfig`, la configuration River du worker, que le test du worker utilise aussi
  (§8). Coût : les index de `river_job` ne sont jamais reconstruits. Une tâche ne naît que pour un run, soit au plus
  quelques centaines par jour à la démo, et River supprime les tâches terminées après 24 h : l'effet ne se mesure pas
  à notre échelle. À revoir, avec `MAINTAIN`, si le volume de tâches devenait important.

## 7. Migrations

Les règles viennent de l'ADR 0017 :
- un fichier `server/migrations/NNNNN_<slug>.sql` par migration, numéroté à la suite, avec une section
  `-- +goose Up`. Cette ligne est une annotation de goose : PostgreSQL la lit comme un commentaire ;
- les fichiers sont intégrés au binaire (`migrations.FS`, `//go:embed`), et joués dans l'ordre par
  `database.Migrate`, chacun dans sa transaction ;
- une migration mergée ne se modifie plus : une correction passe par une nouvelle migration ;
- pas de section `-- +goose Down` exigée ;
- les migrations de River sont copiées, une par version (`NNNNN_river_VVV.sql`). `TestRiverMigrationsMatchRiver`
  (`server/migrations/river_test.go`), sans base, compare chaque copie au SQL inclus dans la version de River du
  `go.mod`, en ignorant les commentaires et nos `GRANT`. Il échoue si une ligne diffère, s'il manque la copie d'une
  version de River, ou si une copie ne correspond à aucune version. C'est le garde-fou de la conséquence négative de
  l'ADR 0017 : à chaque montée de version de River, il dit quelles migrations copier.

## 8. Preuve

Les tests de `server/internal/database/` jouent les vraies migrations sur un schéma vide. Les dates sont celles du
premier relevé ; tous les tests de cette section ont été rejoués le 29/12/2026, avec le même résultat.

| Test | Résultat attendu | Résultat (10/12/2026) |
| ---- | ---------------- | --------------------- |
| `TestWorkflowSchemaAcceptsValidShapes` | une AREA, cinq réactions, une condition avec deux branches, une condition avec une branche vide : acceptées | conforme |
| `TestWorkflowSchemaRejectsInvalidShapes` | 22 formes interdites, chacune refusée par la contrainte attendue (§3) | conforme |
| `TestWorkflowSchemaLeavesMultiRowRulesToTheServer` | 7 formes interdites que la base accepte, une par règle laissée au serveur (§3) | conforme |
| `TestWorkflowSchemaDeletesWorkflowsWithTheirAccount` | après suppression du compte : 0 workflow, 0 nœud | conforme |
| `TestWorkflowSchemaGrants` | 4 rôles × 4 tables × 4 droits de table, comme au §5 | conforme |
| `TestWorkflowSchemaAPICreatesWorkflow` | en `area_api` : workflow créé | conforme |
| `TestSubscriptionSchemaAcceptsValidRows` | une Subscription créée `active`, sans `reconnected_at` ; un second service du même compte accepté ; passage à `needs_reconnect` accepté | conforme (11/12/2026) |
| `TestSubscriptionSchemaRejectsInvalidRows` | 6 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme (11/12/2026) |
| `TestSubscriptionSchemaDeletesSubscriptionsWithTheirAccount` | après suppression du compte : 0 Subscription | conforme (11/12/2026) |
| `TestSubscriptionSchemaGrants` | 4 rôles × 5 droits de table, et 3 rôles × 5 colonnes × 3 droits de colonne, comme au §5 | conforme (11/12/2026) |
| `TestSubscriptionSchemaClosesLaterColumnsToReaders` | une colonne ajoutée après la migration, dans une transaction annulée : fermée à `area_api` et `area_scheduler`, ouverte à `area_connectors` | conforme (11/12/2026) |
| `TestSubscriptionSchemaWorksWithTheServiceRoles` | en `area_connectors` : Subscription créée puis mise à reconnecter ; en `area_api` et `area_scheduler` : ses 5 colonnes lues ; refusés (`42501`) : un changement d'état par l'API, un ajout par le planificateur, une lecture par le worker | conforme (11/12/2026) |
| `TestWatchSchemaRejectsInvalidRows` | 5 lignes interdites, chacune refusée par la contrainte attendue (§3), dont des `params` identiques dans un autre ordre | conforme (11/12/2026) |
| `TestWatchSchemaDeletesWatchesWithTheirSubscription` | après suppression de la Subscription : 0 surveillance | conforme (11/12/2026) |
| `TestWatchSchemaGrants` | 4 rôles × 5 droits de table, comme au §5 | conforme (11/12/2026) |
| `TestOccurrenceSchemaRejectsInvalidRows` | 3 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme (11/12/2026) |
| `TestOccurrenceSchemaDeletesOccurrencesWithTheirWatch` | après suppression de la Subscription : 0 occurrence | conforme (11/12/2026) |
| `TestOccurrenceSchemaGrants` | 4 rôles × 5 droits de table, comme au §5 | conforme (11/12/2026) |
| `TestRunSchemaRejectsInvalidRows` | 7 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme (11/12/2026) |
| `TestRunSchemaAcceptsRunsWithoutOccurrence` | deux runs d'un workflow sans occurrence acceptés | conforme (11/12/2026) |
| `TestRunSchemaCascades` | occurrence purgée ou Subscription supprimée : run gardé, `occurrence_id` vide ; workflow supprimé : ses runs avec lui | conforme (11/12/2026) |
| `TestRunSchemaGrants` | 4 rôles × 5 droits de table, et `UPDATE` sur 5 colonnes pour 4 rôles, comme au §5 | conforme (11/12/2026) |
| `TestLinkSchemaKeepsTheTokensToTheConnectors` | colonnes des jetons et compte relié : lus et modifiés par `area_connectors` seul | conforme (12/12/2026) |
| `TestLinkSchemaRejectsAnEmptyAccount` | compte relié vide refusé par `subscription_account_check` | conforme (12/12/2026) |
| `TestLinkSchemaAcceptsAState`, `TestLinkSchemaRejectsInvalidStates` | un `state` valide accepté ; 5 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme (12/12/2026) |
| `TestLinkSchemaDeletesTheStatesOfAnAccount` | après suppression du compte : 0 `state` | conforme (12/12/2026) |
| `TestLinkSchemaStateGrants` | 4 rôles × 5 droits sur `oauth_state`, comme au §5 | conforme (12/12/2026) |
| `TestConnectorsStoreRecordsAndReconnectsASubscription` | en `area_connectors` : Subscription créée avec ses jetons ; reliée à nouveau : jetons remplacés ; reliée après une pause : `active`, `reconnected_at` noté | conforme (12/12/2026) |
| `TestLinkFlowFromConsentToSubscription` | liaison complète, `state` en `area_api`, Subscription en `area_connectors`, faux fournisseur qui vérifie PKCE ; `state` rejoué refusé | conforme (12/12/2026) |
| `TestTokenSchemaRefusesATokenInClear` | 5 jetons qui n'ont pas la forme d'un chiffré, refusés par `subscription_access_token_sealed` ou `subscription_refresh_token_sealed` | conforme (29/12/2026) |
| `TestTokenMigrationErasesTheTokensInClear` | base arrêtée à 00017 puis migrée : jetons en clair effacés, Subscription `needs_reconnect` ; Subscription sans jeton inchangée | conforme (29/12/2026) |
| `TestOIDCSchemaAcceptsAnIdentityAndALogin` | une identité et une connexion en cours acceptées | conforme (29/12/2026) |
| `TestOIDCSchemaRejectsAnIdentityTwice`, `TestOIDCSchemaRejectsInvalidRows` | une identité déjà rattachée refusée ; 10 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme (29/12/2026) |
| `TestOIDCSchemaDeletesTheIdentitiesOfAnAccount` | après suppression du compte : 0 identité | conforme (29/12/2026) |
| `TestOIDCSchemaGrants` | 4 rôles sur `user_identity` et `oidc_login`, comme au §5 | conforme (29/12/2026) |
| `TestRunSchemaIndexesTheHeldRuns` | `run_held_idx` existe, sur `occurred_at`, partiel sur `status = 'held'` | conforme (11/12/2026) |
| `TestRunSchemaIndexesTheHistory` | `run_history_idx` existe, sur `(workflow_id, created_at DESC, id DESC)` | conforme (17/12/2026) |
| `TestRunStepSchemaRejectsInvalidRows` | 23 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme (11/12/2026) |
| `TestRunStepSchemaGoesWithItsRun` | workflow supprimé : les étapes de ses runs avec lui | conforme (11/12/2026) |
| `TestRunStepSchemaGrants` | 4 rôles × 5 droits de table, comme au §5 | conforme (11/12/2026) |
| `TestRiverSchemaGrants` | droits des 4 rôles sur les tables de River, les colonnes de `river_job` (`UPDATE` sur `kind` seulement pour l'API et le planificateur) et leurs séquences, comme dans les migrations 00002 et 00004 ; aucun sur `river_notification`, qui ne sert que sous SQLite | conforme (10/12/2026) |
| `TestRiverInsertsAsTheServicesThatQueueWork` | en `area_api` et `area_scheduler` : tâche insérée dans une transaction ; une même tâche unique insérée deux fois, la deuxième ignorée comme doublon | conforme (10/12/2026) |
| `TestRiverRefusesJobsFromTheConnectors` | en `area_connectors` : insertion d'une tâche refusée (`42501`) | conforme (10/12/2026) |
| `TestRiverWorkerRunsTheQueueAndItsMaintenance` | en `area_worker`, avec `worker.RiverConfig` (reindexer désactivé) : élu leader, tâche du planificateur exécutée, tâche périodique insérée par le leader, tâche terminée depuis 2 jours supprimée, tâche bloquée en `running` reprise, file inutilisée supprimée, aucun avertissement ni erreur dans les logs de River | conforme (10/12/2026) |

Les tests de `server/internal/auth/postgres_test.go` jouent aussi les migrations, puis utilisent les comptes et les
sessions en `area_api`, ce qui vérifie ses droits par colonne :

| Test | Résultat attendu | Résultat (10/12/2026) |
| ---- | ---------------- | --------------------- |
| `TestPostgresStoreFindsAnAccountWhateverTheCaseOfItsAddress` | compte retrouvé par une autre casse, adresse gardée telle que saisie | conforme |
| `TestPostgresStoreRefusesATakenAddressWhateverItsCase` | seconde inscription refusée par `user_account_email_key` | conforme |
| `TestPostgresStoreReportsAnUnknownAddress` | aucun compte pour une adresse inconnue | conforme |
| `TestPostgresStoreRefusesAPasswordThatIsNotHashed` | mot de passe en clair refusé par `user_account_password_hash_check` | conforme |
| `TestPostgresStoreKeepsTouchesAndDeletesASession` | session créée, relue, date d'utilisation réécrite, supprimée | conforme |

Ceux de `postgres_confirmation_test.go`, au même endroit, et de `server/internal/database/confirmation_schema_test.go`
vérifient la confirmation des comptes :

| Test | Résultat attendu | Résultat (23/12/2026) |
| ---- | ---------------- | --------------------- |
| `TestPostgresStoreConfirmsAnAccountOnce` | lien inconnu, expiré ou déjà utilisé refusé, sans donner de haché à vérifier ; compte confirmé par le bon lien | conforme |
| `TestPostgresStoreReplacesALink` | ancien lien refusé, nouveau accepté ; aucun lien pour un compte confirmé ou inconnu | conforme |
| `TestPostgresStoreReplacesAnAccountNeverConfirmed` | seconde inscription acceptée, même compte, nouveau haché, ancien lien refusé | conforme |
| `TestPostgresStoreRefusesALinkReplacedMeanwhile` | lien ouvert pendant qu'une autre inscription le remplace : refusé, compte toujours à confirmer | conforme |
| `TestConfirmationSchemaRejectsInvalidRows` | 4 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme |
| `TestConfirmationSchemaDeletesTheLinkOfAnAccount` | compte supprimé : son lien avec lui | conforme |
| `TestConfirmationSchemaGrants` | droits du §5, `UPDATE` de colonne compris | conforme |
| `TestConfirmationMigrationKeepsTheAccountsUsable` | compte créé avant 00021 : confirmé ; créé après : à confirmer | conforme |

Le 30/12/2026, ces tests de `admin_schema_test.go` vérifient les tables d'administration :

| Test | Résultat attendu | Résultat (30/12/2026) |
| ---- | ---------------- | --------------------- |
| `TestAdminSchemaRejectsInvalidRows` | 7 lignes interdites, chacune refusée par la contrainte attendue (§3) | conforme |
| `TestAdminSchemaDefaults` | un nouveau compte est actif et n'est pas administrateur | conforme |
| `TestAdminSchemaOutlivesTheAdministrator` | administrateur supprimé : son journal reste, et le service reste désactivé | conforme |
| `TestAdminSchemaGrants` | droits du §5 : l'API ne peut ni écrire `is_admin`, ni modifier ou effacer le journal | conforme |

Sans base, ces tests sont sautés. Pour les rejouer sur le compose de #28 :

```bash
docker compose -f compose.yaml -f compose.dev.yaml up -d --wait db
export TEST_DATABASE_URL="postgres://area_migrator:<mot de passe>@127.0.0.1:5432/area"
export TEST_API_DATABASE_URL="postgres://area_api:<mot de passe>@127.0.0.1:5432/area"
# Rôles des autres services, pour les tests de la file River (river_test.go)
export TEST_SCHEDULER_DATABASE_URL="postgres://area_scheduler:<mot de passe>@127.0.0.1:5432/area"
export TEST_WORKER_DATABASE_URL="postgres://area_worker:<mot de passe>@127.0.0.1:5432/area"
export TEST_CONNECTORS_DATABASE_URL="postgres://area_connectors:<mot de passe>@127.0.0.1:5432/area"
cd server && go test -count=1 -v ./internal/database ./internal/auth
```
