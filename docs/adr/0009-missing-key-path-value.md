# 0009. Valeur manquante à l'exécution d'un key path

- **Statut :** Accepté le 2026-12-07 (#143) ; précisé par l'ADR 0012 (format du champ `optional` dans `about.json`) et par l'ADR 0013
  (état du run après l'échec d'un nœud)
- **Date :** 2026-12-05 ; complété le 2026-12-09 : key path hors déclaration à l'exécution (#171, #177)
- **Décideurs :** Orion (proposition), à valider par Thiago (worker et connecteurs), Lucas (nœud condition) et
  Guillaume (builder)
- **Pourquoi un ADR :** le sujet exige un traitement déterministe et documenté des valeurs manquantes. La règle touche
  le catalogue, les connecteurs, la substitution, le nœud condition et l'historique des runs. La changer après le MVP
  changerait ce que font des workflows déjà actifs, sans que leurs utilisateurs aient rien modifié.

## Contexte

- Le sujet (`area-project.pdf`, « Data between nodes ») : une valeur manquante à l'exécution est traitée de façon
  déterministe, selon le modèle documenté du groupe. La substitution remplace des données et n'évalue jamais de code.
- ADR 0007 : les key paths sont vérifiés à l'enregistrement. Les clés publiées sont typées (`string`, `number`,
  `boolean`, `datetime`, `string_list`). Un paramètre texte accepte du texte mêlé de key paths. Un paramètre d'un autre
  type n'accepte qu'un key path seul. Le nœud condition compare un key path à une valeur. L'ADR 0007 renvoie ici deux
  questions : la valeur manquante, et le texte d'une valeur qui n'en est pas.
- Une référence valide à l'enregistrement peut quand même manquer à l'exécution : un service tiers ne renvoie pas
  toujours tout. Une issue GitHub peut n'avoir aucun corps, et un événement Calendar aucun lieu.
- Dans tout cet ADR, « manquante » veut dire absente de la réponse du service, ou `null`. Une chaîne vide ou une liste
  vide est une valeur présente.
- L'état d'un run après l'échec d'un nœud relève de l'ADR 0013.

## Options envisagées

### Clés qui peuvent manquer

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Chaque clé se déclare obligatoire ou facultative** | seule une clé facultative peut manquer ; une réponse incomplète du service se voit, au lieu de produire du vide | une information de plus par clé, à tenir juste |
| Toutes facultatives | aucune déclaration de plus | un connecteur cassé produit des messages vides sans que personne ne le voie |
| Toutes obligatoires | le plus strict | une issue sans corps ferait échouer le trigger, et le workflow ne partirait jamais pour elle |

### Valeur manquante dans un paramètre

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Vide dans un texte, échec dans un autre type** | un message part même si une partie manque ; un nombre, une date ou un booléen n'est jamais inventé | un texte peut partir avec un trou |
| Échec dans tous les cas | strict et visible | citer le corps vide d'une issue fait échouer le workflow |
| Valeur de secours saisie dans le builder | l'utilisateur choisit le texte de remplacement | un champ de plus par référence, dans le builder et dans le contrat |

### Valeur manquante dans la condition

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Comme le vide de son type** | chaque opérateur garde son sens : « ne contient pas bug » est vrai pour une liste manquante | une table à connaître ; un booléen manquant n'est ni vrai ni faux |
| Toujours la branche « sinon » | une règle d'une ligne | « ne contient pas bug » part en « sinon » quand la liste manque |
| Le nœud condition échoue | strict | un filtre sur une clé facultative devient fragile |

### Texte d'une valeur qui n'est pas du texte

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Formats fixes** | le même texte pour tous les utilisateurs, testable par une table | des dates en UTC, peu lisibles dans un message |
| Fuseau de l'utilisateur, en RFC 3339 | l'heure locale de l'utilisateur | un fuseau horaire à enregistrer dans chaque compte |
| Langue et fuseau de l'utilisateur | des dates et des nombres lisibles (« 5 déc. 2026, 15:00 », « 3,5 ») | le serveur formate selon la langue, et un même workflow écrit un texte différent selon l'utilisateur |

### Key path hors déclaration à l'exécution

Ajouté le 2026-12-09. La validation à l'enregistrement refuse un key path qui ne désigne pas une clé déclarée d'un
nœud visible (ADR 0007), mais elle n'arrive qu'avec #68. D'ici là, et en cas de défaut, une telle référence peut
atteindre l'exécution, par exemple `{{ trigger.titel }}`.

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Échec définitif du nœud (`invalid_params`)** | seule une clé facultative peut manquer, même sans la validation à l'enregistrement ; une faute de frappe se voit | la substitution doit connaître le type de chaque nœud déjà exécuté |
| Comme une valeur manquante | aucune information de plus à fournir | `{{ trigger.titel }}` passe pour une clé facultative vide : un texte troué, ou un `missing_value` trompeur |

