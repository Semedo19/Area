# Modèle de workflow

État au 29/12/2026. Cette page décrit le modèle fixé par les ADR 0007 (modèle et validation), 0009 (valeur
manquante), 0010 (hooks), 0012 (`about.json`) et 0023 (validation par les connecteurs), tel que le contrat
`contracts/openapi.yaml` l'expose. L'exécution et
les échecs sont dans [la sémantique d'échec](failure-semantics.md).

## 1. Forme d'un workflow

Un workflow est une **chaîne principale** : le trigger (une Action), puis des réactions (des REActions). Elle peut
finir par **une condition**, suivie de deux branches de réactions, `then` et `else`. Les branches terminent le
workflow : elles ne se rejoignent pas, et ne contiennent ni condition ni trigger.

Le workflow du MVP (`planning/services-actions-reactions.md`, §3) :

```mermaid
flowchart LR
  trigger["trigger<br/>github.issue_opened"] --> node_1{"node_1<br/>labels contient bug ?"}
  node_1 -->|then| node_2["node_2<br/>discord.send_message"] --> node_3["node_3<br/>github.comment_issue"]
  node_1 -->|else| node_4["node_4<br/>github.comment_issue"]
```

Le même workflow, tel que le client l'envoie à `POST /api/workflows` :

```json
{
  "name": "Tri des bugs",
  "trigger": {"type": "github.issue_opened", "params": {"repo": "equipe/area"}},
  "reactions": [],
  "condition": {
    "id": "node_1",
    "params": {"left": "{{ trigger.labels }}", "operator": "contains", "right": "bug"},
    "then_reactions": [
      {"id": "node_2", "type": "discord.send_message",
       "params": {"channel": "…", "text": "{{ trigger.title }} : {{ trigger.url }}"}},
      {"id": "node_3", "type": "github.comment_issue",
       "params": {"repo": "equipe/area", "number": "{{ trigger.number }}", "text": "…"}}
    ],
    "else_reactions": [
      {"id": "node_4", "type": "github.comment_issue",
       "params": {"repo": "equipe/area", "number": "{{ trigger.number }}", "text": "…"}}
    ]
  }
}
```

Formes valides et refusées :

| Forme | Valide ? | Pourquoi |
| ----- | -------- | -------- |
| trigger → 1 réaction (une AREA) | oui | le plus petit workflow |
| trigger → n réactions, sans condition | oui | aucun nombre maximal de réactions |
| trigger → réactions → condition → deux branches | oui | le MVP |
| condition dont une branche est vide (un filtre) | oui | « seulement si le label est bug », sans réaction inutile (ADR 0007) |
| les deux branches vides | non, `both_branches_empty` | la condition ne servirait à rien |
| aucune réaction | non, `no_reaction` | rien ne serait fait |
| deux triggers, deux conditions, une condition dans une branche, des branches sans condition | inexprimable dans l'API | le contrat n'a qu'un `trigger`, au plus une `condition`, et des branches qui ne contiennent que des réactions |

Le modèle ne fixe aucun nombre maximal de réactions, ni dans le contrat, ni en base.

### Où chaque règle est garantie

L'API manipule un arbre, la base une ligne par nœud (ADR 0007). Une règle est garantie à un ou plusieurs de ces
niveaux :

| Règle | Forme de l'API | Base ([modèle de persistance](persistence-model.md)) | Validation du serveur |
| ----- | :------------: | :-------------------------------------------: | :-------------------: |
| un trigger présent | oui | | |
| au plus un trigger, en tête | oui | oui | |
| au plus une condition, jamais dans une branche | oui | oui | |
| des branches qui ne contiennent que des réactions | oui | oui | |
| la condition est le dernier nœud de la chaîne principale | oui | | oui |
| des branches seulement s'il y a une condition | oui | | oui |
| une branche vide au plus | | | oui |
| au moins une réaction | | | oui |
| deux nœuds ne partagent ni une place ni un identifiant | | oui | oui |

Avec le schéma de `server/migrations/00001_create_workflows.sql`, le MVP s'écrit ainsi en base :

| `node_id` | `kind` | `branch` | `position` | `type` |
| --------- | ------ | -------- | ---------- | ------ |
| `trigger` | trigger | main | 0 | `github.issue_opened` |
| `node_1` | condition | main | 1 | |
| `node_2` | reaction | then | 0 | `discord.send_message` |
| `node_3` | reaction | then | 1 | `github.comment_issue` |
| `node_4` | reaction | else | 0 | `github.comment_issue` |

## 2. Identifiants et key paths

- Le trigger s'appelle `trigger`. Tout autre nœud, condition comprise, s'appelle `node_N`, avec N tiré du compteur
  `next_node_seq` du workflow. Le compteur ne redescend jamais : un identifiant supprimé n'est jamais réutilisé
  (`node_id_reused`), et une étape de run désigne toujours le même nœud.
- Après des modifications, `node_5` peut précéder `node_3` : l'identifiant n'est pas une position.
- Un key path s'écrit `{{ trigger.cle }}` ou `{{ node_N.cle }}`, sur un seul niveau, espaces facultatifs. Un texte qui
  n'a pas cette forme (`{{ trigger }}`, `{{ Trigger.title }}`) reste du texte : il n'est ni refusé ni interprété.
  Reconnaissance : `server/internal/keypath`.
- Un nœud lit le trigger et les réactions placées avant lui sur son chemin : la chaîne principale, puis les nœuds
  précédents de sa branche. Jamais l'autre branche, ni lui-même, ni un nœud qui le suit. La condition ne publie rien.

Dans le MVP :

| Nœud | Peut lire |
| ---- | --------- |
| `node_1` (condition) | `trigger` |
| `node_2` | `trigger` |
| `node_3` | `trigger`, `node_2` |
| `node_4` | `trigger` |

## 3. Paramètres, clés publiées et types

Chaque Action et REAction déclare dans le catalogue (`GET /api/about.json`, ADR 0012) :
- ses **paramètres** : identifiant, type, obligatoire ou non, sans valeur par défaut ;
- ses **clés publiées** : identifiant, type, facultative ou non. Seule une clé facultative peut manquer à l'exécution
  (ADR 0009).

Cinq types existent, chacun avec un format texte fixe, qui ne dépend ni de la langue ni du fuseau de l'utilisateur
(ADR 0009) :

| Type | Texte dans un paramètre texte | Exemple |
| ---- | ----------------------------- | ------- |
| `string` | tel quel | `Crash au démarrage` |
| `number` | notation décimale, point, sans zéro inutile | `42`, `3.5` |
| `boolean` | `true` ou `false` | `false` |
| `datetime` | RFC 3339 en UTC, à la seconde | `2026-12-05T14:00:00Z` |
| `string_list` | éléments séparés par « , », rien pour une liste vide | `bug, docs` |

- Un paramètre texte accepte du texte mêlé de key paths de tout type, écrits dans ce format.
- Un paramètre d'un autre type accepte une valeur de ce type, ou un key path seul du même type :
  `"number": "{{ trigger.number }}"` est valide, `"number": "{{ trigger.title }}"` ne l'est pas (`key_type_mismatch`).
- Les paramètres facultatifs absents, vides (`""`, `[]`) ou `null` sont retirés à l'enregistrement, et le serveur
  n'ajoute aucune valeur par défaut. Deux workflows qui surveillent la même chose ont ainsi les mêmes paramètres de
  trigger, et partagent une seule surveillance (ADR 0010).

## 4. Condition

Une condition est **une seule comparaison** : `left`, un key path seul ; `operator`, pris dans une liste fermée selon
le type de `left` ; `right`, une valeur littérale de ce type, absente pour les opérateurs qui n'en prennent pas. Rien
n'est évalué : ni expression, ni code.

| Type de `left` | Opérateurs avec `right` | Opérateurs sans `right` |
| -------------- | ----------------------- | ----------------------- |
| `string` | `equals`, `not_equals`, `contains`, `not_contains` | `is_empty`, `is_not_empty` |
| `string_list` | `contains`, `not_contains` | `is_empty`, `is_not_empty` |
| `number`, `datetime` | `equals`, `not_equals`, `greater_than`, `less_than` | |
| `boolean` | | `is_true`, `is_false` |

- Les comparaisons de texte respectent la casse. Sur une liste, `contains` cherche un élément égal, pas un morceau de
  texte : « contient bug » est faux pour le label `debug`.
- `right` s'écrit dans le format texte de son type (ADR 0009) : un nombre en notation décimale avec un point, sans
  exposant (`3.5`) ; une date en RFC 3339 avec son fuseau (`2026-12-14T09:00:00+01:00`) ; pour une `string_list`, un
  élément. Un `right` vide (`""`) compte comme présent, alors qu'un paramètre facultatif vide d'un nœud est retiré à
  l'enregistrement (§3). Le builder n'envoie donc pas `right` pour un opérateur qui n'en prend pas.
- Les dates se comparent **à la seconde**, comme les messages les écrivent (ADR 0009) : une date recopiée depuis un
  message est égale à la valeur dont elle vient, même si le service donnait des fractions de seconde.
- Les opérateurs sont publiés dans `about.json` (`condition_operators`), avec leur texte dans chaque langue. Les
  clients n'en codent aucun en dur.
- Sur une valeur manquante, la condition **n'échoue pas** : la valeur se comporte comme le vide de son type
  (ADR 0009). Pendant son évaluation, seul un key path hors déclaration la fait échouer (§7).

| Sur une valeur manquante | Opérateurs |
| ------------------------ | ---------- |
| vrai | `is_empty`, `not_equals`, `not_contains` |
| faux | `is_not_empty`, `equals`, `contains`, `greater_than`, `less_than`, `is_true`, `is_false` |

Un booléen manquant n'est ni vrai ni faux : `is_true` et `is_false` sont faux tous les deux. La description de chaque
opérateur dans `about.json` le dit, et le builder l'affiche.

## 5. Validation à l'enregistrement

`POST /api/workflows` et `PUT /api/workflows/{workflow_id}` vérifient tout, et renvoient **toutes** les erreurs à
la fois, en `422`. Chaque erreur porte un code stable, que les clients traduisent, et le chemin de l'endroit fautif,
nœud désigné par son identifiant :

```json
{"errors": [
  {"code": "unknown_key", "path": "node_2.params.text", "args": {"ref": "trigger.titel"}},
  {"code": "operator_type_mismatch", "path": "node_1.params.operator", "args": {"type": "string_list"}}
]}
```

| Famille | Ce qui est vérifié | Codes |
| ------- | ------------------ | ----- |
| champs | nom de 1 à 100 caractères | `name_empty`, `name_too_long` |
| structure | règles du §1, identifiants du §2 | `no_reaction`, `both_branches_empty`, `invalid_node_id`, `duplicate_node_id`, `node_id_reused` |
| catalogue | le trigger est une Action, chaque réaction une REAction ; paramètres complets, connus, du bon type, et acceptés par la validation propre au type de nœud (ENG-EXT) | `unknown_node_type`, `deprecated_node_type`, `missing_param`, `unknown_param`, `param_type_mismatch`, `invalid_param_value` |
| références | chaque key path désigne un nœud visible, une clé qu'il déclare, d'un type accepté à cet endroit | `unknown_node`, `unknown_key`, `key_type_mismatch` |
| condition | `left` est un key path seul ; opérateur permis pour son type ; `right` présent ou absent selon l'opérateur, et lisible dans ce type | `invalid_key_path`, `operator_type_mismatch`, `missing_operand`, `unexpected_operand`, `invalid_operand` |

La liste fermée et le sens de chaque code sont dans le contrat (`ValidationErrorCode`). Un nœud est désigné par
l'identifiant reçu, même mal formé ou en double : `node_0.id` pour `invalid_node_id`, `step.params.text` pour un
paramètre de ce nœud. Une erreur sur l'ensemble du workflow porte le nom du champ (`name`, `reactions`), et
`both_branches_empty` l'identifiant de la condition.

Deux services se partagent ces vérifications (ADR 0023) :
- l'API vérifie elle-même les familles champs et structure ;
- les connecteurs, qui détiennent le catalogue, vérifient les familles catalogue, références et condition. L'API le
  leur demande par l'opération interne `validateWorkflow`, et renvoie toutes les erreurs dans un seul `422`.

Certaines erreurs en cachent d'autres, qui apparaissent à l'enregistrement suivant. Un nœud d'un type absent du
catalogue n'a ni paramètres ni clés connus : les key paths de ses paramètres, et ceux qui le lisent, ne sont pas
vérifiés. L'opérateur et `right` d'une condition dont `left` ne désigne aucune clé visible ne le sont pas non plus,
puisqu'ils dépendent du type de cette clé.

Si les connecteurs sont injoignables, ou ne répondent pas en 5 s, l'enregistrement est refusé en `503`
(`connectors_unavailable`), comme l'activation (§6). Un workflow trop gros pour leur être envoyé (plus de 8 Mio une
fois réencodé) est refusé en `400` (`invalid_request`), sans les appeler. Un texte qui contient le caractère NUL
(`\u0000`), que PostgreSQL ne sait garder ni dans un `text` ni dans un `jsonb`, l'est aussi, avant toute autre
vérification.

