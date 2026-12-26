# 0007. Modèle de workflow et validation à l'enregistrement

- **Statut :** Accepté le 2026-12-05 (#141) ; modifié par l'ADR 0013 sur un point : un run en attente d'une reconnexion
  (`held`) ne bloque pas la modification du workflow ; complété par l'ADR 0023 : les règles qui dépendent du catalogue
  sont vérifiées par les connecteurs, à la demande de l'API
- **Date :** 2026-12-04
- **Décideurs :** Orion (proposition), à valider par Thiago (base et worker), Guillaume (builder web) et Lucas (client
  mobile, nœud condition)
- **Pourquoi un ADR :** le modèle de workflow fixe à la fois le schéma en base, le contrat de l'API, le builder, le
  worker et le catalogue. Le changer après le MVP voudrait dire migrer les workflows enregistrés et réécrire le
  builder. ENG-ADR demande un ADR sur le moteur de workflow : c'est celui-ci.

## Contexte

- Le sujet fixe le cadre (`area-project.pdf`, « Workflows » et « Data between nodes ») :
  - trois sortes de nœuds : un trigger (l'Action), des réactions (REActions), une condition facultative ;
  - chaîne linéaire, au plus une condition, non imbriquée et à deux successeurs ; les branches terminent le workflow
    et ne fusionnent pas ;
  - un workflow sans condition ou à une seule réaction reste valide, et le modèle n'encode pas 4 comme maximum ;
  - chaque type de nœud déclare les clés qu'il publie, et une référence hors déclaration est refusée ;
  - la structure est vérifiée à l'enregistrement, et la substitution n'évalue jamais de code.
- Le sujet laisse au groupe le sort d'une branche vide.
- ADR 0002 : PostgreSQL, retenu pour ses contraintes (`CHECK`, clés étrangères). Les paramètres des nœuds vont dans
  une colonne `JSONB`, validée par le serveur à partir du catalogue.
- ADR 0005 (proposé) : l'API possède les workflows, les connecteurs déclarent le catalogue, le worker exécute.
- ADR 0006 (proposé) : contrat OpenAPI écrit en premier, et modifié dans une PR dédiée.
- ENG-EXT : chaque type de nœud respecte une interface commune (validation, exécution) et s'enregistre au démarrage
  (#40).
- Workflows visés (`planning/services-actions-reactions.md`, §3) :
  - le MVP : issue GitHub, condition sur les labels, puis Discord et commentaire ;
  - la démo finale : mail, issue, Discord, événement, réponse, soit quatre réactions.
- Hors de cet ADR : valeur manquante à l'exécution (ADR 0009), schéma de `about.json` (ADR 0012), échec d'un nœud
  (ADR 0013), détection des Actions (ADR 0010).

## Options envisagées

### Stockage

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une ligne par nœud** : sorte, branche, position, paramètres en `JSONB` | la base refuse seule deux triggers, deux conditions ou une condition imbriquée (PoC) ; le planificateur trouve les workflows d'une Action en SQL simple | trois règles portent sur plusieurs lignes et restent au serveur ; l'API manipule un arbre, à convertir en lignes et inversement |
| Un document `JSONB` par workflow | même forme de l'API à la base ; les types Go rendent les formes interdites impossibles à écrire | la base ne vérifie rien dans le document, alors que l'ADR 0002 a choisi PostgreSQL pour ses contraintes ; chercher les workflows d'une Action demande des requêtes JSON |
| Un graphe : tables de nœuds et d'arêtes | le plus général ; proche d'un builder en canvas | cycles, fusions, imbrication et entrées multiples sont tous à interdire dans le code, pour une généralité que le sujet exclut |

### Branche vide après une condition

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une branche peut être vide, pas les deux** | un filtre (« seulement si le label est bug ») s'écrit sans réaction inutile | un run peut finir sans aucune réaction : l'historique doit le montrer réussi, pas en panne |
| Seule la branche « sinon » peut être vide | builder plus simple | règle asymétrique : pour l'inverse, l'utilisateur doit retourner l'opérateur |
| Aucune branche vide | la règle la plus simple | chaque filtre oblige à ajouter une réaction inutile |

### Expression de la condition

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une comparaison** : un key path, un opérateur d'une liste fermée, une valeur | couvre le MVP et la démo ; rien n'est évalué | « label bug et dépôt X » demande deux workflows |
| Plusieurs comparaisons, toutes ou au moins une | plus expressif | builder et validation plus lourds dès le MVP |
| Un langage d'expression sandboxé (CEL) | très expressif | ressemble à l'évaluation de code fourni par l'utilisateur, que le sujet interdit ; une dépendance de plus à surveiller (SEC-DEPS) |

### Nom des nœuds dans les key paths

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Identifiant stable** : `node_N` attribué à la création, jamais renuméroté ni réutilisé | une référence survit au déplacement d'un nœud ; une étape de l'historique désigne toujours le même nœud | après des modifications, `node_5` peut précéder `node_3` |
| Position recalculée | les numéros suivent toujours l'ordre | le builder réécrit toutes les références à chaque déplacement ; un même nom change de nœud d'une version à l'autre |
| Nom choisi par l'utilisateur (`{{ issue.url }}`) | lisible | un champ de plus, à garder unique ; renommer réécrit les références |

### Autres choix

| Question | Retenu | Écarté, et pourquoi |
| -------- | ------ | ------------------- |
| Clés publiées | **typées, à un seul niveau** : texte, nombre, booléen, date, liste de textes | non typées : `labels` deviendrait « bug, docs », et « contient bug » serait vrai pour le label « debug » ; imbriquées (`trigger.author.login`) : un schéma en arbre par type, sans besoin dans nos workflows |
| Modifier un workflow | **seulement désactivé et sans run en cours** | instantané de la définition dans chaque run : une copie par run ; versions numérotées : versions qui s'accumulent et filtre de version dans chaque requête |
| Services reliés (Subscription) | **vérifiés à l'activation** | à l'enregistrement : il faudrait relier chaque service avant même un brouillon, et une révocation ultérieure casserait quand même la garantie |
| Erreurs de validation | **toutes à la fois, avec un code et un chemin** | la première seulement : l'utilisateur corrigerait une erreur à la fois |

## Décision

> Un workflow est une **chaîne principale**, le trigger puis des réactions, qui peut finir par **une condition** suivie
> de deux branches de réactions, dont une peut être vide. Chaque nœud est **une ligne** en base, désignée par un
> **identifiant stable**. Les clés publiées sont **typées**, et la condition est **une comparaison** fermée. Tout est
> vérifié à l'enregistrement, sauf les services reliés, vérifiés à l'activation. Un workflow ne se modifie que
> **désactivé et sans run en cours**.

### Structure

Le workflow du MVP, tel qu'il est stocké :

| `node_id` | `kind` | `branch` | `position` | `type` | `params` |
| --------- | ------ | -------- | ---------- | ------ | -------- |
| `trigger` | trigger | main | 0 | `github.issue_opened` | `{"repo": "equipe/area"}` |
| `node_1` | condition | main | 1 | | `{"left": "{{ trigger.labels }}", "operator": "contains", "right": "bug"}` |
| `node_2` | reaction | then | 0 | `discord.send_message` | `{"channel": …, "text": "{{ trigger.title }} : {{ trigger.url }}"}` |
| `node_3` | reaction | then | 1 | `github.comment_issue` | `{"repo": …, "number": "{{ trigger.number }}", "text": …}` |
| `node_4` | reaction | else | 0 | `github.comment_issue` | `{"repo": …, "number": "{{ trigger.number }}", "text": …}` |

La base garantit seule (schéma : `spikes/workflow-model/schema.sql`, sur la branche `spike/workflow-model`) :
- un seul trigger, nommé `trigger`, en tête de la chaîne principale ;
- au plus une condition par workflow, jamais dans une branche ;
- des branches qui ne contiennent que des réactions ;
- un type du catalogue pour le trigger et chaque réaction, aucun pour la condition ;
- deux nœuds qui ne partagent ni une place ni un identifiant ;
- la suppression des nœuds avec leur workflow.

Le serveur vérifie le reste, avec un test par règle :
- la condition est le dernier nœud de la chaîne principale ;
- des branches n'existent que s'il y a une condition, et une seule des deux peut être vide ;
- le workflow compte au moins une réaction ;
- les positions se suivent à partir de 0 : l'enregistrement remplace tous les nœuds du workflow dans une seule
  transaction.

Aucun nombre maximal de réactions n'apparaît dans le modèle.

### Identifiants et key paths

- Le trigger s'appelle `trigger`. Les autres nœuds, condition comprise, s'appellent `node_N`. N vient d'un compteur
  du workflow (`next_node_seq`) qui ne redescend jamais. Le builder numérote les nouveaux nœuds à partir de ce
  compteur, et le serveur refuse un nouveau nœud numéroté en dessous : un identifiant supprimé n'est jamais réutilisé.
- Syntaxe : `{{ trigger.cle }}` ou `{{ node_N.cle }}`, un seul niveau, espaces facultatifs. Le reste du texte est
  recopié tel quel : ni filtre, ni logique, rien n'est évalué.
- Un nœud peut référencer le trigger et les réactions placées avant lui sur son chemin : la chaîne principale puis,
  dans une branche, les nœuds précédents de sa branche. Jamais l'autre branche, ni lui-même, ni un nœud suivant. La
  condition ne publie rien.
- Dans l'exemple, `node_3` peut lire `trigger` et `node_2`, et `node_4` ne peut lire que `trigger`.

### Clés publiées et paramètres

- Chaque Action et REAction déclare dans le catalogue ses paramètres (nom, type, obligatoire ou non) et ses clés
  publiées (nom, type). Types : `string`, `number`, `boolean`, `datetime` (RFC 3339), `string_list`.
- Un paramètre texte accepte du texte mêlé de key paths de tout type. Un paramètre d'un autre type accepte une valeur
  de ce type, ou un key path seul du même type : `"number": "{{ trigger.number }}"` est valide,
  `"number": "{{ trigger.title }}"` ne l'est pas.
- Les paramètres du trigger sont enregistrés sous une forme canonique : les paramètres facultatifs absents, vides
  (`""`, `[]`) ou `null` sont retirés, et le serveur n'ajoute aucune valeur par défaut. Un paramètre facultatif vide
  vaut donc absent. Deux workflows qui surveillent la même chose retrouvent ainsi la même surveillance par simple
  égalité (ADR 0010).
- La conversion d'une valeur non textuelle en texte et le cas d'une valeur manquante relèvent de l'ADR 0009. Le format
  de ces déclarations dans `about.json` relève de l'ADR 0012.

### Condition

Forme : `{"left": "{{ trigger.labels }}", "operator": "contains", "right": "bug"}`. `left` est un key path seul.
`right` est une valeur littérale du type de `left`, absente pour les opérateurs qui n'en prennent pas.

| Type de `left` | Opérateurs |
| -------------- | ---------- |
| `string` | `equals`, `not_equals`, `contains`, `not_contains`, `is_empty`, `is_not_empty` |
| `string_list` | `contains`, `not_contains`, `is_empty`, `is_not_empty` |
| `number`, `datetime` | `equals`, `not_equals`, `greater_than`, `less_than` |
| `boolean` | `is_true`, `is_false` |

- Les comparaisons de texte respectent la casse. Sur une liste, `contains` cherche un élément égal, pas un morceau de
  texte.
- Ajouter un opérateur ne change pas le modèle. Passer à plusieurs comparaisons ajouterait une forme de `params`, sans
  migrer les conditions existantes.

### Validation à l'enregistrement

L'API vérifie quatre familles de règles et renvoie toutes les erreurs trouvées :
1. **structure** : les règles ci-dessus ;
2. **catalogue** : le trigger est une Action, chaque réaction une REAction, et leurs paramètres sont complets, connus
   et du bon type (validation propre à chaque type de nœud, interface d'ENG-EXT, #40). Un type déprécié est refusé
   (`deprecated_node_type`), sauf si la version enregistrée du workflow l'utilisait déjà (ADR 0012) ;
3. **références** : chaque key path désigne un nœud visible et une clé qu'il déclare, d'un type accepté à cet endroit ;
4. **condition** : opérateur permis pour le type de `left`, et `right` lisible dans ce type.

Un refus répond `422` avec la liste des erreurs. Chacune porte un code stable, que les clients traduisent, et le
chemin de l'endroit fautif :

```json
{"errors": [
  {"code": "unknown_key", "path": "node_2.params.text", "args": {"ref": "trigger.titel"}},
  {"code": "operator_type_mismatch", "path": "node_1.params.operator", "args": {"type": "string_list"}}
]}
```

### Activation et modification

- Activer un workflow vérifie que l'utilisateur a relié chaque service utilisé, puis revalide le workflow contre le
  catalogue du moment. Un refus utilise le même format d'erreur (`service_not_linked`, chemin du nœud). Un type
  déprécié y reste accepté : un workflow désactivé pour être modifié doit pouvoir être réactivé (ADR 0012).
- Désactiver arrête les nouveaux runs. Les runs en cours vont jusqu'au bout.
- Modifier un workflow est refusé (`409`) tant qu'il est actif ou qu'un de ses runs est en cours : `queued`, `running`
  ou `retrying` (ADR 0013). Sans la seconde condition, un run lancé juste avant la désactivation, ou en attente d'un
  nouvel essai, relirait entre deux nœuds une définition modifiée.
- Un run en attente d'une reconnexion (`held`) ne bloque pas la modification : sinon, un jeton jamais reconnecté
  bloquerait le workflow pendant toute la fenêtre de rétention. Sa reprise suit les règles du rejeu (ADR 0013) : il
  est ignoré si le workflow est désactivé à la reconnexion, et part en dead letter si le nœud en échec a été supprimé
  ou n'est plus dans la branche que le run avait prise.
- Une seule exception : le réglage qui décide du sort des éléments arrivés pendant une pause (ADR 0010) se modifie à
  tout moment, par un endpoint dédié, même si le workflow est actif ou en pause, ou si un run est en cours. Le worker
  ne lit jamais ce réglage : seul le planificateur le lit, et le changer ne modifie pas la définition qu'un run relit.

Raisons qui ont tranché :
- **Intégrité** : la base refuse seule les formes que le sujet interdit (PoC ci-dessous), comme l'ADR 0002
  l'attend de PostgreSQL.
- **Erreurs à l'enregistrement plutôt qu'à l'exécution** : les clés typées et la liste fermée d'opérateurs refusent un
  workflow faux avant qu'un hook ne le lance sans personne devant l'écran.
- **Rien n'est évalué** : ni la substitution ni la condition n'interprètent un texte de l'utilisateur.
- **Un filtre sans réaction inutile** : c'est l'usage le plus courant d'une condition.

### Preuve

PoC du 04/12 (`spikes/workflow-model/POC.md`, code sur la branche `spike/workflow-model`) : le schéma ci-dessus,
sur PostgreSQL 17.11. Les quatre workflows
valides (MVP, démo à quatre réactions, filtre, AREA) sont acceptés. Les dix formes interdites testées sont refusées par
la base, chacune avec la contrainte qui la refuse. Les trois règles annoncées comme celles du serveur sont bien
acceptées par la base. Le PoC ne teste pas le code du serveur : validation des key paths, des types et des paramètres.

Options écartées, pour ce projet :
- **Document `JSONB`** : l'option la plus rapide à écrire, puisque l'API et la base auraient la même forme, mais elle
  perd les contraintes qui ont fait choisir PostgreSQL.
- **Graphe** : il conviendrait à un builder en canvas avec des branches qui se rejoignent. Le sujet les interdit, et
  chaque interdiction deviendrait du code.
- **Aucune branche vide** : un modèle plus simple, que l'utilisateur paierait à chaque filtre.
- **Langage d'expression** : il conviendrait à des conditions riches, mais le défendre comme « pas de l'évaluation de
  code » serait fragile.
- **Position recalculée** et **nom choisi** : chaque déplacement ou renommage réécrirait des références.
- **Instantané ou versions** : ils permettraient de modifier un workflow actif, au prix d'une copie par run ou d'un
  numéro de version dans chaque requête. Nous préférons interdire la modification tant que le workflow tourne.

## Conséquences

- **Positives :**
  - une donnée incohérente est refusée par la base même si le serveur a un bug : deux triggers, deux conditions, une
    condition imbriquée ;
  - le builder peut ne proposer que les clés visibles et les opérateurs compatibles, puisqu'ils sont déclarés et
    typés ;
  - une étape de run désigne toujours le même nœud, grâce aux identifiants stables ;
  - le planificateur trouve les workflows actifs d'une Action par une requête simple sur `kind` et `type` ;
  - aucun nombre maximal de réactions dans le modèle.
- **Négatives :**
  - **modifier un workflow impose de l'arrêter** : désactiver, attendre la fin des runs en cours (nouveaux essais
    compris), modifier, réactiver. Les éléments arrivés entre-temps sont ignorés, puisque le seuil d'un workflow est
    sa date d'activation (ADR 0010). Seul le réglage de la pause échappe à cette règle. Le builder doit expliquer ce
    refus.
  - **historique sans version** : un run passé se relit avec la définition actuelle. Chaque étape de run enregistre
    donc elle-même le type du nœud et son résultat. Rejouer un run en dead letter (ENG-RETRY) après une modification
    utilise la nouvelle définition, à partir du premier nœud non réussi : un run peut ainsi mêler deux versions du
    workflow, et son historique doit le montrer (ADR 0013).
  - **trois règles hors de la base** : condition en dernier, pas de branche sans condition, positions continues. Elles
    reposent sur le code du serveur et ses tests.
  - **deux représentations** : un arbre dans l'API, des lignes en base. La conversion s'écrit et se teste dans les deux
    sens.
  - **une seule comparaison** : « label bug et dépôt X » demande deux workflows, jusqu'à une révision de cet ADR.
  - **l'enregistrement dépend des connecteurs**, qui fournissent le catalogue (ADR 0005). S'ils sont arrêtés, l'API ne
    peut pas valider et refuse l'enregistrement (`503`).
  - **un type par clé à déclarer** pour chaque nouvelle Action ou REAction, à décrire dans `HOWTOCONTRIBUTE.md` (#109).
- **Neutres :**
  - conversion en texte et valeur manquante : ADR 0009 ;
  - format des déclarations et version de `about.json` : ADR 0012 ;
  - état d'un run après l'échec d'un nœud, nouvel essai et rejeu : ADR 0013 ;
  - réponses `422` et `409` à ajouter au contrat OpenAPI, dans une PR dédiée (ADR 0006) ;
  - la migration reprend le schéma du PoC ; les types d'identifiants et les colonnes hors du modèle restent à fixer.
