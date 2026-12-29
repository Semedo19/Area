# Features additionnelles : où observer chaque critère

État au 29/12/2026, sur `main` (`9be1da3`). Cette page donne, pour chaque critère d'acceptation des features retenues,
l'endroit où l'observer. Les critères viennent de `docs/subject/project/area-additional_features.pdf`, la sélection et
ses raisons de [`planning/moscow-features.md`](../../planning/moscow-features.md).

Une feature ne rapporte ses points que si **tous** ses critères s'observent. Un critère « à faire » porte donc le
ticket qui le livrera, et l'endroit prévu.

- **fait** : observable aujourd'hui, par la commande, la page ou le test cité ;
- **en partie** : une partie seulement est observable, le reste est nommé ;
- **à faire** : rien à montrer encore.

Une feature qui a sa propre page (`docs/features/<ID>.md`, ou `docs/security/<ID>.md` pour la sécurité) y détaille ses
critères. Cette page n'en garde alors que le bilan et le lien, pour ne pas écrire deux fois la même chose.

## 1. Bilan

| Feature | Points | Porteur | Fait | En partie | À faire | Détail |
| ------- | :----: | ------- | :--: | :-------: | :-----: | ------ |
| ENG-ADR | 1 | Guillaume | 4 | | 1 | [page](../features/ENG-ADR.md) : reste la répétition (#120) |
| ENG-ASYNC | 3 | Thiago | 4 | 1 | | §2 |
| ENG-EXT | 2 | Orion | 4 | | 1 | §3 |
| SEC-CRYPTO | 2 | Orion | 6 | | | [note de preuve](../security/SEC-CRYPTO.md) : reste à écrire ses limites (#108) |
| SEC-DEPS | 1 | Thiago | | 3 | 2 | §4 |
| SYS-HEALTH | 1 | Guillaume | 5 | | | [page](../features/SYS-HEALTH.md) : `oidc` demande un client Google configuré |
| SYS-SECRETS | 1 | Lucas | 5 | | | §5 |
| SEC-GDPR | 2 | Orion | | 1 | 5 | §6 |
| ENG-ADMIN | 2 | Guillaume | | | 4 | §7 |
| SYS-BACKUP | 2 | Lucas | | 1 | 4 | §8 |

Les sept premières sont les Must (11 points), les trois dernières les Should (6 points). Le seuil du sujet est de
8 points.

Les tests cités se lancent depuis `server/`, après `go generate ./...`. Ceux de `internal/database` demandent une base
([modèle de persistance](persistence-model.md), §8).

## 2. ENG-ASYNC : exécution asynchrone

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| L'exécution continue hors de la requête qui la déclenche, qui répond avant la fin du travail | [Moteur](engine.md), §2 : le planificateur crée les runs, le worker les exécute, dans deux services du compose. Aucune requête d'un client n'exécute un nœud | fait |
| Une file existante porte le travail en attente, choix justifié | River dans PostgreSQL : ADR 0010, « Options envisagées ». `SELECT state, count(*) FROM river_job GROUP BY state` ([moteur](engine.md), §9) | fait |
| Un worker séparé peut être arrêté, du travail mis en file, puis relancé sans perte | `docker compose stop worker`, un nouvel élément : le run reste `queued` dans l'historique. `docker compose start worker` : il s'exécute. Montré par le PoC de l'ADR 0010 (20 runs, 0 perdu) et `TestWorkerExecutesTheQueuedRuns`. Manquent la démonstration sur le produit et le rattrapage d'un run dont le worker est tué au dernier essai (#91) | en partie |
| Les attentes des services tiers sont bornées par des délais documentés | [Moteur](engine.md), §7 ; `go test ./internal/outbound ./internal/config` | fait |
| La capacité du worker se change par configuration | `WORKER_MAX_RUNS` dans `.env`, puis `docker compose up -d worker` : la ligne `worker started` du journal donne `max_runs`. `TestWorkerRunsAtMostMaxRunsAtOnce` | fait |

Page à venir : `docs/features/ENG-ASYNC.md` (#92).

## 3. ENG-EXT : connecteurs extensibles

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Les nœuds respectent une interface commune et documentée, validation et exécution comprises | `server/internal/node/node.go` (`Node`, `Action`, `Reaction`), expliquée dans `server/internal/node/doc.go` | fait |
| Les types s'enregistrent au démarrage, isolés de l'exécution, sans chargement dynamique | `connectors.NewRegistry` (`server/internal/connectors/catalog.go`) ; `go test ./internal/node -run Registry` | fait |
| Ajouter le dernier type n'a pas changé le moteur : son commit ne touche que le nœud et son enregistrement | `git show --stat fdd7766` (`gmail.send_email`) : le nœud, son test, son service, l'instantané de `about.json`, le README, et une ligne de `catalog.go` pour refuser un accord partiel de Google. Aucun fichier du moteur, voir la commande ci-dessous. À refaire sur le dernier type ajouté avant la soutenance (#110) | fait |
| `HOWTOCONTRIBUTE.md` contient une procédure reproductible, suivie en soutenance pour ajouter un nœud trivial | `HOWTOCONTRIBUTE.md` à la racine (#109, en relecture) ; répétition de l'ajout en direct (#110) | à faire |
| Une nouvelle Action ou REAction apparaît dans `about.json`, sans second catalogue ni changement de forme | `GET /api/about.json`, construit depuis le registre (ADR 0012) ; `go test ./internal/catalogue -run TestBuildShowsANewNodeTypeWithNothingElse`. La CI refuse une rupture non déclarée (`TestAboutHasNoUndeclaredBreak`) | fait |

Fichiers du moteur touchés par la PR qui a ajouté `gmail.send_email`. La commande ne doit rien afficher :

```bash
git diff --name-only 6806f8e^1 6806f8e -- server/internal/{node,keypath,scheduler,worker,jobs,workflows,catalogue}
```

Page à venir : `docs/features/ENG-EXT.md` (#110).

## 4. SEC-DEPS : scan des dépendances

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Un scan automatique à chaque contribution, sur le serveur et les deux clients | serveur seulement : job « Known vulnerabilities » de `.github/workflows/server.yml` (`govulncheck`), sur chaque PR qui touche le serveur. Web et mobile : #78 | en partie |
| Un seuil de gravité annoncé bloque la contribution | serveur : le job échoue si le code appelle une fonction vulnérable, quelle que soit sa gravité, et fait échouer le check « Server: CI ». Seuil des clients et démonstration : #78 | en partie |
| Le rapport actuel est accessible, le finding ouvert le plus grave est expliqué | `docs/security/SEC-DEPS.md` (#105, #106) | à faire |
| Les findings acceptés ont une raison et des mesures compensatoires | `docs/security/SEC-DEPS.md` (#105, #106) | à faire |
| Le groupe explique comment une nouvelle vulnérabilité lui parvient | serveur : le même job tourne chaque lundi sur `main`, même sans PR. Explication pour les trois zones : #105 | en partie |

## 5. SYS-SECRETS : gestion des secrets

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Le scan des secrets, contenu et historique, est propre | workflow « Secrets scan » (`.github/workflows/secrets.yml`) : TruffleHog sur tout l'historique, à chaque PR et sur `main`, puis recherche d'un fichier `.env` dans l'historique. Vert sur `9be1da3`. Les chemins écartés, avec leur raison : `.github/trufflehog-exclude-paths.txt` | fait |
| `.env.example` est complet, chaque variable décrite, avec une valeur sans danger | `.env.example` ; `deploy/check-env-example.sh` compare ses variables à celles du compose (47 au 29/12) | fait |
| Un clone frais, configuré depuis l'exemple, démarre le produit | README, « Lancer le produit » ; workflow « Fresh clone » (`.github/workflows/fresh-clone.yml`), sans l'APK, que la CI mobile construit | fait |
| Les secrets arrivent par l'environnement ou l'orchestrateur, jamais par un fichier commité ou une image | `compose.yaml` : `environment` pour les services, `secrets` de build pour la clé de l'APK ; `server/Dockerfile` : l'image finale ne reçoit que le binaire | fait |
| Aucun secret dans les logs, l'évaluateur cherche dans un run complet | après un run, `deploy/check-secret-logs.sh` (README). La CI le lance sur un parcours de compte, sans workflow ; `TestNoTokenInTheLogsOfARun` couvre un run complet ([SEC-CRYPTO](../security/SEC-CRYPTO.md), §6.7) | fait |

Page à venir : `docs/features/SYS-SECRETS.md` (#104).

## 6. SEC-GDPR : données personnelles

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Un inventaire commité relie chaque donnée personnelle à sa finalité, son lieu et sa durée | `docs/security/SEC-GDPR.md` (#126). Les tables sont décrites dans [le modèle de persistance](persistence-model.md) | à faire |
| Un utilisateur connecté exporte ses données depuis le web, dans un fichier lisible par une machine | client web (#127) | à faire |
| La suppression du compte ne laisse que ce qui est documenté | en base, la suppression d'un compte emporte tout ce qui lui appartient ([modèle de persistance](persistence-model.md), §4). Aucune opération de l'API ne la déclenche encore (#128) | en partie |
| La suppression du compte révoque ou détruit les jetons délégués | #128 | à faire |
| La durée de conservation des runs est annoncée et appliquée | rien ne purge les runs aujourd'hui (#129) | à faire |
| Le sort des sauvegardes après une suppression est documenté | `docs/security/SEC-GDPR.md` (#129), avec SYS-BACKUP | à faire |

## 7. ENG-ADMIN : zone d'administration

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Un rôle administrateur protège la zone, un utilisateur normal est refusé | API et client web (#130) | à faire |
| Un administrateur inspecte et désactive utilisateurs et services, avec effet sur la connexion et les AREA | API et client web (#131) | à faire |
| Un administrateur inspecte les AREA sans voir de jeton | API et client web (#132). Le rôle PostgreSQL de l'API ne peut déjà pas lire les jetons (`TestLinkSchemaKeepsTheTokensToTheConnectors`) | à faire |
| Les actions d'administration sont journalisées, avec l'acteur et la date | journal d'audit (#132) | à faire |
| La zone renvoie aux traces d'exécution au lieu de les copier, si SYS-OBS est aussi choisie | SYS-OBS n'est pas retenue | sans objet |

Page à venir : `docs/features/ENG-ADMIN.md` (#133). Cette feature est la première sacrifiée si les heures manquent.

## 8. SYS-BACKUP : sauvegarde et restauration

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Des sauvegardes horodatées et planifiées, hors du conteneur de la base | compose (#123) | à faire |
| Une seule commande documentée restaure une sauvegarde | #124 | à faire |
| L'évaluateur détruit des données et voit la restauration réussir | #124 | à faire |
| La perte maximale est annoncée, et découle du planning | `docs/features/SYS-BACKUP.md` (#125) | à faire |
| Les jetons des sauvegardes sont chiffrés, ou leur protection est documentée | un dump ne contient que des jetons chiffrés ([SEC-CRYPTO](../security/SEC-CRYPTO.md), §6.2). À revérifier sur une vraie sauvegarde (#125) | en partie |