Les services reliés ne sont pas vérifiés à l'enregistrement, mais à l'activation (§6) : un brouillon ne demande aucun
abonnement.

## 6. Cycle de vie

```mermaid
stateDiagram-v2
  direction LR
  [*] --> inactif : POST /api/workflows
  inactif --> actif : activate
  actif --> en_pause : une Subscription utilisée est à reconnecter
  en_pause --> actif : reconnexion
  actif --> inactif : deactivate
  en_pause --> inactif : deactivate
  inactif --> inactif : PUT, sans run en cours
  inactif --> [*] : DELETE, sans run en cours
```

| Opération | Endpoint | Effet | Refus |
| --------- | -------- | ----- | ----- |
| Créer | `POST /api/workflows` | enregistré **inactif**, réglage de la pause à `process` | `422`, `503` |
| Activer | `POST /api/workflows/{workflow_id}/activate` | vérifie que chaque service utilisé est relié, revalide contre le catalogue du moment (un type déprécié reste accepté). Seuls les éléments **postérieurs à l'activation** déclenchent le workflow (ADR 0010) | `422` (`service_not_linked`…), `503` |
| Désactiver | `POST /api/workflows/{workflow_id}/deactivate` | arrête les nouveaux runs ; les runs en cours vont jusqu'au bout. Les éléments arrivés pendant la désactivation sont ignorés | |
| Modifier | `PUT /api/workflows/{workflow_id}` | remplace toute la définition, dans une transaction | `409` : `workflow_active`, `workflow_has_running_runs`, `workflow_modified` ; `422`, `503` |
| Supprimer | `DELETE /api/workflows/{workflow_id}` | supprime le workflow et l'historique de ses runs | `409` : `workflow_active`, `workflow_has_running_runs` |
| Régler la pause | `PUT /api/workflows/{workflow_id}/pause-policy` | `process` ou `ignore` : sort des éléments arrivés pendant une pause (ADR 0010) | jamais refusé pour l'état du workflow |

