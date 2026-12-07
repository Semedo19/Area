# PoC about.json : schéma, validation et politique de version

Décision : `docs/adr/0012-about-json-schema-and-versioning.md`. Code : branche `spike/about-json` (`catalog.go`,
`example.go`, `validate.go`, `compat.go`, `snapshot.go`, `deprecation.go`, `catalog_test.go`,
`testdata/about.example.json`, `test.sh`), qui n'est pas mergée dans `main`.

Le schéma de l'ADR est écrit en Go, sans dépendance. Un registre d'exemple joue celui que les connecteurs rempliront
au démarrage : GitHub (« Nouvelle issue », « Commenter une issue »), Discord (« Envoyer un message ») et les opérateurs
de la condition, avec leur résultat sur une valeur manquante (ADR 0009). Quatre éléments sont testés :
- `Validate` contrôle le document : traductions, identifiants, types ;
- `Compare` classe chaque différence entre deux catalogues, compatible ou en rupture ;
- un test de CI compare le registre à une référence : l'instantané de la branche cible, passé par `ABOUT_BASELINE`,
  ou à défaut l'instantané committé. `go test -update` ne réécrit l'instantané que pour un changement compatible ;
- `DeprecatedUses` applique la règle de dépréciation à l'enregistrement d'un workflow.

## Limites

- Trois types de nœud seulement, pas les douze du socle.
- Ni API, ni connecteurs : le document n'est pas servi en HTTP, ni décrit dans le contrat OpenAPI.
- La vérification en base avant le retrait d'une Action dépréciée n'est pas testée.
- Pas de CI : la lecture de l'instantané de `main` est jouée par `ABOUT_BASELINE`, à la main. La CI devra lancer
  l'équivalent de :

  ```bash
  git fetch origin main
  git show FETCH_HEAD:<chemin de l'instantané> > "$RUNNER_TEMP/about.base.json"
  ABOUT_BASELINE="$RUNNER_TEMP/about.base.json" go test -race ./...
  ```

- `-update` crée un instantané absent : supprimer l'instantané puis lancer `-update` contourne son refus. Seule la
  référence de `main` rattrape ce cas.

## Lancer

```bash
git fetch origin
git switch spike/about-json
spikes/about-json/test.sh
```

Il faut Docker et l'image `golang:1.27-alpine`. Le script lance `go vet`, puis les tests, et sort en erreur dès
qu'une règle ne se comporte pas comme annoncé. Sous Windows, il tourne dans Git Bash : il fixe `MSYS_NO_PATHCONV=1`,
sans quoi Git Bash convertit le chemin du conteneur, et le `.gitattributes` de `main` garde l'instantané en LF.

## Résultats

Date : 05/12/2026, complétés le 07/12 après la revue de #147. Go 1.27. 10 tests, tous réussis :

| Test | Ce qu'il vérifie |
| ---- | ---------------- |
| `TestExampleIsValid` | le document d'exemple passe la validation |
| `TestExampleMatchesGolden` | le document généré depuis le registre est identique, octet pour octet, à `testdata/about.example.json` ; avec `-update`, il réécrit l'instantané, sauf rupture |
| `TestNoUndeclaredBreak` | le contrôle de CI : aucune rupture entre la référence et le registre |
| `TestUpdateRefusesBreak` | `-update` n'écrit pas une rupture, et l'instantané reste intact |
| `TestUpdateWritesCompatibleChange` | `-update` écrit un ajout de clé |
| `TestBaselineCatchesUpdatedSnapshot` | le scénario de la revue : une PR change le type d'une clé et met l'instantané à jour ; contre son propre instantané, aucune rupture ; contre celui de `main`, la rupture sur `outputs.number` |
| `TestValidateRejects` | 8 documents refusés : traduction manquante, une seule langue, identifiant hors de son service, identifiant en double, type inconnu, abonnement inconnu, version mal formée, description d'opérateur manquante |
| `TestCompare` | 17 changements : 8 compatibles (ajouter une REAction, un paramètre facultatif, une clé, un opérateur ; rendre une clé obligatoire, un paramètre facultatif ; déprécier ; modifier un texte) et 9 ruptures |
| `TestRemoveAfterDeprecation` | déprécier puis retirer : aucune rupture ; retirer directement : une rupture |
| `TestDeprecatedUses` | un type déprécié est refusé dans un nouveau workflow et dans un workflow existant qui ne l'utilisait pas, accepté dans un workflow qui l'utilisait déjà (`deprecated_node_type`, chemin du nœud) |

Le document d'exemple fait 13,3 Ko indenté, et 7,8 Ko compact, dont 5 Ko pour les opérateurs et leurs descriptions.

Contrôle négatif, sur une copie dont le registre change le type de la clé `number`, en ne lançant que
`TestExampleMatchesGolden` et `TestNoUndeclaredBreak` :
- `go test -update` échoue avec `instantané non réécrit, rupture : github.issue_opened.outputs.number, type changé
  de number à string`, et l'instantané reste identique à l'original ;
- l'instantané remplacé par le document modifié, les tests passent en local : c'est le contournement relevé en
  revue ;
- avec l'instantané d'origine comme référence (`ABOUT_BASELINE`), `TestNoUndeclaredBreak` échoue avec
  `rupture non déclarée : github.issue_opened.outputs.number, type changé de number à string`.

Ajouter une clé `author` ne fait échouer que `TestExampleMatchesGolden`, qui demande de mettre à jour l'instantané
avec `go test -update`, et aucune rupture n'est signalée.

## Ce que j'en conclus

La politique de version tient dans un comparateur de moins de 200 lignes, et c'est ce qui a pesé le plus. Une rupture
ne dépend plus de l'attention des relecteurs : la CI la refuse en nommant le champ, et un ajout ne coûte qu'une mise à
jour de l'instantané, visible dans le diff de la PR.

La revue a montré que cela ne tient que si la référence vient de `main` : comparé à l'instantané de la PR, le
contrôle se contourne en mettant l'instantané à jour avec la rupture. Le coût est une étape dans la CI.

Le défaut que j'accepte se voit dans `testdata/about.example.json` : chaque texte y figure dans les deux langues, ce
qui double le volume des textes. Pour un catalogue de quelques dizaines d'éléments, c'est négligeable.
