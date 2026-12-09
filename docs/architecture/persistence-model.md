# Modèle de persistance

Version 0, du 09/12/2026. Cette page décrit les tables créées par les migrations de `server/migrations/`, leurs
contraintes, leurs cascades et les droits de chaque service. Elle suit les ADR 0002 (PostgreSQL), 0007 (modèle de
workflow), 0010 (hooks et droits par service), 0014 (rôles et `GRANT`) et 0017 (pilote et migrations). La forme d'un
workflow et ses règles sont expliquées dans [le modèle de workflow](workflow-model.md).

## 1. En bref

- Une base PostgreSQL 17, partagée par les quatre services, chacun avec son rôle (ADR 0005, ADR 0014).
- Un workflow est stocké en **lignes** : un en-tête dans `workflow`, une ligne par nœud dans `workflow_node`
  (ADR 0007). La base refuse seule les formes interdites, même si le code a un bug.
- Tous les identifiants sont des **uuid**, tirés par PostgreSQL (`gen_random_uuid()`).
- Supprimer un compte supprime ses workflows, puis leurs nœuds, **sans code** : `ON DELETE CASCADE`.

Tables présentes à ce jour :

| Migration | Tables | Tâche |
| --------- | ------ | ----- |
| `00001_create_workflows.sql` | `user_account` (clé seule), `workflow`, `workflow_node` | #30 |

