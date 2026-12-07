# PoC valeur manquante : substitution, condition et formats

Décision : `docs/adr/0009-missing-key-path-value.md`. Code : branche `spike/missing-value` (`value.go`,
`substitute.go`, `condition.go`, `keypath_test.go`, `test.sh`), qui n'est pas mergée dans `main`.

Les règles de l'ADR sont écrites en Go, sans dépendance, puis vérifiées par des tests en table. Les données de test
reprennent le workflow du MVP : une issue GitHub sans corps, avec ses labels, son numéro et sa date.

## Limites

- Ce n'est pas le moteur : ni base, ni worker, ni appel à un vrai service.
- Les valeurs sont construites à la main. Le décodage de la réponse JSON d'un service n'est pas testé.
- Le format de la déclaration `optional` dans `about.json` n'est pas fixé ici (#24).

## Lancer

```bash
git fetch origin
git switch spike/missing-value
spikes/missing-value/test.sh
```

Il faut Docker et l'image `golang:1.27-alpine`. Le script lance `go vet`, puis les tests, et sort en erreur dès
qu'une règle ne se comporte pas comme annoncé.

## Résultats

Date : 05/12/2026. Go 1.27. 6 tests et 43 cas, tous réussis :

| Test | Ce qu'il vérifie | Cas |
| ---- | ---------------- | --- |
| `TestText` | formats fixes : `42`, `3.5`, `true`, date ramenée en UTC, liste jointe par « , », liste vide | 6 |
| `TestSubstituteText` | valeur manquante remplacée par du vide et signalée ; valeur qui contient `{{ … }}` jamais réinterprétée ; texte hors syntaxe recopié | 5 |
| `TestResolveTyped` | paramètre typé : valeur présente lue, valeur manquante en `missing_value`, texte autour refusé | 3 |
| `TestEvaluatePresent` | opérateurs sur des valeurs présentes, casse respectée, `contains` sur une liste par élément | 11 |
| `TestEvaluateMissing` | table de l'ADR, opérateur par opérateur, sur un texte, une liste, un nombre et un booléen manquants | 15 |
| `TestCheckOutputs` | clé facultative absente publiée comme manquante ; clé obligatoire absente ou mauvais type en échec | 3 |

Contrôle négatif, sur une copie modifiée exprès :
- une substitution qui relit son propre résultat fait échouer `TestSubstituteText` : `{{ node_9.secret }}` devient
  du vide au lieu de rester du texte ;
- `not_contains` faux sur une valeur manquante fait échouer `TestEvaluateMissing`.

## Ce que j'en conclus

Les quatre règles tiennent dans environ 250 lignes de Go sans dépendance, tests non compris, et se vérifient par des
tables. Le test qui a pesé
le plus est celui de la valeur jamais réinterprétée. Le sujet interdit d'évaluer du code fourni par l'utilisateur, et
ce test montre qu'un titre d'issue écrit comme un key path ne peut pas aller lire la donnée d'un autre nœud. Il suffit
de parcourir le modèle une seule fois.

Le défaut que j'accepte est visible dans `TestSubstituteText` : « Corps : {{ trigger.body }}. » devient « Corps : . ».
Le message part avec un trou, et seul l'avertissement du run le signale.