## Décision

> Chaque clé publiée se déclare **obligatoire ou facultative**, et seule une clé facultative peut manquer. Dans un
> paramètre texte, une valeur manquante devient **une chaîne vide**, et le run l'enregistre. Dans un paramètre d'un
> autre type, **le nœud échoue** (`missing_value`). Dans une condition, la valeur manquante se comporte **comme le vide
> de son type**. Une valeur qui n'est pas du texte s'écrit dans un **format fixe**. Un key path qui ne désigne pas
> une clé déclarée fait **échouer le nœud** (`invalid_params`).

### Clés obligatoires et facultatives

- La déclaration d'une clé publiée gagne un champ `optional`. Son format dans `about.json` est fixé par l'ADR 0012.
- Avant de publier, les connecteurs contrôlent la réponse du service. Une clé obligatoire absente, ou une valeur du
  mauvais type, fait échouer le nœud qui publie : la réponse n'est pas conforme à la déclaration. Une clé facultative
  absente est publiée comme manquante.
- Le builder peut signaler les clés facultatives quand l'utilisateur les insère.

### Valeur manquante dans un paramètre

- Paramètre texte : la référence devient une chaîne vide. L'étape du run enregistre la liste des key paths manquants,
  qui apparaît dans l'historique, sur le web et le mobile.
- Paramètre d'un autre type, qui ne contient qu'un key path : le nœud échoue avec le code `missing_value` et le key
  path concerné. Le run suit alors la sémantique d'échec de l'ADR 0013.
- `missing_value` et une réponse non conforme sont des échecs définitifs : la même entrée donnerait le même résultat.
  Ils ne sont jamais réessayés (ENG-RETRY).
- La substitution ne parcourt le paramètre qu'une fois. Une valeur qui contient elle-même `{{ … }}`, par exemple le
  titre d'une issue, est recopiée telle quelle et jamais réinterprétée. Le contenu d'un service tiers reste une
  donnée.

### Valeur manquante dans la condition

| Opérateur | Résultat sur une valeur manquante |
| --------- | --------------------------------- |
| `is_empty` | vrai |
| `is_not_empty` | faux |
| `equals`, `contains`, `greater_than`, `less_than` | faux |
| `not_equals`, `not_contains` | vrai |
| `is_true`, `is_false` | faux tous les deux : un booléen manquant n'est ni vrai ni faux |

La condition n'échoue jamais à cause d'une valeur manquante. L'étape du run enregistre la branche prise, et le fait
que la valeur manquait.

### Texte d'une valeur qui n'est pas du texte

| Type | Texte | Exemple |
| ---- | ----- | ------- |
| `number` | notation décimale, point, sans zéro inutile | `42`, `3.5` |
| `boolean` | `true` ou `false` | `false` |
| `datetime` | RFC 3339 en UTC, à la seconde | `2026-12-05T14:00:00Z` |
| `string_list` | éléments séparés par « , » | `bug, docs` ; rien pour une liste vide |

Le format ne dépend ni de la langue ni du fuseau de l'utilisateur. Les clients restent libres d'afficher les dates
dans l'heure locale de leurs propres écrans.

### Key path hors déclaration à l'exécution

- Avant de lire une valeur, la substitution vérifie le key path : le nœud référencé a tourné dans ce run, son type
  déclare la clé, une clé obligatoire est présente, et la valeur a le type déclaré. Dans un paramètre qui n'est pas du
  texte, la clé a de plus le type du paramètre.
- Une règle enfreinte fait échouer le nœud avec le code `invalid_params`, définitif et jamais réessayé, avant tout
  appel au service. Le message cite le paramètre et le key path, jamais une valeur.
- Le nœud condition applique la même vérification au key path de `left`. Une référence hors déclaration le fait
  échouer en `invalid_params` ; une valeur manquante suit la table ci-dessus.
- Exception du rejeu (ADR 0013) : les résultats enregistrés d'un nœud peuvent suivre une déclaration plus ancienne
  que l'actuelle, quand le nœud a été modifié depuis son exécution, ou que son type a publié une nouvelle clé depuis
  (changement compatible, ADR 0012). Pour un tel nœud, une clé de sa déclaration actuelle qui en est absente, ou qui y
  a un autre type, compte comme une valeur manquante, dans un paramètre comme dans le `left` d'une condition, qui suit
  alors la table ci-dessus. Le worker signale ces nœuds à la substitution et à la condition, et choisit comment il les
  détecte. Une clé que la déclaration actuelle ne publie pas reste un `invalid_params`.
