# 0012. Schéma de `about.json` et politique de version

- **Statut :** Proposé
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
  écrit en premier, et les clients en sont générés.
- ADR 0011 (proposé) : le contrat public est `contracts/openapi.yaml`, le contrat interne des connecteurs
  `server/contracts/connectors.yaml`. Les tests du serveur tournent en CI par `go test -race ./...`.
- ADR 0007 : types `string`, `number`, `boolean`, `datetime`, `string_list` ; paramètres obligatoires ou non ; clés
  publiées typées ; opérateurs de la condition par type. À l'activation, un workflow est revalidé contre le catalogue
  du moment. ADR 0009 : une clé publiée est obligatoire ou facultative. ADR 0008 : une Subscription par service.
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
| `params[]` | `id`, `type`, `required`, `name`, `description` |
| `outputs[]` | les clés publiées : `id`, `type`, `optional`, `name` |
| `condition_operators` | pour chaque type, ses opérateurs : `id`, `operand` (attend une valeur à droite), `name` |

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
  le transmettent à l'API (ADR 0005). Aucun autre catalogue n'existe, ni dans le serveur, ni dans les clients.
- Il est validé au démarrage : chaque texte dans chaque langue, des identifiants bien formés et uniques, des types
  connus. Un type de nœud mal déclaré empêche le démarrage, au lieu d'apparaître à moitié dans les clients.
- Sa forme est décrite une seule fois, dans le contrat public `contracts/openapi.yaml` (ADR 0006). Le catalogue passe
  des connecteurs à l'API par le contrat interne `server/contracts/connectors.yaml`, sous la même forme (ADR 0011).
  Ajouter une Action ne change aucun des deux contrats.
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
- **Ruptures** : retirer une Action non dépréciée, un paramètre ou une clé ; changer un type ; ajouter un paramètre
  obligatoire ou rendre un paramètre obligatoire ; rendre une clé facultative ; changer la forme d'abonnement d'un
  service ; retirer une langue ou un opérateur.
- Une rupture nécessaire passe par un nouvel identifiant (`github.issue_opened_v2`). L'ancien est marqué
  `deprecated` : le builder ne le propose plus pour un nouveau workflow, et les workflows existants continuent de
  tourner. Il n'est retiré qu'une fois vérifié en base qu'aucun workflow ne l'utilise.
- Un instantané du document est committé dans le `testdata/` du paquet du registre (#40). Un test Go régénère le
  document depuis le registre et le compare à l'instantané. Il tourne avec les autres tests du serveur
  (`go test -race ./...`, ADR 0011), sans étape de CI à ajouter :
  - une rupture fait échouer la CI, avec le chemin et la raison ;
  - un changement compatible demande de mettre à jour l'instantané dans la même PR, et le relecteur voit le diff.

Raisons qui ont tranché :
- **ENG-EXT** : une nouvelle Action ne change ni le contrat, ni la forme du document, ni les clients.
- **Aucun texte en dur dans les clients** : les textes du catalogue arrivent avec lui, dans toutes les langues.
- **Les workflows enregistrés ne cassent pas** : identifiants stables, dépréciation avant tout retrait.
- **Une règle vérifiée par du code** : la politique de version tient dans un comparateur, pas dans la vigilance des
  relecteurs.

### Preuve

PoC du 05/12 (`spikes/about-json/POC.md`, code sur la branche `spike/about-json`). Le schéma ci-dessus est écrit en
Go, sans dépendance, avec un registre d'exemple de trois types de nœud. 6 tests vérifient :
- un document généré depuis le registre, identique octet pour octet à l'instantané ;
- 7 documents mal formés refusés ;
- 17 changements classés compatibles ou en rupture ;
- le cycle « déprécier puis retirer », sans rupture, alors qu'un retrait direct est une rupture.

Contrôle négatif : changer le type d'une clé dans le registre fait échouer la CI avec
`github.issue_opened.outputs.number, type changé de number à string`. Ajouter une clé ne demande qu'une mise à jour
de l'instantané.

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
  - une rupture du catalogue est arrêtée en CI, avant d'atteindre un workflow enregistré ;
  - le document est le même pour tous, et se met en cache.
- **Négatives :**
  - **un document plus gros** : 4,5 Ko compacts pour trois types de nœud et les opérateurs, donc de l'ordre de 15 Ko
    pour les douze éléments du socle.
  - **les traductions vivent dans le serveur** : chaque type de nœud fournit chaque langue. Ajouter une troisième
    langue touche tous les types de nœud.
  - **pas de paramètres typés dans les clients** : le builder construit ses formulaires à partir des types, et
    seules les règles du serveur (ADR 0007) détectent une erreur de paramètre.
  - **des Actions dépréciées s'accumulent** jusqu'à leur retrait, qui demande une vérification en base.
  - **une étape de plus par connecteur** : mettre à jour l'instantané, à décrire dans `HOWTOCONTRIBUTE.md` (#109).
  - **un format propre au projet** : il doit être décrit dans le README, pour l'évaluateur comme pour l'équipe.
- **Neutres :**
  - les listes dynamiques d'un paramètre (choisir un dépôt ou un salon de l'utilisateur) restent hors de cet ADR ;
  - la forme d'abonnement de Discord dépend de #26. Une nouvelle valeur serait une version mineure ;
  - le schéma entre dans `contracts/openapi.yaml` et `server/contracts/connectors.yaml` par une PR de contrat dédiée
    (ADR 0006) ;
  - l'instantané se met à jour par `go test -update` sur le paquet du registre, commande à décrire dans
    `HOWTOCONTRIBUTE.md` (#109).