- **En pause** n'est pas un état choisi par l'utilisateur : le workflow reste actif (`active`), mais `paused` vaut vrai
  tant qu'une Subscription qu'il utilise est à reconnecter (ADR 0008). Une Subscription à reconnecter compte comme
  reliée à l'activation : le workflow est activé, et part en pause.
- **Modifier impose d'arrêter** : désactiver, attendre la fin des runs `queued`, `running` ou `retrying`, modifier,
  réactiver. Sans cela, un run relirait entre deux nœuds une définition modifiée. Un run `held` ne bloque pas la
  modification (ADR 0013).
- `version` augmente à chaque modification. Le client renvoie celle qu'il a lue : si un autre onglet ou l'autre client
  a modifié le workflow entre-temps, la requête est refusée (`workflow_modified`), au lieu d'écraser son travail ou de
  donner le même `node_N` à deux nœuds.
- Le réglage de la pause échappe au `409` : le worker ne le lit jamais, seul le planificateur le lit.

## 7. Données entre nœuds à l'exécution

- Les données du trigger sont copiées dans le run à sa création (`trigger_outputs`), et les clés publiées par chaque
  réaction dans son étape (`outputs`). Un nœud lit les valeurs des nœuds visibles (§2) dans le run.
- **Substitution** : chaque key path d'un paramètre est remplacé par la valeur, au format texte de son type (§3). Le
  paramètre n'est parcouru qu'une fois : une valeur qui contient elle-même `{{ … }}`, le titre d'une issue par
  exemple, est recopiée telle quelle. Le contenu d'un service tiers reste une donnée, et rien n'est évalué.
