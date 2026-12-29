# SEC-DEPS : scan des dépendances

Note de preuve de la feature SEC-DEPS, au format de `docs/subject/project/area-security_evidence.pdf`. #78 met en place
le scan et son seuil ; #105 ajoutera le rapport, les failles acceptées et la veille.

## 1. Feature

- **Identifiant :** SEC-DEPS (Must, porteur Thiago).
- **Affirmation démontrée :** une dépendance dont une faille connue est grave ne peut pas être mergée sans que l'équipe
  le voie et l'accepte par écrit.

| Critère du sujet | Où | État |
| ---------------- | -- | ---- |
| Scan automatique sur le serveur et les deux clients | job « Known vulnerabilities » de `server.yml`, `web.yml` et `mobile.yml` | fait (#78) |
| Un seuil de gravité annoncé bloque, montré avec une dépendance vulnérable connue | §3, §4 | fait en local (#78) ; à montrer sur une PR |
| Rapport accessible, faille ouverte la plus grave expliquée | tableau sur la page de chaque run de CI | #105 |
| Failles acceptées justifiées | `osv-scanner.toml` (ADR 0033), aucun aujourd'hui | #105 |
| Comment une nouvelle faille nous parvient | scan de chaque lundi | #105 |

## 2. Scénario d'attaque

- **Attaquant et point de départ :** il connaît une faille publiée d'une bibliothèque, et rien d'autre.
- **Cible :** le navigateur d'un utilisateur, l'application mobile, l'API, ou la machine qui construit le produit.
- **Action :** un membre ajoute ou garde une version vulnérable, et l'attaquant exploite la faille.
- **Impact sans protection :** celui de la faille. Celles de `lodash` 4.17.20 ci-dessous permettent d'exécuter du code.

## 3. Reproduction

Chaque commande part de la racine du dépôt et demande Docker. Aucune ne modifie un fichier suivi par git.

**Clients et Swagger UI.** Un lockfile qui contient `lodash` 4.17.20, dans un dossier temporaire :

```bash
demo="$(mktemp -d)"
cat > "$demo/package-lock.json" <<'JSON'
{"name": "demo", "lockfileVersion": 3, "packages": {
  "": {"name": "demo", "dependencies": {"lodash": "4.17.20"}},
  "node_modules/lodash": {"version": "4.17.20"}}}
JSON
check="$PWD/.github/scripts/check-dependencies.sh"
(cd "$demo" && bash "$check" package-lock.json); echo "exit $?"
```

Il faut aussi `jq`. Sans lui, par exemple sous Windows, OSV-Scanner seul montre les failles, sans appliquer le seuil :

```powershell
docker run --rm -v "${PWD}:/src:ro" ghcr.io/google/osv-scanner:v2.8.1 scan source -L /src/web/package-lock.json
```

**Serveur.** Un programme qui appelle une fonction vulnérable de `golang.org/x/text` v0.3.7, avec Go 1.27 :

```bash
demo="$(mktemp -d)" && cd "$demo"
cat > main.go <<'GO'
package main

import (
	"fmt"

	"golang.org/x/text/language"
)

func main() { fmt.Println(language.ParseAcceptLanguage("fr")) }
GO
go mod init demo && go get golang.org/x/text@v0.3.7
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...; echo "exit $?"
```

## 4. Preuve observée

Relevé le 29/12/2026. Sur `lodash` 4.17.20, deux failles bloquent et deux avertissent (extrait) :

```text
::error file=package-lock.json::lodash 4.17.20: … (GHSA-r5fr-rjxr-66jc, CVSS 8.1, fixed in 4.18.0) …
::error file=package-lock.json::lodash 4.17.20: Command Injection in lodash (GHSA-35jh-r3h4-6jhm, CVSS 7.2, fixed in 4.17.21) …
::warning file=package-lock.json::lodash 4.17.20: … (GHSA-xxjr-mmjv-4gpg, CVSS 6.9, fixed in 4.17.23) …
::warning file=package-lock.json::lodash 4.17.20: … (GHSA-29mw-wpgm-hmr9, CVSS 5.3, fixed in 4.17.21) …
Blocked: upgrade the package, or accept the finding in osv-scanner.toml (ADR 0033).
exit 1
```

`http` 0.13.0, un paquet Dart dont la faille vaut 6,1, donne un avertissement et `exit 0`. Côté Go :

```text
Vulnerability #1: GO-2022-1059
    Found in: golang.org/x/text@v0.3.7
    Fixed in: golang.org/x/text@v0.3.8
      #1: main.go:9:55: demo.main calls language.ParseAcceptLanguage
Your code is affected by 1 vulnerability from 1 module.
```

## 5. Protection

- `.github/scripts/check-dependencies.sh` : seuil à CVSS 7,0, et échec si le scan n'a rien pu vérifier (ADR 0033).
- `govulncheck` : échec si le code du serveur appelle une fonction vulnérable (ADR 0001).
- Les deux comptent dans les checks obligatoires de `main` : `Server: CI`, `Web: CI`, `Mobile: CI`.

## 6. Vérification

- Les lockfiles du produit passent : 558 paquets npm, 76 paquets Dart et les 2 de Swagger UI lus, aucune faille connue
  au 29/12/2026. Le nombre de paquets lus est dans le log du job : il distingue un scan propre d'un scan vide.
- `.github/scripts/check-dependencies.test.sh` rejoue 17 cas sans réseau : juste sous le seuil, au seuil, sans score,
  réseau coupé, aucun paquet lu, rapport illisible. La CI le lance avant chaque scan.
- Une faille acceptée dans `osv-scanner.toml` ne bloque plus ; passé sa date de fin, elle bloque de nouveau.

## 7. Limites

- Seules les failles **publiées** sont vues, et seulement dans les paquets des lockfiles : ni les bibliothèques Android
  tirées par Gradle, ni les images Docker, ni les actions GitHub.
- OSV-Scanner ne dit pas si notre code appelle la fonction vulnérable. `govulncheck` le dit, pour le Go seulement.
- Une faille moyenne ou faible n'arrête personne : il faut lire les avertissements.
