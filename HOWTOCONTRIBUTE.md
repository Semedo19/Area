# Étendre AREA

Ce guide explique comment ajouter une REAction, une Action, un Service, ou étendre les nœuds d'un workflow. Pour lancer
le produit et le configurer, voir le [README](README.md).

L'essentiel se passe dans les **connecteurs** (`server/internal/connectors/`), un dossier par service. Le moteur
(planificateur, worker), l'API et les clients n'ont aucun code propre à un service : le catalogue,
`GET /api/about.json`, vient des connecteurs, qui le construisent depuis leur registre.

| Je veux ajouter… | Ce que je touche | Section |
| ---------------- | ---------------- | ------- |
| une REAction à un service existant | un fichier, son test, une ligne d'enregistrement, l'instantané du catalogue | [2](#2-ajouter-une-reaction) |
| une Action à un service existant | la même chose | [3](#3-ajouter-une-action) |
| un Service | un dossier, puis, s'il demande un compte, sa liaison OAuth2 et sa configuration | [4](#4-ajouter-un-service) |
| un opérateur de condition | deux fichiers du paquet `node`, leur test, l'instantané | [7](#7-étendre-les-nœuds-du-workflow) |
| un genre de nœud, à côté du trigger, de la réaction et de la condition | tout le produit, après un ADR | [7](#7-étendre-les-nœuds-du-workflow) |

Dans le code et dans ce guide, un **type de nœud** est une Action ou une REAction précise, comme `github.issue_opened`.
Les sections 5 (déclaration) et 6 (erreurs) valent pour les deux.

## 1. Préparer son poste

Il faut Go (version de `server/go.mod`), golangci-lint (version de `.github/workflows/server.yml`), et Docker avec
Compose v2 pour essayer le résultat. Toutes les commandes `go` se lancent depuis `server/` :

```bash
cd server
go generate ./...          # après un clone : sans le code généré, rien ne compile
go test ./internal/node ./internal/connectors/... ./internal/catalogue
```

Ces tests ne demandent ni base, ni compte, ni réseau : chaque service tiers y est remplacé par un faux serveur HTTP.

La CI refuse un fichier mal formaté, même pour un espace. Le plus simple est d'activer le formatage à l'enregistrement
dans son éditeur, avec le formateur de la zone. À la main :

| Zone | Mettre en forme |
| ---- | --------------- |
| `server/` | `golangci-lint fmt ./...` |
| `web/` | `npm run format` |
| `mobile/` | `dart format $(git ls-files '*.dart')` |

Branches, commits, PR et langue de la documentation : [`planning/vcs-choice.md`](planning/vcs-choice.md).

## 2. Ajouter une REAction

L'exemple ajoute `github.star_repository`, qui met une étoile à un dépôt. Il n'est pas dans le catalogue : on peut donc
suivre la procédure telle quelle pour s'entraîner, puis tout annuler.

### 2.1 Écrire le test

`server/internal/connectors/github/star_repository_test.go`. Le test passe par le registre, comme le moteur : il vérifie
donc aussi la déclaration. `registry` et `repo` viennent d'`issue_opened_test.go`, dans le même paquet.

```go
package github_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"area/server/internal/node"
)

const starRepository = "github.star_repository"

func star(t *testing.T, status int, repoName string) (request string, out node.Values, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = r.Method + " " + r.URL.Path
		w.WriteHeader(status)
	}))
	defer server.Close()
	out, err = registry(t, server.URL).Execute(context.Background(), starRepository, repo(repoName), node.Call{HTTP: http.DefaultClient})
	return request, out, err
}

func TestStarRepositoryStarsIt(t *testing.T) {
	request, got, err := star(t, http.StatusNoContent, "team/area")

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if request != "PUT /user/starred/team/area" {
		t.Errorf("request = %s", request)
	}
	if want := (node.Values{"url": "https://github.com/team/area"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Execute() = %v, want %v", got, want)
	}
}

func TestStarRepositoryFails(t *testing.T) {
	tests := []struct {
		name, repo string
		status     int
		code       string
		retryable  bool
		called     bool
	}{
		{"unknown repository", "team/gone", http.StatusNotFound, node.CodeNotFound, false, true},
		{"GitHub down", "team/area", http.StatusBadGateway, node.CodeServiceUnavailable, true, true},
		{"not a repository", "../user", http.StatusNoContent, node.CodeInvalidParams, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request, _, err := star(t, tt.status, tt.repo)

			var failure *node.Error
			if !errors.As(err, &failure) || failure.Code != tt.code || failure.Retryable != tt.retryable {
				t.Fatalf("Execute() error = %v, want %s, retryable %t", err, tt.code, tt.retryable)
			}
			if called := request != ""; called != tt.called {
				t.Fatalf("GitHub called: %t, want %t", called, tt.called)
			}
		})
	}
}
```

```bash
go test ./internal/connectors/github -run StarRepository
```

Il échoue avec `unknown_node_type: no reaction "github.star_repository"` : le type n'existe pas encore.

### 2.2 Écrire le nœud

`server/internal/connectors/github/star_repository.go`. Une REAction a trois méthodes, celles de `node.Reaction`
([`node.go`](server/internal/node/node.go)) :

```go
package github

import (
	"context"
	"net/http"

	"area/server/internal/node"
)

// starRepository stars a public repository. A retry has no other effect: a
// repository is starred once.
type starRepository struct {
	apiURL string
}

func (starRepository) Spec() node.Spec {
	return node.Spec{
		ID:          "github.star_repository",
		Name:        node.Text{"en": "Star a repository", "fr": "Mettre une étoile à un dépôt"},
		Description: node.Text{"en": "Adds a public repository to your stars", "fr": "Ajoute un dépôt public à vos étoiles"},
		Params:      []node.Param{repoParam()},
		Outputs: []node.Output{
			{ID: "url", Type: node.TypeString, Name: node.Text{"en": "Link", "fr": "Lien"}},
		},
	}
}

func (starRepository) Validate(params node.Values) []node.ParamError {
	return checkRepo(params)
}

func (s starRepository) Execute(ctx context.Context, in node.ExecInput) (node.Values, error) {
	repo, _ := in.Params["repo"].(string)
	resp, err := call(ctx, in.HTTP, http.MethodPut, s.apiURL+"/user/starred/"+repo, nil,
		"repository not found: only public repositories can be starred")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return node.Values{"url": "https://github.com/" + repo}, nil
}
```

| Méthode | Rôle | À savoir |
| ------- | ---- | -------- |
| `Spec` | déclare le type : textes, paramètres, clés publiées | section 5. Doit toujours renvoyer la même déclaration |
| `Validate` | vérifie ce que la déclaration ne dit pas, comme « propriétaire/dépôt » | appelée à l'enregistrement du workflow, puis juste avant `Execute`. À l'enregistrement, un paramètre qui contient un key path est absent : tester sa présence. N'appelle aucun service |
| `Execute` | fait la tâche une fois et renvoie les clés publiées | n'appelle le service que par `in.HTTP`, qui porte déjà le jeton de l'utilisateur et les délais |

Règles à respecter dans `Execute` :

- **Jamais d'autre client HTTP, jamais de jeton lu.** Le lint refuse `http.DefaultClient` hors des tests. Le jeton n'est
  envoyé qu'à l'hôte de l'API du service.
- **Une valeur vérifiée avant d'entrer dans une URL.** Elle peut venir d'un service tiers par un key path. `checkRepo`
  refuse ainsi `../user` avant tout appel.
- **12 s au plus, tous appels compris** (`config.ReactionTimeout`), et 5 Mio par réponse.
- **Un appel peut partir deux fois** : après un délai dépassé, le run est réessayé alors que le service a peut-être déjà
  agi (ADR 0013). Préférer un appel idempotent, comme ici. Sinon, le dire dans le commentaire du type, comme
  `commentIssue`.

### 2.3 L'enregistrer

Une ligne, dans `NewService` ([`github.go`](server/internal/connectors/github/github.go)) :

```go
Reactions: []node.Reaction{commentIssue{apiURL: apiURL}, createIssue{apiURL: apiURL}, starRepository{apiURL: apiURL}},
```

Le test du §2.1 passe. Une déclaration fausse (identifiant mal formé ou en double, type inconnu, texte manquant dans une
langue) fait échouer `TestNewRegistry` et empêcherait les connecteurs de démarrer.

### 2.4 Mettre à jour l'instantané du catalogue

`testdata/about.json` garde le catalogue tel que `main` le publie, pour qu'une rupture se voie en revue (ADR 0012).

```bash
go test ./internal/connectors -run TestAboutMatchesTheSnapshot -update
```

La commande écrit un ajout et refuse une rupture (section 5.3). Le diff ne doit montrer que le nouveau type.

### 2.5 Vérifier

```bash
go vet ./... && golangci-lint run ./...
go test -race ./...
git status --short
```

`-race` demande un compilateur C : sous Windows sans gcc, lancer `go test ./...`. Sans base de données, les tests qui en
ont besoin sont sautés. La CI les lance tous, avec `-race`. `git status` montre quatre fichiers, et aucun du moteur :

```
 M internal/connectors/github/github.go
 M internal/connectors/testdata/about.json
?? internal/connectors/github/star_repository.go
?? internal/connectors/github/star_repository_test.go
```

C'est le critère d'ENG-EXT. Si l'ajout demande de changer le code partagé du service, le faire dans un commit à part,
avant celui du nœud.

Puis, depuis la racine, avec le `.env` du README :

```bash
docker compose up -d --build --wait connectors api web
curl -s http://localhost:8080/api/about.json | jq '.services[] | select(.id == "github") | .reactions[].id'
```

`"github.star_repository"` est dans la liste, et le builder le propose dans la langue de l'interface, avec son champ
« Dépôt », sans aucun changement du client. Pour l'exécuter vraiment, il faut une OAuth App GitHub (README,
« Configuration ») et un compte GitHub relié.

## 3. Ajouter une Action

Même procédure, avec trois différences : le type a une méthode `Poll` au lieu d'`Execute`, s'enregistre dans `Actions`,
et n'est jamais appelé par un webhook. Le planificateur l'interroge à chaque cycle (ADR 0010).

Modèle à copier : [`spotify/track_saved.go`](server/internal/connectors/spotify/track_saved.go) et son test, ou
[`github/issue_opened.go`](server/internal/connectors/github/issue_opened.go) pour une Action avec un paramètre.

`Poll` renvoie les éléments arrivés **à partir de** `in.Since`, chacun dans une `node.Occurrence` :

| Champ | Contenu | Si c'est faux |
| ----- | ------- | ------------- |
| `ID` | identifiant de l'élément dans le service, stable et jamais réutilisé | instable : le même élément relance le workflow à chaque cycle. Vide : l'élément est écarté |
| `At` | date de l'**événement**, pas de sa dernière modification | un élément plus ancien que l'activation du workflow ne le lance pas |
| `Outputs` | les clés déclarées | clé obligatoire absente ou mauvais type : l'élément est écarté et journalisé, les autres passent |

Règles propres à `Poll` :

- **Renvoyer deux fois un élément est normal.** Le planificateur relit une minute avant son curseur et déduplique par
  `ID` : ne rien mémoriser dans le nœud.
- **Garder l'élément daté exactement d'`in.Since`** : `if item.At.Before(in.Since) { continue }`.
- **Borner le nombre de pages** par une constante, pour tenir dans les 12 s. Au-delà, l'interrogation échoue en
  `timeout`, le curseur ne bouge pas, et le cycle suivant recommence le même travail. Dire dans le commentaire ce qui
  est perdu passé la borne.
- **Refuser une page suivante sur un autre hôte** : son adresse vient de la réponse du service.
- **Écarter ce que le produit crée lui-même**, si un workflow peut répondre là où il écoute : sinon il se relance sans
  fin (`byMember` dans [`discord/message_posted.go`](server/internal/connectors/discord/message_posted.go)).

Le test couvre au moins : les éléments avant, à et après le curseur ; deux pages ; un échec du service ; une réponse
illisible.

**Limite connue :** une Action d'un service sans Subscription (`node.SubscriptionNone`) n'est jamais interrogée, sans
erreur ([modèle de persistance](docs/architecture/persistence-model.md), table `watch`). Un tel service ne peut offrir
que des REActions.

## 4. Ajouter un Service

Un service doit offrir au moins deux types de nœud et servir un cas d'usage réel. S'il se relie autrement que par un
OAuth2 classique (bot partagé, clé d'API, scopes larges), le choix se décide d'abord en équipe, par un ADR :
l'[ADR 0019](docs/adr/0019-mvp-services-github-oauth-app-and-discord-bot.md) l'a fait pour GitHub et Discord.

Modèle à copier : le dossier [`spotify/`](server/internal/connectors/spotify/).

### 4.1 Le dossier du service

Dans `server/internal/connectors/<service>/` :

| Fichier | Contenu |
| ------- | ------- |
| `<service>.go` | `APIURL`, `AuthorizeURL`, `TokenURL`, les scopes, `UserClient` (ajoute le jeton par `outbound.HostClient`) et `NewService` (déclaration et liste des nœuds) |
| `api.go` | la fonction `call`, commune aux nœuds : requête, en-têtes, classement des erreurs du service (section 6) |
| un fichier et un test par nœud | sections 2 et 3 |

Puis une ligne dans `NewRegistry`, dans [`catalog.go`](server/internal/connectors/catalog.go) :

```go
spotify.NewService(spotify.APIURL),
```

Pour un service **sans compte** (`node.SubscriptionNone`, REActions seulement), c'est tout : passer au §4.3.

### 4.2 La liaison OAuth2

L'identifiant du service, le même partout, sert de clé à la liaison. Les étapes communes (page de consentement, échange
du code, chiffrement, renouvellement) sont déjà écrites.

| Où | Quoi |
| -- | ---- |
| `server/internal/config/<service>.go` | lire `<SERVICE>_CLIENT_ID` et `<SERVICE>_CLIENT_SECRET` avec `parseClientPair` : les deux ou aucune |
| `server/internal/config/connectors.go` | un champ dans `Connectors`, et l'appel dans `LoadConnectors` |
| `catalog.go`, `NewProviders` | adresses, scopes, `PKCE` si le service l'accepte, `PartialGrant` s'il laisse n'accorder qu'une partie des scopes, client du serveur |
| `catalog.go`, `NewCredentials` | le client HTTP que reçoivent les nœuds, `UserClient` avec le jeton |
| `server/cmd/connectors/main.go` | passer la configuration à `NewProviders` |
| `compose.yaml`, service `connectors` | les deux variables, facultatives : `${<SERVICE>_CLIENT_ID:-}` |
| `.env.example` | les deux variables, commentées, avec leur description et des valeurs factices |
| `README.md`, « Configuration » | comment créer l'application chez le service, et les deux variables |
| `catalog_test.go`, `config/<service>_test.go` | les tests du nouveau service, sur le modèle de Spotify |
| `deploy/check-secret-logs.sh`, `SHAPES` | la forme des jetons du service, si elle est reconnaissable |

À savoir :

- **Scopes** : seulement ceux que les nœuds utilisent. En ajouter un plus tard oblige chaque utilisateur à relier le
  service à nouveau.
- **Accord partiel** : la page de consentement de Google laisse l'utilisateur décocher des scopes. Avec
  `PartialGrant: true`, la liaison est alors refusée ; sans lui, les nœuds privés de leur scope échoueraient à chaque
  run.
- **Adresse de retour** à déclarer chez le service : `<API_PUBLIC_URL>/api/subscriptions/<service>/callback`.
- **Paramètres propres au service** sur la page de consentement : dans `AuthorizeURL`, comme
  `integration_type=0` pour Discord. Certains services ne donnent un jeton de renouvellement que si on le demande.
- **Le secret** est un `secret.Value`, qui ne s'affiche pas dans les logs.

Un oubli dans `NewProviders` ou `NewCredentials` fait échouer `TestNewProvidersMatchTheCatalogue` ou
`TestNewCredentialsMatchTheCatalogue`, avec le nom du service.

### 4.3 Vérifier

Mettre à jour l'instantané (§2.4), puis tout vérifier (§2.5), et depuis la racine :

```bash
deploy/check-env-example.sh
```

Il n'y a ni migration, ni changement de contrat, ni code dans les clients : un service n'est qu'une donnée pour eux.
Avant la PR, relier le service pour de vrai et exécuter un workflow : un faux serveur ne montre ni un scope manquant, ni
un ordre de liste supposé à tort.

## 5. Bien déclarer un type de nœud

### 5.1 Paramètres et clés publiées

- **Identifiants** : `<service>.<nom>` pour le type, minuscules, chiffres et `_` partout. Définitifs dès le merge.
- **Textes** : en français et en anglais, sans exception. La description d'un paramètre s'affiche sous son champ : elle
  dit le format attendu, avec un exemple.
- **Pas de valeur par défaut** : un paramètre facultatif vide est absent.

Chaque paramètre et chaque clé a un type, dont dépendent les opérateurs de condition et les key paths permis :

| Type | Valeur Go | Remarque |
| ---- | --------- | -------- |
| `TypeString` | `string` | |
| `TypeNumber` | `float64` | `Execute` et `Poll` peuvent aussi publier un entier Go |
| `TypeBoolean` | `bool` | |
| `TypeDatetime` | `time.Time` | affichée en UTC dans les messages |
| `TypeStringList` | `[]string` | une liste vide est une valeur, pas une absence |

Un paramètre `TypeString` accepte du texte mêlé de key paths de tout type. Un paramètre d'un autre type n'accepte
qu'une valeur littérale ou un key path seul, du même type.

Publier une date en `TypeDatetime` et non en texte, un numéro en `TypeNumber` : c'est ce qui permet « est après le » ou
« est supérieur à » dans une condition.

### 5.2 Clé obligatoire ou facultative

Une clé est obligatoire, sauf si `Optional: true` (ADR 0009). La question à se poser : **le service peut-il répondre
normalement sans cette valeur ?**

| Cas | Déclaration | Exemple |
| --- | ----------- | ------- |
| toujours présente dans une réponse normale | obligatoire | le titre d'une issue |
| parfois absente, sans que ce soit une erreur | facultative | la description d'une issue |
| présente mais vide | obligatoire : un texte vide est une valeur | le texte d'un message qui n'a qu'une image |

Se tromper coûte dans les deux sens. Obligatoire à tort : la REAction échoue en `invalid_response`, ou l'élément de
l'Action est écarté. Facultative à tort : une panne passe pour une valeur vide, et le message part avec un trou.

Pour une valeur absente, ne pas mettre la clé dans `node.Values`, plutôt qu'y mettre `""`.

### 5.3 Modifier ou retirer un type existant

Un workflow enregistré ne doit jamais casser (ADR 0012).

| Changement | Permis |
| ---------- | ------ |
| ajouter un type, un paramètre facultatif, une clé ; changer un texte ; rendre un paramètre facultatif ou une clé obligatoire | oui, avec `-update` |
| retirer ou renommer un type, un paramètre, une clé ; changer un type de valeur ; ajouter un paramètre obligatoire ; rendre une clé facultative | non : c'est une rupture |

Pour une rupture nécessaire :

1. ajouter un nouveau type (`github.issue_opened_v2`) et mettre `Deprecated: true` sur l'ancien. Il disparaît des
   nouveaux workflows, et ceux qui l'utilisent continuent de tourner ;
2. plus tard, dans **une autre PR**, le retirer, après avoir vérifié en base qu'aucun workflow ne l'utilise :
   `SELECT count(*) FROM workflow_node WHERE type = '…'`.

Remplacer l'instantané à la main ne contourne rien : sur une PR, la CI compare le catalogue à l'instantané de `main`.

## 6. Classer les erreurs

Un nœud renvoie toujours une `*node.Error`, avec un code et un choix : `node.Temporary` (le run est réessayé) ou
`node.Permanent` (il s'arrête en échec). Classée temporaire à tort, une erreur use les essais
pour rien ; définitive à tort, elle arrête un run qu'un nouvel essai aurait sauvé.

`outbound.Classify` fait déjà ce classement depuis la réponse HTTP :

| Réponse du service | Code | Nouvel essai |
| ------------------ | ---- | ------------ |
| `5xx` | `service_unavailable` | oui |
| `429` | `rate_limited` | oui |
| délai dépassé, `408` | `timeout` | oui |
| connexion impossible ou coupée | `network_error` | oui |
| `401` | `token_rejected` | à part : jeton renouvelé, sinon service à relier à nouveau |
| `403` | `forbidden` | non |
| `404` | `not_found` | non |
| autres `4xx` | `bad_request` | non |

Deux autres codes, définitifs, ne viennent pas du statut HTTP :

- `invalid_response` : le service a répondu, mais la réponse est illisible ou il y manque une valeur obligatoire ;
- `invalid_params` : un paramètre est refusé à l'exécution, une fois ses key paths remplacés.

Le travail propre à un service est de corriger ses exceptions, dans son `api.go` :

- GitHub répond `403` quand sa limite est atteinte : temporaire, et non un refus (`githubFailure`) ;
- Spotify répond `429` quand le quota de l'application est épuisé : définitif (`spotifyFailure`).

Quatre règles :

- **Laisser passer le `401` tel quel** : les connecteurs renouvellent le jeton et refont l'appel une fois.
- **Un corps illisible passe par `outbound.DecodeFailure`**, qui distingue une réponse fausse d'une réponse coupée.
- **Choisir un de ces codes.** Un code inventé devient une erreur `500` des connecteurs.
- **Un message utile, en anglais, sans secret.** L'utilisateur le lit en détail sous le texte traduit. Ne jamais y citer
  l'erreur de Go ni une URL, qui peuvent contenir un jeton.

Liste complète et suite d'un échec : [sémantique d'échec](docs/architecture/failure-semantics.md).

## 7. Étendre les nœuds du workflow

### 7.1 Un opérateur de condition

Un opérateur ne change ni le contrat, ni la base, ni les clients, qui les lisent dans `about.json`. Dans
`server/internal/node/` :

1. `operators.go` : l'ajouter à la liste de chaque type concerné, avec ses textes. La description dit aussi son résultat
   quand la valeur manque ;
2. `operators.go`, `trueWhenMissing` : l'y ajouter s'il est vrai pour une valeur manquante ;
3. `condition.go`, `compare` : écrire la comparaison. **Un opérateur déclaré mais oublié ici est toujours faux, sans
   erreur** : tester un cas vrai et un cas faux ;
4. `condition_test.go` : ces deux cas, la valeur manquante, et la liste attendue de
   `TestConditionOperatorsCoverEveryTypeInEveryLanguage` ;
5. mettre à jour l'instantané (§2.4).

Retirer un opérateur, ou changer ce qu'il attend à droite, est une rupture.

### 7.2 Un genre de nœud

Le sujet fixe trois genres : le trigger, la réaction et la condition. Un quatrième, comme une attente, change le modèle
de workflow ([ADR 0007](docs/adr/0007-workflow-model.md)) et le moteur : ce n'est pas une extension du catalogue.
Vérifier d'abord qu'une REAction ou un opérateur ne suffit pas.

Sinon, dans cet ordre, une PR par étape :

| Étape | Où |
| ----- | -- |
| 1. ADR : place dans la chaîne, clés publiées, échec, nouvel essai et rejeu | `docs/adr/` |
| 2. contrats : définition d'un workflow, étape d'un run (`RunStep`), validation interne | `contracts/openapi.yaml`, `server/contracts/connectors.yaml` |
| 3. base : les contraintes sur `kind` de `workflow_node` et de `run_step`, dans une nouvelle migration | `server/migrations/` |
| 4. enregistrement et relecture : structure, arbre et lignes | `server/internal/workflows/`, `server/internal/api/workflow_tree.go` |
| 5. validation : paramètres, et nœuds visibles depuis les suivants | `server/internal/connectors/workflows.go` |
| 6. exécution, dans la boucle `walk` | `server/internal/worker/executor.go` |
| 7. builder et détail d'un run ; détail d'un workflow et d'un run sur mobile | `web/src/app/pages/`, `mobile/lib/workflows/`, `mobile/lib/runs/` |

## 8. Avant la PR

- [ ] Le nœud sert un cas d'usage réel, et le test couvre un succès, un échec et une entrée refusée.
- [ ] Le commit du nœud ne touche que son fichier, son test, son enregistrement et l'instantané.
- [ ] Textes en français et en anglais, clés facultatives justifiées, exceptions du service classées.
- [ ] Aucun secret dans le code, les tests, les messages d'erreur ou `.env.example`.
- [ ] `golangci-lint run ./...` et `go test -race ./...` passent (sans `-race` si le poste n'a pas de compilateur C).
- [ ] Le nœud a été exécuté une fois avec un vrai compte.