- **Valeur manquante** : absente de la réponse du service, ou `null`. Une chaîne vide ou une liste vide est présente.

| Où manque la valeur | Résultat |
| ------------------- | -------- |
| dans un paramètre texte | remplacée par une chaîne vide ; le key path est noté dans `missing_values` de l'étape |
| dans un paramètre d'un autre type | le nœud échoue, `missing_value`, sans nouvel essai |
| dans `left` de la condition | une branche est prise selon la table du §4 ; l'étape note `left_missing` |

- **Key path hors déclaration** : avant de lire une valeur, la substitution vérifie que le nœud référencé a tourné
  dans le run, que son type déclare la clé, qu'une clé obligatoire est présente et que la valeur a le type déclaré
  (celui du paramètre, pour un key path seul). La condition fait de même pour `left`. Sinon le nœud échoue
  (`invalid_params`), sans nouvel essai : une faute de frappe ne passe pas pour une clé facultative vide (ADR 0009).
  Le worker ne fournit que les nœuds visibles (§2).
- **Résultats d'une déclaration plus ancienne** : au rejeu, une clé absente des résultats enregistrés d'un nœud
  modifié depuis, ou dont le type a publié une nouvelle clé, compte comme manquante au lieu de faire échouer le nœud
  (ADR 0009, ADR 0013).
