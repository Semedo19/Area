# 0006. Contrat API et génération du code

- **Statut :** Accepté le 2026-12-04 (#140) ; précisé par l'ADR 0018 : l'interface navigable est Swagger UI, embarqué
  dans le serveur
- **Date :** 2026-12-03
- **Décideurs :** Guillaume (proposition et client web), à valider par Orion et Thiago (serveur Go) et Lucas (client
  mobile)
- **Pourquoi un ADR :** le contrat est la seule frontière entre le serveur, le client web et le client mobile. Changer
  de méthode ou de générateur plus tard toucherait les trois à la fois.

## Contexte

- Le serveur est en Go (ADR 0001), le client web en Angular (ADR 0003) et le client mobile en Flutter (ADR 0004). Ils ne
  partagent aucun code.
- Le sujet impose une description OpenAPI servie par le serveur avec une interface navigable, qui couvre chaque endpoint
  appelé par les clients, erreurs comprises. Un test doit échouer si l'implémentation et la description divergent.
- Le web et le mobile doivent pouvoir avancer avant que le serveur soit terminé.
- MVP le 14/12, produit final le 18/01.

## Options envisagées

### Méthode

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Spec-first** : le contrat est écrit, le code en est généré | les clients démarrent avant le serveur ; le contrat est relu en PR ; une erreur de type ne compile pas | YAML long à écrire ; tout régénérer à chaque changement |
| Code-first : le contrat est produit depuis le code Go | moins de fichiers à écrire | les clients attendent le serveur ; la description dépend d'annotations à tenir à jour |
| Contrat et code écrits à la main | aucun générateur | trois implémentations à garder d'accord à la main |

### Générateurs

| Partie | Option | Évaluation |
| ------ | ------ | ---------- |
| Go | **`oapi-codegen`** 2.9.0 | testé : compile, s'appuie sur le routeur `net/http` |
| Go | `ogen` | non testé |
| Angular | **`openapi-generator`** 7.28.0, `typescript-angular` | testé : compile avec Angular 22.3.2 |
| Angular | `orval` | non testé |
| Dart | **`openapi-generator`** 7.28.0, `dart` | testé : compile et communique avec le serveur ; 49 paquets avec ses dépendances |
| Dart | `openapi-generator` 7.28.0, `dart-dio` | testé : compile ; 69 paquets et une étape de génération de plus (41 s) |

## Décision

> Nous écrivons le **contrat OpenAPI 3.0.3 en premier**. Nous en générons le serveur Go avec **`oapi-codegen`**, et les
> clients avec **`openapi-generator`** (`typescript-angular` et `dart`).

Règles :
- le contrat public est un fichier unique, modifié dans une PR dédiée avant le code ;
- les versions des générateurs sont figées, et le code généré n'est jamais modifié à la main ;
- les objets de réponse refusent les champs non déclarés (`additionalProperties: false`), sauf les données réellement
  libres comme les paramètres d'un nœud ;
- le test de conformité appelle les endpoints et compare leurs réponses au contrat.

Raisons qui ont tranché :
- **Travail en parallèle** : les clients se construisent contre le contrat, sans attendre le serveur.
- **Erreurs détectées tôt** : par la compilation ou par le test de conformité.
- **Un seul outil pour les deux clients**, lancé par Docker sans installation.

Options écartées, pour ce projet :
- **Code-first** : avec un MVP le 14/12, le web et le mobile ne peuvent pas attendre le serveur.
- **Tout à la main** : trois versions à garder d'accord, sans contrôle automatique à la compilation.
- **`dart-dio`** : il fonctionne, mais ajoute des dépendances à surveiller (SEC-DEPS) et une étape de génération.
- **`ogen` et `orval`** : non testés, faute de temps. Les outils retenus couvrent le besoin. `orval` reste l'alternative
  si le client Angular généré ne convient pas.

### Preuve

PoC `spikes/openapi/`, lancé le 03/12, avec 3 endpoints, leurs erreurs et un schéma de workflow réduit :

| Vérification | Résultat |
| ------------ | -------- |
| Lint du contrat | valide |
| Serveur Go | compile, tests de conformité réussis |
| Client Angular | compile (non lancé dans un navigateur) |
| Client Dart | compile, se connecte, lit un workflow et reçoit l'erreur 404 du serveur Go |
| Réponse du mauvais type dans le code | ne compile pas |
| Liste oubliée (`null` au lieu de `[]`) | test en échec |
| Champ obligatoire ajouté au contrat seul | test en échec, sans régénération |
| Champ en trop | non détecté au départ, détecté avec `additionalProperties: false` |

## Conséquences

- **Positives :**
  - le serveur et les deux clients partent du même fichier ;
  - une divergence casse la compilation ou la CI ;
  - les clients peuvent être développés avec un faux serveur dérivé du contrat.
- **Négatives :**
  - **YAML long à écrire et à relire**, et chaque changement d'API demande une PR de plus. Nous l'acceptons, et nous
    découpons les changements en petites PR.
  - **code généré que nous maîtrisons moins**, avec des limites propres à chaque outil : un schéma nommé `Error` est
    renommé côté Angular, donc nous utilisons `ApiError` ; le client Dart compile avec 3 avertissements de l'analyseur.
  - **compatibilité plus stricte** : avec les champs en trop refusés, ajouter un champ oblige à changer le contrat
    d'abord. Nous le préférons au risque de renvoyer une donnée non prévue.
  - **conformité limitée aux cas testés** : un endpoint ou une erreur sans test peut diverger. Chaque endpoint doit
    avoir un cas de succès et un cas d'échec.
- **Neutres :**
  - interface navigable : Swagger UI embarqué dans le serveur, choisi par l'ADR 0018 (#36) ;
  - emplacement du contrat et choix de versionner ou non le code généré : ADR 0011 ;
  - contrat interne des connecteurs séparé du contrat public (ADR 0005).