À venir, chacune par sa propre migration : les colonnes des comptes (#37), les Subscriptions, les surveillances
(`watch`), les occurrences, les runs et leurs étapes, les tables de River (#45).

```mermaid
erDiagram
  user_account ||--o{ workflow : "possède (cascade)"
  workflow ||--|{ workflow_node : "contient (cascade)"
  user_account {
    uuid id PK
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

## 2. Tables

### `user_account`

Le compte qui possède les workflows. #30 ne crée que sa clé, pour que `workflow.user_id` soit une vraie clé
étrangère dès la première migration. La tâche des comptes (#37) ajoute les autres colonnes (e-mail, mot de passe
haché…) et les droits sur la table, par `ALTER TABLE`.

| Colonne | Type | Défaut | Règle |
| ------- | ---- | ------ | ----- |
| `id` | `uuid` | `gen_random_uuid()` | clé primaire |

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
| `next_node_seq` | `integer` | `1` | ≥ 1 ; prochain N de `node_N`, ne redescend jamais | ADR 0007 |
| `created_at` | `timestamptz` | `now()` | non nul | contrat |
| `updated_at` | `timestamptz` | `now()` | non nul ; **écrit par l'API** à chaque modification | contrat |

- `paused` n'est pas une colonne : il se calcule à partir de l'état des Subscriptions du workflow (ADR 0008).
- `activated_at` est le seuil des hooks : seuls les éléments postérieurs déclenchent le workflow (ADR 0010). Il
  reste vide avant la première activation, puisqu'aucune date n'aurait de sens. La contrainte
  `active_has_activation_date` interdit en revanche un workflow actif sans date : le planificateur n'aurait pas de
  seuil.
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

## 3. Ce que la base garantit

Chaque règle porte un nom. Une violation renvoie une erreur PostgreSQL qui le donne (`ConstraintName` dans pgx) :

| Contrainte | Refuse |
| ---------- | ------ |
| `workflow_node_pkey` | deux nœuds d'un workflow avec le même identifiant |
| `workflow_node_workflow_id_branch_position_key` | deux nœuds à la même place |
| `workflow_node_node_id_check` | un identifiant mal formé (`node_0`, `Node_1`) |
| `trigger_is_named_trigger` | un trigger qui ne s'appelle pas `trigger`, ou l'inverse |
| `trigger_comes_first` | un trigger ailleurs qu'en tête de la chaîne principale, donc un second trigger |
| `branches_hold_reactions` | autre chose qu'une réaction dans `then` ou `else`, donc une condition imbriquée |
| `only_condition_untyped` | une condition avec un `type`, ou un autre nœud sans `type` |
| `one_condition_per_workflow` | une seconde condition (index unique partiel, sur les seules lignes `condition`) |
| `workflow_node_params_check` | des `params` qui ne sont pas un objet JSON |
| `workflow_node_workflow_id_fkey` | un nœud d'un workflow qui n'existe pas |
| `workflow_user_id_fkey` | un workflow d'un compte qui n'existe pas |
| `workflow_name_check` | un nom vide ou de plus de 100 caractères |
| `workflow_pause_policy_check` | une `pause_policy` autre que `process` ou `ignore` |
| `active_has_activation_date` | un workflow actif sans `activated_at` |

Quand une ligne viole plusieurs contraintes `CHECK`, PostgreSQL les vérifie par ordre alphabétique de nom et
rapporte la première.

Trois règles portent sur plusieurs lignes à la fois. Elles restent à la validation du serveur, qui les vérifie à
l'enregistrement (ADR 0007, #42) :
- la condition est le dernier nœud de la chaîne principale ;
- des branches seulement s'il y a une condition ;
- des positions sans trou dans chaque branche.

Les règles qui dépendent du catalogue (types existants, paramètres, key paths) relèvent aussi du serveur.

## 4. Cascades

```mermaid
flowchart LR
  a["DELETE user_account"] -->|"ON DELETE CASCADE"| w["ses workflows"] -->|"ON DELETE CASCADE"| n["leurs nœuds"]
```

- Supprimer un compte supprime ses workflows et leurs nœuds, dans la même instruction (ADR 0005, SEC-GDPR).
- Supprimer un workflow supprime ses nœuds. L'historique de ses runs suivra la même règle quand la table des runs
  existera.

## 5. Droits par service

Chaque `GRANT` est écrit dans la migration qui crée la table (ADR 0014). Droits actuels, conformes au tableau de
l'ADR 0010 :

| Table | `area_api` | `area_scheduler` | `area_worker` | `area_connectors` |
| ----- | ---------- | ---------------- | ------------- | ----------------- |
| `user_account` | — | — | — | — |
| `workflow` | lecture, écriture | lecture | lecture | — |
| `workflow_node` | lecture, écriture | lecture | lecture | — |

« Écriture » désigne `INSERT`, `UPDATE` et `DELETE`. `area_api` n'a aucun droit sur `user_account`, et peut pourtant
créer un workflow : PostgreSQL vérifie une clé étrangère avec les droits du propriétaire de la table, pas avec ceux du
rôle qui écrit. Les droits sur `user_account` arrivent avec ses colonnes (#37).

## 6. Choix et coûts acceptés

- **uuid plutôt qu'entier.** Un identifiant ne se devine pas dans une URL (`/workflows/42` ne mène pas au voisin), et
  tous les identifiants ont le même type que ceux du contrat. Coût : 16 octets au lieu de 8, et des uuid v4
  aléatoires, qui s'insèrent n'importe où dans l'index au lieu de s'ajouter à la fin. L'index grossit un peu plus et
  les insertions ralentissent légèrement, sans effet mesurable à notre échelle. Les uuid v7, triés par date, éviteraient
  ce coût, mais `uuidv7()` n'existe qu'à partir de PostgreSQL 18.
- **La clé des comptes créée par #30.** La clé étrangère `workflow.user_id` existe dès la première migration, sans
  colonne à ajouter plus tard sur des données existantes. Coût : #30 fixe le nom (`user_account`) et le type de l'`id`
  d'une table qui relève des comptes (#37). `user` n'était pas possible : c'est un mot réservé de PostgreSQL.
- **`updated_at` sans déclencheur.** L'API l'écrit à chaque modification, dans la même requête que `version`. Un
  déclencheur le ferait seul, mais ajouterait de la logique cachée dans la base. Coût : une écriture qui l'oublie
  laisse une date fausse, sans erreur.

## 7. Migrations

Les règles viennent de l'ADR 0017 :
- un fichier `server/migrations/NNNNN_<slug>.sql` par migration, numéroté à la suite, avec une section
  `-- +goose Up`. Cette ligne est une annotation de goose : PostgreSQL la lit comme un commentaire ;
- les fichiers sont intégrés au binaire (`migrations.FS`, `//go:embed`), et joués dans l'ordre par
  `database.Migrate`, chacun dans sa transaction ;
- une migration mergée ne se modifie plus : une correction passe par une nouvelle migration ;
- pas de section `-- +goose Down` exigée.

## 8. Preuve

Les tests de `server/internal/database/schema_test.go` jouent les vraies migrations sur un schéma vide, puis :

| Test | Résultat attendu | Résultat (09/12/2026) |
| ---- | ---------------- | --------------------- |
| `TestWorkflowSchemaAcceptsValidShapes` | une AREA, cinq réactions, une condition avec deux branches, une condition avec une branche vide : acceptées | conforme |
| `TestWorkflowSchemaRejectsInvalidShapes` | 15 formes interdites, chacune refusée par la contrainte attendue (§3) | conforme |
| `TestWorkflowSchemaDeletesWorkflowsWithTheirAccount` | après suppression du compte : 0 workflow, 0 nœud | conforme |
| `TestWorkflowSchemaGrants` | 4 rôles × 3 tables × 4 droits, comme au §5 | conforme |
| `TestWorkflowSchemaAPICreatesWorkflowWithoutReadingAccounts` | en `area_api` : workflow créé ; lecture de `user_account` refusée | conforme |

Sans base, ces tests sont sautés. Pour les rejouer sur le compose de #28 :

```bash
docker compose -f compose.yaml -f compose.dev.yaml up -d --wait
export TEST_DATABASE_URL="postgres://area_migrator:<mot de passe>@127.0.0.1:5432/area"
export TEST_API_DATABASE_URL="postgres://area_api:<mot de passe>@127.0.0.1:5432/area"
cd server && go test -count=1 -v ./internal/database
```