- **Réponse non conforme** : avant de publier, le registre des nœuds compare la réponse du service à la déclaration
  (`server/internal/node`). Une clé obligatoire absente, une clé non déclarée ou une valeur du mauvais type fait
  échouer le nœud (`invalid_response`), sans nouvel essai : une panne du connecteur se voit, au lieu de produire du
  vide.

## 8. Limites acceptées

Reprises des conséquences négatives des ADR, à expliquer dans les clients et en soutenance :
- **modifier un workflow impose de l'arrêter**, et les éléments arrivés pendant l'arrêt sont ignorés (ADR 0007,
  ADR 0010) ;
- **une seule comparaison** : « label bug et dépôt X » demande deux workflows (ADR 0007) ;
- **pas d'historique des versions** : un run passé se relit avec la définition actuelle. Chaque étape garde donc le
  type de son nœud (ADR 0007) ;
- **un texte peut partir avec un trou** quand une clé facultative manque, et les dates des messages sont en UTC
  (ADR 0009) ;
- **l'enregistrement dépend des connecteurs**, qui fournissent le catalogue (ADR 0007).

## 9. État au 29/12

| Élément | État |
| ------- | ---- |
| Contrat : workflows, validation, `about.json`, runs | mergé (`contracts/openapi.yaml`, #32) |
| Registre des types de nœud et validation de leurs paramètres (ENG-EXT) | mergé (`server/internal/node`, #40) |
| Reconnaissance des key paths | mergée (`server/internal/keypath`) |
| Schéma en base et règles qu'elle garantit | écrits et testés (#30), voir [le modèle de persistance](persistence-model.md) |
| Endpoint `about.json` généré depuis le registre | écrit (`server/internal/catalogue`, #41) : construit par les connecteurs, servi par l'API sur `GET /api/about.json` |
| API des workflows et validation de la structure | écrites (`server/internal/workflows`, `server/internal/api/workflows.go`) ; validation contre le catalogue par l'opération interne `validateWorkflow` (`server/internal/connectors/workflows.go`, ADR 0023, #42) |
| Validation des key paths à l'enregistrement | écrite dans `validateWorkflow` (`server/internal/connectors/workflows.go`, #68), qui trouve les key paths d'un paramètre comme `ValidateParams` (`node.References`) |
| Substitution et valeur manquante | mergées (`Registry.Substitute`, `server/internal/node`, #171, #177) ; règles complétées dans l'ADR 0009 (#176) |
| Nœud condition : opérateurs, validation et évaluation | `ValidateCondition`, `EvaluateCondition` et `ConditionOperators` (`server/internal/node`, #44) ; `ValidateCondition` appelée par `validateWorkflow` (#42), `EvaluateCondition` par le worker (#48), `ConditionOperators` par `about.json` (#41) |
