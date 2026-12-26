# 0023. Validation d'un workflow contre le catalogue : par les connecteurs, à la demande de l'API

- **Statut :** Accepté le 2026-12-12 (#218)
- **Date :** 2026-12-12
- **Décideurs :** Orion (proposition et choix, #42), à valider par Thiago (connecteurs) et Guillaume (builder web, qui
  affiche les erreurs)
- **Pourquoi un ADR :** l'enregistrement d'un workflow vérifie des règles qui dépendent du catalogue (ADR 0007), mais
  le registre des types de nœud n'existe que dans les connecteurs (ADR 0005, ADR 0012). L'endroit où tourne cette
  validation fixe une opération du contrat interne, ce que l'API sait du catalogue, et l'endroit où les key paths
  (#68) et chaque nouveau type de nœud (ENG-EXT) ajoutent leurs règles. En changer après coup déplacerait la
  validation d'un service à l'autre.
- **Relations :** cet ADR **complète l'ADR 0007** : il dit dans quel service tourne chaque famille de règles, à
  l'enregistrement et à l'activation. Il ajoute une opération au contrat interne de l'ADR 0022, permise à la seule
  API. Il ne change pas l'ADR 0012 : `about.json` passera des connecteurs à l'API par sa propre opération (#41).

## Contexte

- ADR 0007 : quatre familles de règles sont vérifiées à l'enregistrement (structure, catalogue, références, condition),
  et toutes les erreurs sont renvoyées à la fois, en `422`. L'activation vérifie que chaque service utilisé est relié,
  puis revalide le workflow contre le catalogue du moment, en acceptant un type déprécié. Si les connecteurs sont
  injoignables, l'enregistrement est refusé (`503`).
- ADR 0005 : les connecteurs déclarent le catalogue, et l'API possède les workflows. ADR 0012 : aucun autre catalogue
  n'existe, ni dans le serveur, ni dans les clients.
- ENG-EXT (#40) : chaque type de nœud a sa propre validation, écrite en Go (`Node.Validate`), que
  `Registry.ValidateParams` appelle après les règles communes. C'est elle qui produit `invalid_param_value`, par
  exemple pour un dépôt GitHub mal écrit. Elle n'est pas dans le catalogue : c'est du code, qui ne tourne que là où
  le registre existe.
- Les key paths (#68) se vérifient avec les clés publiées de chaque type et leur type, et avec la place de chaque nœud
  dans le workflow (visibilité, ADR 0007).
- ADR 0022 : chaque opération du contrat interne déclare ses appelants.

## Options envisagées

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Opération `validateWorkflow` : l'API envoie le workflow, les connecteurs vérifient ce qui dépend du catalogue** | une seule copie du registre ; la validation propre à chaque type tourne à l'enregistrement ; #68 et chaque nouveau type ajoutent leurs règles sans toucher au contrat ni à l'API | validation répartie entre deux services ; un appel réseau à chaque enregistrement et à chaque activation ; la forme d'un workflow décrite dans les deux contrats |
| Opération de lecture du catalogue, l'API valide seule à partir des déclarations | toute la validation au même endroit ; la même opération servirait `about.json` (#41) | `Node.Validate` est du code, absent du document : `invalid_param_value` n'apparaîtrait qu'à l'exécution, contrairement à l'ADR 0007 ; l'API recoderait la lecture des paramètres que fait déjà le registre |
| L'API construit son propre registre au démarrage | aucun appel réseau ; tout dans le même processus | un second catalogue, que l'ADR 0012 exclut ; l'API embarquerait le code des services tiers, que l'ADR 0005 réserve aux connecteurs ; deux services à redéployer pour un nœud ajouté |

## Décision

> L'API vérifie elle-même ce qui ne dépend que du workflow. Elle demande aux connecteurs, par l'opération interne
> `validateWorkflow`, ce qui dépend du catalogue. Les connecteurs répondent la liste des problèmes trouvés, et l'API
> la renvoie avec ses propres erreurs, dans un seul `422`.

| Règle | Vérifiée par | Codes |
| ----- | ------------ | ----- |
| nom | API | `name_empty`, `name_too_long` |
| structure et identifiants des nœuds | API | `no_reaction`, `both_branches_empty`, `invalid_node_id`, `duplicate_node_id`, `node_id_reused` |
| version lue, workflow actif, runs en cours | API, en base | `409` : `workflow_modified`, `workflow_active`, `workflow_has_running_runs` |
| types et paramètres, validation propre au type | connecteurs | `unknown_node_type`, `deprecated_node_type`, `missing_param`, `unknown_param`, `param_type_mismatch`, `invalid_param_value` |
| condition | connecteurs | `invalid_key_path`, `operator_type_mismatch`, `missing_operand`, `unexpected_operand`, `invalid_operand` |
| key paths (#68) | connecteurs | `unknown_node`, `unknown_key`, `key_type_mismatch` |
| services reliés, à l'activation | API, d'après la réponse des connecteurs | `service_not_linked` |

- **opération** : `POST /internal/workflows/validate`, permise à la seule API (`x-callers: [api]`, ADR 0022). Le
  corps porte le workflow sous la forme de l'arbre du contrat public, sans son nom, et `accepted_deprecated_types` :
  aucun type à la création, ceux de la version enregistrée à la modification, tous ceux du workflow à l'activation
  (ADR 0012). La réponse est `200`, que le workflow soit valide ou non : `problems` (code, chemin, arguments, la forme
  de `ValidationError` du contrat public) et `node_subscriptions`, le service de chaque nœud qui demande une
  Subscription.
- **toutes les erreurs à la fois** : l'API appelle les connecteurs même quand la structure est fausse (ADR 0007). Les
  connecteurs ne supposent donc pas une structure valide : un nœud mal numéroté ou en double est vérifié sous
  l'identifiant reçu.
- **codes** : ceux des connecteurs forment une partie de `ValidationErrorCode` du contrat public
  (`WorkflowProblemCode`), et un test les garde dedans. L'API les renvoie tels quels, chemin compris.
- **services reliés** : seul le catalogue sait si un service demande une Subscription (`subscription` autre que
  `none`). Les connecteurs le disent nœud par nœud, et l'API compare avec les Subscriptions de l'utilisateur, qu'elle
  lit déjà.
- **forme canonique des paramètres** : une fois la validation passée, un paramètre vide (`null`, `""`, `[]`) est
  forcément facultatif, puisqu'un paramètre obligatoire vide est refusé (`missing_param`). L'API les retire donc
  elle-même avant d'enregistrer (ADR 0007), sans lire le catalogue.
- **connecteurs injoignables** : une réponse autre que `200`, ou aucune réponse en 5 s, refuse l'enregistrement ou
  l'activation en `503` (`connectors_unavailable`). Ce délai est propre à cet appel. Le délai commun du client des
  connecteurs (30 s, fait pour une REAction) dépasse le `WriteTimeout` de 15 s du serveur de l'API : l'utilisateur
  verrait une connexion coupée, jamais le `503`. La validation n'est que du calcul dans les connecteurs, sans appel à
  un service tiers : 5 s laissent une large marge, et le temps de finir la requête. Lire, lister, désactiver,
  supprimer un workflow et régler sa pause n'appellent jamais les connecteurs.
- **taille des corps** : l'API accepte un corps public d'au plus 1 Mio. Réencodé pour les connecteurs, un workflow
  grossit, sans facteur fixe : `<` s'écrit `<`, et le contrat interne écrit chaque champ, même vide (une
  réaction `{}` devient `{"id":"","params":null,"type":""}`). Les connecteurs acceptent donc 8 Mio par requête, au lieu
  de 64 Kio : bien au-delà d'un vrai workflow, même aux longs textes. Et l'API mesure le corps avant de l'envoyer :
  au-delà de cette limite, elle répond `400` (`invalid_request`) sans appeler les connecteurs, comme pour un corps
  public de plus d'1 Mio. L'erreur vient de la saisie : elle ne devient pas un `503`.

Raisons qui ont tranché :
- **La validation propre à chaque type tourne à l'enregistrement**, comme l'ADR 0007 le demande : un paramètre refusé
  par son type l'est avant qu'un hook ne lance le workflow sans personne devant l'écran.
- **Un seul registre**, celui des connecteurs (ADR 0012).
- **Ce qui viendra ne touche que les connecteurs** : les key paths (#68) et chaque nouveau type de nœud (ENG-EXT)
  ajoutent leurs règles sans changer le contrat interne ni l'API.

### Preuve

Pas de PoC séparé : l'opération réutilise le registre et ses fonctions de validation, déjà testés (#40, #44). Les tests
de la PR du contrat, puis ceux de #42 et de #68, la montrent :

| À montrer | Test | État |
| --------- | ---- | ---- |
| seule l'API appelle l'opération | `TestInternalAPIRefusesCallersNotAllowed`, `TestInternalAPIAllowedCallersAreTheContractOnes` | montré |
| les codes des connecteurs sont des codes du contrat public | `TestWorkflowProblemCodesAreValidationErrorCodes` | montré |
| chaque règle des connecteurs refuse son cas, sous l'identifiant reçu, dans l'ordre des nœuds | `TestValidateWorkflow*` (`server/internal/connectors`) | montré |
| un service sans Subscription n'est pas demandé à l'activation | `TestValidateWorkflowAcceptsAValidWorkflow` | montré |
| un key path ne lit que les nœuds visibles depuis sa place (branches comprises), une clé qu'ils publient, d'un type accepté à cet endroit, `left` de la condition compris | `TestValidateWorkflowChecksTheKeyPaths`, `TestValidateWorkflowChecksTheCondition` | montré (#68) |
| un nœud d'un type inconnu ne produit que `unknown_node_type` : ses clés ne sont pas vérifiées | `TestValidateWorkflowDoesNotCheckTheKeysOfAnUnknownType` | montré (#68) |
| toutes les erreurs ensemble, celles de l'API puis celles des connecteurs | `TestCreateReturnsEveryProblemAtOnce`, `TestCreateRefusesTheShapesTheSubjectForbids` | montré |
| connecteurs injoignables : `503` ; sans réponse : abandon dans le délai | `TestCreateAnswersWhatTheConnectorsSay`, `TestClientGivesUpOnConnectorsThatDoNotAnswer`, `TestValidateTimeoutLetsTheAPIAnswer` | montré |
| corps réencodé au-delà de la limite interne : `400`, sans appel aux connecteurs | `TestClientDoesNotSendAWorkflowOverTheLimit`, `TestCreateAnswersWhatTheConnectorsSay` | montré |
| la limite de l'API est celle des connecteurs | `TestMaxBodyBytesIsTheLimitOfTheConnectors` | montré |

Options écartées, pour ce projet :
- **Lecture du catalogue** : elle conviendrait si chaque type de nœud se décrivait entièrement par sa déclaration. Ici,
  ENG-EXT donne à chaque type une validation en code, que seul le registre exécute. Une opération de lecture reste
  utile pour `about.json` (#41), sans servir à la validation.
- **Registre dans l'API** : il conviendrait à un serveur en un seul service. Le découpage de l'ADR 0005 réserve le code
  des services tiers aux connecteurs.

## Conséquences

- **Positives :**
  - un paramètre refusé par son type de nœud, comme un dépôt mal écrit, est refusé à l'enregistrement ;
  - ajouter un type de nœud ou les règles des key paths ne touche ni le contrat interne ni l'API ;
  - l'API ne recode aucune règle du registre.
- **Négatives :**
  - **validation répartie entre deux services** : pour comprendre un refus, il faut savoir quel service vérifie quelle
    règle (tableau ci-dessus). Une erreur garde son code et son chemin, pas le service qui l'a produite.
  - **un appel réseau par enregistrement et par activation**, borné à 5 s. Un enregistrement dure plus longtemps
    qu'une simple écriture en base, et des connecteurs lents le font échouer en `503`.
  - **la limite des corps internes connue de l'API** : elle la vérifie avant l'appel, et la garde donc en double, à
    côté de celle des connecteurs.
  - **la forme d'un workflow est décrite deux fois**, dans le contrat public et dans l'interne. Une évolution du
    modèle (ADR 0007) touche les deux contrats et la conversion dans l'API.
  - **une liste de codes en double** : le test garde `WorkflowProblemCode` dans `ValidationErrorCode`, mais un nouveau
    code touche les deux contrats.
  - **corps internes jusqu'à 8 Mio**, pour toutes les opérations : un appelant authentifié peut envoyer de gros corps
    aux connecteurs. Risque accepté : seuls les trois services du serveur ont un jeton (ADR 0022).
- **Neutres :**
  - l'enregistrement dépendait déjà des connecteurs (ADR 0007) : cet ADR dit comment, sans ajouter de dépendance ;
  - `about.json` (#41) arrivera par sa propre opération, sous la forme décidée par l'ADR 0012.