- Une valeur manquante ne vient donc que d'une clé facultative déclarée, ou de résultats enregistrés sous une
  déclaration plus ancienne, même tant que #68 n'est pas fait.

Raisons qui ont tranché :
- **Déterministe et testable** : chaque règle tient dans une table, et la même entrée donne toujours le même
  résultat.
- **Un workflow utile ne casse pas pour un champ vide** : une issue sans corps produit quand même son message.
- **Une panne ne se cache pas** : une réponse incomplète échoue au lieu de produire du vide, parce que la clé était
  déclarée obligatoire.
- **Rien n'est évalué** : une valeur venue d'un service tiers n'est jamais relue comme un key path.

### Preuve

PoC du 05/12 (`spikes/missing-value/POC.md`, code sur la branche `spike/missing-value`). Les règles ci-dessus sont
écrites en Go, sans dépendance, et vérifiées par 6 tests et 43 cas : formats, substitution, paramètre typé, condition
sur une valeur présente, condition sur une valeur manquante, contrôle de la réponse d'un service. Contrôle négatif :
une substitution qui relit son résultat, ou `not_contains` faux sur une valeur manquante, fait échouer les tests.

Le complément du 2026-12-09 est vérifié par les tests de la substitution du serveur (PR #171,
`server/internal/node/substitute_test.go`) : clé non déclarée, nœud absent du run, type de nœud inconnu, type
différent de celui du paramètre, clé obligatoire absente, valeur du mauvais type. L'exception du rejeu est vérifiée
dans le même fichier par `TestSubstituteOutdatedNodeKeysCountAsMissing` et
`TestSubstituteOutdatedNodeStillChecksTheDeclaration`, ajoutés après le merge de #171.

Options écartées, pour ce projet :
- **Toutes facultatives** : la déclaration la plus simple, mais un connecteur cassé passerait inaperçu.
- **Toutes obligatoires** : une issue sans corps empêcherait le workflow de partir.
- **Échec dans tous les cas** : il conviendrait à des workflows où chaque donnée compte. Les nôtres envoient surtout
  des messages, où un trou vaut mieux que rien.
- **Valeur de secours** : elle donnerait la main à l'utilisateur, au prix d'un champ de plus par référence. Elle peut
  s'ajouter plus tard sans changer cette règle, qui deviendrait le comportement par défaut.
- **Toujours « sinon »** : plus court à écrire, mais il inverse le sens des opérateurs négatifs.
- **Key path hors déclaration traité comme manquant** : rien à fournir de plus à la substitution, mais une faute de
  frappe passerait pour une clé facultative vide.
- **Langue et fuseau** : des messages plus lisibles, au prix d'un texte qui dépend de l'utilisateur et d'un formatage
  à maintenir dans chaque langue.

## Conséquences

- **Positives :**
  - le comportement se teste par des tables, et se rejoue à l'identique ;
  - un workflow ne casse pas parce qu'une issue n'a pas de corps ;
  - un connecteur qui renvoie une réponse incomplète échoue visiblement, au lieu de produire du vide ;
  - une valeur venue d'un service tiers n'est jamais interprétée ;
  - aucun champ de plus dans le builder.
- **Négatives :**
  - **messages incomplets** : un texte peut partir avec un trou (« Corps : . »). L'avertissement du run ne le montre
    qu'après coup.
  - **dates en UTC** dans les messages : un utilisateur à Paris lit 14:00 pour un événement à 15:00.
  - **une déclaration de plus par clé**, à tenir juste. Une clé déclarée obligatoire à tort fait échouer des runs, et
    une clé déclarée facultative à tort masque une panne. `HOWTOCONTRIBUTE.md` doit l'expliquer (#109).
  - **booléen manquant** : `is_true` et `is_false` sont faux tous les deux. C'est contre-intuitif, et le builder doit
    le signaler.
  - **pas de valeur de secours** : l'utilisateur ne choisit pas le texte qui remplace une valeur manquante.
  - **le type de chaque nœud exécuté** doit accompagner ses valeurs publiées jusqu'à la substitution : le worker le
    fournit, y compris quand il reprend un run, et signale les nœuds dont les résultats peuvent suivre une
    déclaration plus ancienne.
- **Neutres :**
  - état du run après l'échec d'un nœud : ADR 0013 ;
  - champ `optional` dans `about.json` : ADR 0012 ;
  - mise en œuvre : substitution (#43, PR #171), nœud condition (#44), contrôle des réponses dans chaque connecteur.
