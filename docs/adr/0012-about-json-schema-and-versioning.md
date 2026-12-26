# 0012. Schéma de `about.json` et politique de version

- **Statut :** Accepté le 2026-12-07 (#147) ; forme d'abonnement de Discord tranchée par l'ADR 0019 (`oauth2`)
- **Date :** 2026-12-05
- **Décideurs :** Orion (proposition), à valider par Guillaume (builder web), Lucas (client mobile) et Thiago
  (connecteurs)
- **Pourquoi un ADR :** `about.json` est la seule source du catalogue pour les deux clients. Sa forme fixe ce que le
  builder sait afficher, et sa politique de version décide si un workflow enregistré survit à l'évolution d'un
  connecteur. Changer de forme après le MVP voudrait dire réécrire le builder et l'écran des services du mobile.

## Contexte

- Le sujet (`area-project.pdf`, « Service discovery ») : pendant que la stack tourne, le serveur expose une
  description lisible par machine des Services, Actions et REActions. Les clients y trouvent identifiants,
  descriptions et paramètres sans catalogue codé en dur. Le schéma est au choix du groupe, mais doit être documenté,
  versionnable et cohérent avec ce que les clients proposent.
- ENG-EXT : une nouvelle Action ou REAction apparaît dans `about.json` sans second catalogue codé en dur, ni
  changement de la forme du document. Les types de nœud s'enregistrent au démarrage (#40).
- ADR 0005 : les connecteurs déclarent le catalogue, et l'API sert les clients. ADR 0006 : le contrat OpenAPI est
  écrit en premier, et les clients en sont générés. Ses objets de réponse sont fermés (`additionalProperties: false`),
  sauf les données réellement libres.
- ADR 0011 (proposé) : le contrat public est `contracts/openapi.yaml`, le contrat interne des connecteurs
  `server/contracts/connectors.yaml`. Les tests du serveur tournent en CI par `go test -race ./...`.
- ADR 0007 : types `string`, `number`, `boolean`, `datetime`, `string_list` ; paramètres obligatoires ou non ; clés
  publiées typées ; opérateurs de la condition par type. À l'activation, un workflow est revalidé contre le catalogue
  du moment. ADR 0008 : une Subscription par service.
- ADR 0009 : une clé publiée est obligatoire ou facultative, et chaque opérateur a un résultat fixé sur une valeur
  manquante, que le builder doit signaler. ADR 0010 : les paramètres du trigger sont enregistrés sous une forme
  canonique, sans valeur par défaut, et deux workflows qui surveillent la même chose partagent une surveillance.
- Les deux clients affichent au moins deux langues, sans aucun texte d'interface en dur.

## Options envisagées

### Forme du document

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Document générique : les Actions y sont des données** | une nouvelle Action ne change ni le contrat ni les clients ; le builder construit ses formulaires à partir des types | les clients ne connaissent pas les paramètres à la compilation : leur validation reste au serveur |
| Un schéma OpenAPI par Action | paramètres typés dans les clients générés | chaque nouvelle Action change le contrat et oblige à régénérer les clients, ce qu'ENG-EXT exclut |

### Textes affichés

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Toutes les langues dans le document** | ajouter une Action ne touche aucun client | un document plus gros ; chaque type de nœud fournit chaque langue |
| Une langue, choisie par `Accept-Language` | un document plus petit | le serveur doit connaître la langue du client, et le client doit recharger le catalogue quand elle change |
| Clés de traduction, textes dans les clients | des fichiers de traduction au même endroit que le reste de l'interface | ajouter une Action oblige à modifier les deux clients |

### Version du format

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Champ `schema_version`, majeure et mineure, une seule URL** | un seul format servi ; les ajouts ne cassent aucun client | un vieil APK face à une nouvelle majeure doit demander sa mise à jour |
| Version dans l'URL (`/v1/about.json`) | un vieil APK continue de marcher pendant une transition | deux formats à servir et à tester |
| Pas de version explicite | rien à gérer | le format n'est pas versionnable, et rien n'est prévu le jour où il faut casser |

### Évolution du contenu

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Identifiants stables, dépréciation, contrôle en CI** | un workflow enregistré ne casse jamais par surprise | des Actions dépréciées restent en place jusqu'à leur retrait |
| Version par Action (`github.issue_opened` en version 2) | plusieurs versions d'une Action vivent ensemble | les connecteurs font tourner chaque version, et chaque workflow garde la sienne |
| Retrait libre | le plus simple | les workflows concernés sont refusés à l'activation, et l'utilisateur doit les reconstruire |

### Autres choix

| Question | Retenu | Écarté, et pourquoi |
| -------- | ------ | ------------------- |
| Opérateurs de la condition | **dans `about.json`**, avec leurs textes | dans le contrat : chaque opérateur ajouté demanderait une PR de contrat et la régénération des deux clients |
| Document public ou par utilisateur | **public, identique pour tous** | par utilisateur : une session obligatoire et aucun cache partagé ; l'état des Subscriptions a déjà son propre endpoint |

## Décision

> `GET /about.json` renvoie un **document générique et public**. Les Services, Actions et REActions y sont des données,
> avec leurs paramètres, leurs clés publiées et leurs textes **dans toutes les langues**. Le document publie aussi les
> opérateurs de la condition. Son format porte un **`schema_version`** de la forme majeure.mineure. Son contenu n'évolue
> que par **ajouts** : une rupture passe par un **nouvel identifiant** et la **dépréciation** de l'ancien, et un test de
> CI refuse toute rupture non déclarée.

### Forme, version 1.0

| Champ | Contenu |
| ----- | ------- |
| `schema_version` | version du format : `"1.0"` |
| `languages` | les langues de tous les textes, au moins deux : `["fr", "en"]` |
| `services[]` | `id`, `name`, `description`, `subscription` (`oauth2` ou `none`), `actions[]`, `reactions[]` |
| `actions[]`, `reactions[]` | `id` de la forme `service.nom`, `name`, `description`, `deprecated`, `params[]`, `outputs[]` |
| `params[]` | `id`, `type`, `required`, `name`, `description`, sans valeur par défaut |
| `outputs[]` | les clés publiées : `id`, `type`, `optional`, `name` |
| `condition_operators` | pour chaque type, ses opérateurs : `id`, `operand` (attend une valeur à droite), `name`, `description` |

Chaque texte est un objet qui associe une langue à sa traduction. Extrait, sans les champs `description` :

```json
{
  "schema_version": "1.0",
  "languages": ["fr", "en"],
  "services": [{
    "id": "github",
    "name": {"en": "GitHub", "fr": "GitHub"},
    "subscription": "oauth2",
    "actions": [{
      "id": "github.issue_opened",
      "name": {"en": "New issue", "fr": "Nouvelle issue"},
      "deprecated": false,
      "params": [{"id": "repo", "type": "string", "required": true, "name": {"en": "Repository", "fr": "Dépôt"}}],
      "outputs": [
        {"id": "title", "type": "string", "optional": false, "name": {"en": "Title", "fr": "Titre"}},
        {"id": "body", "type": "string", "optional": true, "name": {"en": "Body", "fr": "Description"}}
      ]
    }]
  }],
  "condition_operators": {
    "string_list": [{"id": "contains", "operand": true, "name": {"en": "contains", "fr": "contient"}}]
  }
}
```

Le document complet de l'exemple est `spikes/about-json/testdata/about.example.json`, sur la branche
`spike/about-json`.

- Le document est généré au démarrage depuis le registre des types de nœud (ENG-EXT, #40), dans les connecteurs, qui
  le transmettent à l'API (ADR 0005). L'API le leur redemande à chaque requête, sans le garder : il reste celui contre
  lequel les connecteurs valident les workflows, même s'ils redémarrent seuls avec un autre registre. S'ils ne
  répondent pas, `GET /about.json` répond `503` (`connectors_unavailable`). Aucun autre catalogue n'existe, ni dans le
  serveur, ni dans les clients.
- Il est validé au démarrage : chaque texte dans chaque langue, des identifiants bien formés et uniques, des types
  connus. Un type de nœud mal déclaré empêche le démarrage, au lieu d'apparaître à moitié dans les clients.
- Un paramètre n'a pas de valeur par défaut. Un paramètre facultatif absent ou vide vaut absent, et le serveur n'en
  ajoute aucune (ADR 0007). Le builder ne pré-remplit donc rien. Une valeur par défaut ajoutée plus tard changerait la
  forme canonique des paramètres, et séparerait des workflows qui partagent aujourd'hui une surveillance (ADR 0010).
- La description d'un opérateur dit aussi son résultat sur une valeur manquante (ADR 0009), par exemple que « est
  vrai » et « est faux » sont faux tous les deux. Le builder l'affiche sans rien coder en dur.
- Sa forme est décrite une seule fois, dans le contrat public `contracts/openapi.yaml` (ADR 0006). Le catalogue passe
  des connecteurs à l'API par le contrat interne `server/contracts/connectors.yaml`, sous la même forme (ADR 0011).
  Ajouter une Action ne change aucun des deux contrats. Les textes et `condition_operators` y sont des dictionnaires,
  dont les clés (langues, types) ne sont pas fixées par le contrat. Ils relèvent de l'exception de l'ADR 0006 aux
  objets fermés, comme les paramètres d'un nœud, et la règle Redocly de l'ADR 0011 doit les accepter. Les autres
  objets du document restent fermés.
- Il se lit sans session. L'état des Subscriptions de l'utilisateur vient de leur propre endpoint.

### Version du format

- **Mineure** : un champ ajouté, ou une nouvelle valeur d'énumération (un type, une forme d'abonnement). Les clients
  ignorent les champs qu'ils ne connaissent pas. Ils traitent une valeur inconnue comme non prise en charge : ils
  n'affichent pas l'élément concerné, sans erreur.
- **Majeure** : un champ retiré, renommé, ou dont le sens ou le type change.
- Chaque client connaît la majeure qu'il sait lire. Face à une majeure inconnue, le mobile demande sa mise à jour. Le
  web, déployé avec le serveur, est toujours à jour.
- Le contenu du catalogue n'est pas le format : ajouter une Action ne change pas `schema_version`.

### Évolution du contenu

- Un identifiant (`github.issue_opened`, et de même chaque paramètre et chaque clé dans son nœud) ne change jamais de
  sens, et n'est jamais renommé ni réutilisé.
- **Changements compatibles** : ajouter un service, une Action, une REAction, un paramètre facultatif, une clé publiée,
  un opérateur ou une langue ; rendre un paramètre facultatif ou une clé obligatoire ; modifier un texte ; déprécier.
  Ajouter un paramètre facultatif ne sépare pas non plus les surveillances existantes, puisqu'un paramètre absent ne
  figure pas dans leur forme canonique (ADR 0010).
- **Ruptures** : retirer une Action non dépréciée, un paramètre ou une clé ; changer un type ; ajouter un paramètre
  obligatoire ou rendre un paramètre obligatoire ; rendre une clé facultative ; changer la forme d'abonnement d'un
  service ; retirer une langue ou un opérateur, ou changer ce qu'attend un opérateur (`operand`).
- Une rupture nécessaire passe par un nouvel identifiant (`github.issue_opened_v2`). L'ancien est marqué
  `deprecated`, et les workflows qui l'utilisent continuent de tourner :
  - à l'enregistrement, le serveur refuse un type déprécié que la version enregistrée du workflow n'utilisait pas
    déjà : `422`, code `deprecated_node_type`, chemin du nœud (ADR 0007). Un nouveau workflow ne peut donc pas
    l'utiliser, même sans passer par le builder, qui ne le propose plus ;
  - un workflow qui l'utilisait déjà s'enregistre et s'active comme avant. La revalidation à l'activation n'applique
    pas cette règle : sinon, un workflow désactivé pour être modifié ne pourrait plus être réactivé.
- Une Action ou une REAction dépréciée n'est retirée qu'une fois vérifié en base qu'aucun workflow ne l'utilise, et
  dans une PR distincte de sa dépréciation : le contrôle ci-dessous compare à l'instantané de `main`, qui doit déjà la
  marquer dépréciée.
- Un instantané du document est committé dans `server/internal/connectors/testdata/about.json`, à côté de la liste
  des services du registre (#41). Un test Go régénère le document depuis le registre et le compare à une référence. Il
  tourne avec les autres tests du serveur (`go test -race ./...`, ADR 0011) :
  - sur une PR, la référence est l'instantané de la branche cible. La CI le lit dans `main` et le passe au test par
    la variable `ABOUT_BASELINE`. Mettre à jour l'instantané dans la PR ne change donc pas la référence : une
    rupture fait échouer la CI, avec le chemin et la raison ;
  - en local, sans cette variable, la référence est l'instantané committé ;
  - `go test -update` ne réécrit l'instantané que pour un changement compatible. Face à une rupture, il refuse
    d'écrire et liste les ruptures ;
  - un changement compatible demande de mettre à jour l'instantané dans la même PR, et le relecteur voit le diff.

Raisons qui ont tranché :
- **ENG-EXT** : une nouvelle Action ne change ni le contrat, ni la forme du document, ni les clients.
- **Aucun texte en dur dans les clients** : les textes du catalogue arrivent avec lui, dans toutes les langues.
- **Les workflows enregistrés ne cassent pas** : identifiants stables, dépréciation avant tout retrait.
- **Une règle vérifiée par du code** : la politique de version tient dans un comparateur, pas dans la vigilance des
  relecteurs.

### Preuve

PoC du 05/12, complété le 07/12 après la revue de #147 (`spikes/about-json/POC.md`, code sur la branche
`spike/about-json`). Le schéma ci-dessus est écrit en Go, sans dépendance, avec un registre d'exemple de trois types
de nœud. 10 tests vérifient :
- un document généré depuis le registre, identique octet pour octet à l'instantané ;
- 8 documents mal formés refusés ;
- 17 changements classés compatibles ou en rupture ;
- le cycle « déprécier puis retirer », sans rupture, alors qu'un retrait direct est une rupture ;
- `-update` refuse d'écrire une rupture et laisse l'instantané intact, mais écrit un ajout ;
- une PR qui change le type d'une clé et met l'instantané à jour passe si la référence est son propre instantané, et
  échoue si c'est celui de `main` ;
- un type déprécié est refusé dans un nouveau workflow, ou dans un workflow existant qui ne l'utilisait pas, et
  accepté dans un workflow qui l'utilisait déjà.

Contrôle négatif, sur une copie dont le registre change le type de la clé `number` :
- `go test -update` refuse d'écrire, avec `github.issue_opened.outputs.number, type changé de number à string`, et
  l'instantané reste intact ;
- si l'instantané est remplacé à la main, les tests passent en local ;
- avec l'instantané d'origine comme référence (`ABOUT_BASELINE`), comme le fera la CI, le test échoue avec le même
  chemin et la même raison.

Ajouter une clé ne demande qu'une mise à jour de l'instantané.

Options écartées, pour ce projet :
- **Un schéma OpenAPI par Action** : des paramètres typés dans les clients, mais chaque connecteur changerait le
  contrat, ce qu'ENG-EXT exclut.
- **`Accept-Language`** : un document plus léger, mais le catalogue dépendrait de la langue de la requête et devrait
  être rechargé à chaque changement de langue.
- **Textes dans les clients** : ajouter une Action toucherait le serveur et les deux clients.
- **Version dans l'URL** : elle protégerait un vieil APK pendant une transition, au prix de deux formats servis.
- **Version par Action** : plus souple, mais chaque connecteur ferait tourner plusieurs versions de ses Actions.
- **Retrait libre** : les utilisateurs perdraient des workflows sans rien avoir changé.

## Conséquences

- **Positives :**
  - le critère d'ENG-EXT sur `about.json` est tenu par construction : la forme du document ne dépend d'aucune Action ;
  - le builder et le mobile n'ont aucun catalogue, aucun texte de catalogue et aucun opérateur en dur ;
  - une rupture du catalogue est arrêtée en CI, avant d'atteindre un workflow enregistré, même si l'instantané a été
    mis à jour dans la PR ;
  - un type déprécié est refusé par le serveur, pas seulement retiré du builder ;
  - le document est le même pour tous, et se met en cache.
- **Négatives :**
  - **un document plus gros** : 7,8 Ko compacts pour trois types de nœud et les opérateurs, dont 5 Ko pour les
    opérateurs et leurs descriptions, donc de l'ordre de 16 Ko pour les douze éléments du socle.
  - **les traductions vivent dans le serveur** : chaque type de nœud fournit chaque langue. Ajouter une troisième
    langue touche tous les types de nœud.
  - **pas de paramètres typés dans les clients** : le builder construit ses formulaires à partir des types, et
    seules les règles du serveur (ADR 0007) détectent une erreur de paramètre.
  - **des Actions dépréciées s'accumulent** jusqu'à leur retrait, qui demande une vérification en base.
  - **une étape de plus par connecteur** : mettre à jour l'instantané, à décrire dans `HOWTOCONTRIBUTE.md` (#109).
  - **une étape de CI** : sur une PR, la CI doit lire l'instantané de la branche cible et le passer au test. Sans
    elle, la référence retombe sur l'instantané de la PR, et une rupture committée avec son instantané passe. Le
    refus de `-update` n'est qu'un garde-fou local. Cette étape est à prévoir dans la CI, pas encore décidée.
  - **déprécier puis retirer prend deux PR** : la dépréciation doit être dans `main` avant le retrait.
  - **un format propre au projet** : il doit être décrit dans le README, pour l'évaluateur comme pour l'équipe.
- **Neutres :**
  - les listes dynamiques d'un paramètre (choisir un dépôt ou un salon de l'utilisateur) restent hors de cet ADR ;
  - la forme d'abonnement de Discord dépend de #26. Une nouvelle valeur serait une version mineure. L'ADR 0019 garde
    `oauth2` : aucune nouvelle valeur ;
  - le schéma entre dans `contracts/openapi.yaml` et `server/contracts/connectors.yaml` par une PR de contrat dédiée
    (ADR 0006) ;
  - l'instantané se met à jour par `go test ./internal/connectors -run TestAboutMatchesTheSnapshot -update`, depuis
    `server/`, qui refuse une rupture. Commande à décrire dans `HOWTOCONTRIBUTE.md` (#109).
