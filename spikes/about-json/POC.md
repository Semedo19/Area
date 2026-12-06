# PoC about.json : schéma, validation et politique de version

Décision : `docs/adr/0012-about-json-schema-and-versioning.md`. Code : branche `spike/about-json` (`catalog.go`,
`example.go`, `validate.go`, `compat.go`, `catalog_test.go`, `testdata/about.example.json`, `test.sh`), qui n'est pas
mergée dans `main`.

Le schéma de l'ADR est écrit en Go, sans dépendance. Un registre d'exemple joue celui que les connecteurs rempliront
au démarrage : GitHub (« Nouvelle issue », « Commenter une issue »), Discord (« Envoyer un message ») et les opérateurs
de la condition. Trois éléments sont testés :
- `Validate` contrôle le document : traductions, identifiants, types ;
- `Compare` classe chaque différence entre deux catalogues, compatible ou en rupture ;
- un test de CI compare le registre à l'instantané committé.

## Limites

- Trois types de nœud seulement, pas les douze du socle.
- Ni API, ni connecteurs : le document n'est pas servi en HTTP, ni décrit dans le contrat OpenAPI.
- La vérification en base avant le retrait d'une Action dépréciée n'est pas testée.

## Lancer

```bash
git fetch origin
git switch spike/about-json
spikes/about-json/test.sh
```

Il faut Docker et l'image `golang:1.27-alpine`. Le script lance `go vet`, puis les tests, et sort en erreur dès
qu'une règle ne se comporte pas comme annoncé.

## Résultats

Date : 05/12/2026. Go 1.27. 6 tests, tous réussis :

| Test | Ce qu'il vérifie |
| ---- | ---------------- |
| `TestExampleIsValid` | le document d'exemple passe la validation |
| `TestExampleMatchesGolden` | le document généré depuis le registre est identique, octet pour octet, à `testdata/about.example.json` |
| `TestNoUndeclaredBreak` | le contrôle de CI : aucune rupture entre l'instantané et le registre |
| `TestValidateRejects` | 7 documents refusés : traduction manquante, une seule langue, identifiant hors de son service, identifiant en double, type inconnu, abonnement inconnu, version mal formée |
| `TestCompare` | 17 changements : 8 compatibles (ajouter une REAction, un paramètre facultatif, une clé, un opérateur ; rendre une clé obligatoire, un paramètre facultatif ; déprécier ; modifier un texte) et 9 ruptures |
| `TestRemoveAfterDeprecation` | déprécier puis retirer : aucune rupture ; retirer directement : une rupture |

Le document d'exemple fait 9,2 Ko indenté, et 4,5 Ko compact.

Contrôle négatif, sur une copie modifiée exprès :
- changer le type de la clé `number` dans le registre, sans toucher à l'instantané : `TestNoUndeclaredBreak` échoue
  avec `rupture non déclarée : github.issue_opened.outputs.number, type changé de number à string` ;
- ajouter une clé `author` : seul `TestExampleMatchesGolden` échoue. Il demande de mettre à jour l'instantané avec
  `go test -update`, et aucune rupture n'est signalée.

## Ce que j'en conclus

La politique de version tient dans un comparateur de moins de 200 lignes, et c'est ce qui a pesé le plus. Une rupture
ne dépend plus de l'attention des relecteurs : la CI la refuse en nommant le champ, et un ajout ne coûte qu'une mise à
jour de l'instantané, visible dans le diff de la PR.

Le défaut que j'accepte se voit dans `testdata/about.example.json` : chaque texte y figure dans les deux langues, ce
qui double le volume des textes. Pour un catalogue de quelques dizaines d'éléments, c'est négligeable.
