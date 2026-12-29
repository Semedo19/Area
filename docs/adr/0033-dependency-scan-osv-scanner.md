# 0033. Scan des dépendances : OSV-Scanner pour les clients, seuil bloquant à CVSS 7,0

- **Statut :** Proposé
- **Date :** 2026-12-29
- **Décideurs :** Thiago (proposition et choix, #78), à valider par Guillaume (client web), Lucas (client mobile) et
  Orion (serveur)
- **Pourquoi un ADR :** le seuil décide quelles PR sont bloquées, pour toute l'équipe, et ce que nous acceptons de
  laisser ouvert. SEC-DEPS demande un seuil annoncé, que l'évaluateur peut faire déclencher en direct.
- **Relations :** cet ADR **complète** l'ADR 0004, qui prévoyait OSV-Scanner pour le mobile, et l'ADR 0018, dont la
  dépendance Swagger UI n'était vue par aucun scan. Il ne change pas `govulncheck` (ADR 0001).

## Contexte

- SEC-DEPS demande un scan automatique à chaque contribution, sur le serveur et les deux clients, et un seuil de
  gravité qui bloque.
- Le serveur a déjà `govulncheck` : il bloque quand notre code appelle une fonction vulnérable, sans regarder la
  gravité. Il ne lit que du Go : Swagger UI, un paquet npm embarqué dans l'API, lui échappe.
- Les clients n'avaient aucun scan. Leurs lockfiles contiennent 558 paquets npm, outils de build compris, et 76 paquets
  Dart. Flutter ne fournit pas d'outil d'audit (ADR 0004).
- Au 29/12/2026, OSV-Scanner ne trouve aucune faille connue dans ces trois lockfiles.

## Options envisagées

### Outil

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **OSV-Scanner** pour le web, le mobile et Swagger UI | un seul outil et un seul rapport pour npm et Dart ; exceptions dans un fichier relu en PR, avec une raison et une date de fin | aucun réglage de seuil : un script à nous lit son rapport |
| `npm audit` pour le web, OSV-Scanner pour le mobile | fourni avec npm ; seuil intégré (`--audit-level`) | deux outils et deux rapports ; aucun moyen intégré d'accepter une faille avec sa justification, que SEC-DEPS demande |
| `dependency-review-action` de GitHub | compare avant et après la PR ; seuil intégré | ne voit que ce que la PR ajoute, pas une faille publiée après le merge ; demande une licence payante sur un dépôt privé, comme le dépôt de rendu |

### Seuil

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Haute et critique** (CVSS 7,0 et plus) | bloque ce qui est grave, montre le reste | une faille moyenne peut rester ouverte |
| Moyenne et plus (4,0) | plus strict | les outils de build npm ont souvent des failles moyennes sans effet sur le produit : plus de PR bloquées et d'exceptions à écrire |
| Toute faille connue | aucun script : l'outil échoue de lui-même | la moindre faille faible d'un outil de développement arrête l'équipe |

## Décision

> **OSV-Scanner** lit les lockfiles du web, du mobile et de Swagger UI. Une faille de score **CVSS 7,0 ou plus**, ou
> **sans score**, bloque la PR. En dessous, elle est affichée en avertissement.

- `.github/scripts/check-dependencies.sh` lance le scan et applique le seuil. Un paquet malveillant n'a souvent pas de
  score : rien ne dit alors qu'il est inoffensif, donc il bloque.
- **Un scan qui échoue bloque aussi** : pas de réseau, aucun paquet lu, rapport illisible.
- Le job « Known vulnerabilities » des CI web, mobile et serveur le lance. Il compte dans `Web: CI`, `Mobile: CI` et
  `Server: CI`, déjà obligatoires sur `main`. Il tourne quand une PR touche la zone, à chaque merge sur `main`, et
  seul **chaque lundi**, pour une faille publiée après le dernier merge.
- Le serveur garde la règle de `govulncheck` : toute faille appelée par notre code bloque, quelle que soit sa gravité.
- **Accepter une faille** se fait dans un fichier `osv-scanner.toml` à côté du lockfile, donc par une PR relue, avec
  `id`, `reason` et `effectiveUntil`. Passé cette date, la faille bloque de nouveau.
- L'image d'OSV-Scanner est figée par son empreinte, comme celle de TruffleHog.

## Conséquences

- **Positives :**
  - les dépendances du serveur et des deux clients sont vérifiées à chaque PR qui touche leur zone ;
  - aucune règle de `main` à changer, et aucun compte ni secret de plus.
- **Négatives :**
  - **une PR peut être bloquée par une faille qu'elle n'a pas ajoutée**, publiée depuis dans un paquet déjà présent.
    Elle bloque aussi la copie vers le dépôt de rendu, qui attend une CI verte sur `main`. Il faut alors monter le
    paquet ou accepter la faille dans une PR à part.
  - **une faille moyenne peut rester ouverte** si personne ne lit les avertissements.
  - **OSV-Scanner ne sait pas si notre code appelle la fonction vulnérable** : une faille grave d'un outil de build
    bloque, même sans effet sur le produit.
  - **la CI dépend de l'API publique d'OSV** : si elle est en panne, les PR attendent.
  - **un script à maintenir**, avec ses tests, qui dépend du format JSON d'OSV-Scanner.
  - **des dépendances restent hors du scan** : les bibliothèques Android tirées par Gradle, qui n'ont pas de lockfile,
    les images Docker et les actions GitHub.
- **Neutres :**
  - les montées de version automatiques (Dependabot) restent à décider dans #158.

## Sources

- OSV-Scanner : [codes de sortie](https://google.github.io/osv-scanner/output/),
  [exceptions](https://google.github.io/osv-scanner/configuration/).
- FIRST, [CVSS v3.1](https://www.first.org/cvss/v3.1/specification-document), §5 : « haute » commence à 7,0.
- GitHub, [`dependency-review-action`](https://github.com/actions/dependency-review-action) : licence demandée sur un
  dépôt privé.
