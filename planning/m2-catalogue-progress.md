# Avancement du catalogue à M2

État au 14/12/2026, sur `main` (commit `7ecc33f`). Ce document répond à l'exigence de M2 du sujet
(`area-project.pdf`, « Milestone 2 - Minimum Viable Product ») : un progrès **observable** sur au moins un tiers des points du catalogue
retenus. Pour chaque critère d'acceptation déclaré observable, il dit où le voir ou comment le rejouer.

Sélection et porteurs : `planning/moscow-features.md` de `main` (révisée et gelée le 14/12). Critères :
`docs/subject/project/area-additional_features.pdf`.

## 1. Le seuil

- Points retenus : 17 (Must 11, Should 6, Could 0).
- Un tiers : 17 / 3 ≈ 5,7, donc **6 points** au moins doivent montrer un progrès observable.
- Progrès ne veut pas dire livré : une feature ne rapporte ses points à M3 que si **tous** ses critères
  s'observent. Ce document ne revendique aucune feature comme livrée.

## 2. Bilan

Une feature est comptée « en progrès » quand au moins un de ses critères s'observe déjà dans le produit, la CI ou
la doc committée.

| Feature | Points | Porteur | Case | Critères observables | État | Reste (issues) |
|---|---|---|---|---|---|---|
| ENG-ASYNC | 3 | Thiago | Must | 4 sur 5 | en progrès | arrêt du worker sans perte (#91), page de la feature (#92) |
| ENG-EXT | 2 | Orion | Must | 4 sur 5 | en progrès | `HOWTOCONTRIBUTE.md` (#109), répétition de l'ajout en direct (#110) |
| ENG-ADR | 1 | Guillaume | Must | 3 sur 5 | en progrès | statuts à jour (#114), répétition des options rejetées (#120) |
| SEC-DEPS | 1 | Thiago | Must | 1 sur 5, partiel | en progrès | clients web et mobile, seuil, rapport (#78, #105, #106) |
| SYS-SECRETS | 1 | Lucas | Must | 2 sur 5 | en progrès | scan de l'historique (#76), clone frais et logs d'un run (#103), page (#104) |
| SYS-HEALTH | 1 | Guillaume | Must | 0 | pas commencée | #67, #102 |
| SEC-CRYPTO | 2 | Orion | Must | 0 | pas commencée | #74, #75, #107, #108 |
| SEC-GDPR | 2 | Orion | Should | 0 | pas commencée | #126 à #129 |
| SYS-BACKUP | 2 | Lucas | Should | 0 | pas commencée | #123 à #125 |
| ENG-ADMIN | 2 | Guillaume | Should | 0 | pas commencée | #130 à #133 |

**Résultat : 8 points sur 17 en progrès (47 %), au-dessus du tiers (6 points).** Les trois features les plus
avancées, ENG-ASYNC, ENG-EXT et ENG-ADR, font à elles seules 6 points.

Les cinq features sans progrès observable sont planifiées à M3 (`planning/board-project.md`, section 8).
Parmi elles, deux Must : SYS-HEALTH et SEC-CRYPTO.

## 3. Détail, critère par critère

Légende : ✅ observable aujourd'hui ; 🟡 en partie ; ❌ pas encore.

Les tests cités se lancent depuis `server/`, après `go generate ./...` (README, « Serveur »).

### ENG-ASYNC — Asynchronous execution (3 points, Thiago)

| Critère | État | Où l'observer |
|---|---|---|
| L'exécution continue hors de la requête qui l'a déclenchée | ✅ | Aucune requête HTTP n'exécute de workflow : le planificateur (`scheduler`) détecte l'élément, crée le run et sa tâche River ; le worker (`worker`) l'exécute. ADR 0010 ; `server/internal/scheduler/`, `server/internal/worker/` ; deux services séparés dans `compose.yaml` |
| Une file existante porte le travail, choix justifié | ✅ | River dans PostgreSQL, choisie dans l'ADR 0010 (« Options envisagées », « File de travail ») ; migrations River dans `server/migrations/` (ADR 0017) |
| Worker séparé, arrêté puis relancé sans perte | 🟡 | Le worker est un service à part et les tâches restent en base pendant son arrêt. La démonstration (arrêt, mise en file, relance) et le rattrapage des runs coupés (`worker_lost`) restent à faire : #91 |
| Attentes des tiers bornées par des délais documentés | ✅ | README, variables `OUTBOUND_*` (15 s au plus par appel) ; REAction coupée à 12 s, worker qui attend 30 s (ADR 0022) ; essai d'un run limité à 5 min (`jobs.RunTimeout`). Tests : `go test ./internal/outbound -run 'Timeout'` |
| Capacité réglée par configuration | ✅ | `WORKER_MAX_RUNS` (README, tableau des variables ; `.env.example`) : changer la valeur et relancer le service `worker` |

### ENG-EXT — Extensible connectors (2 points, Orion)

| Critère | État | Où l'observer |
|---|---|---|
| Interface commune documentée, validation et exécution | ✅ | `server/internal/node/node.go` : `Node` (`Spec`, `Validate`), `Action` (`Poll`), `Reaction` (`Execute`) |
| Types enregistrés au démarrage, isolés de l'exécution, sans chargement dynamique | ✅ | `connectors.NewRegistry` (`server/internal/connectors/catalog.go`) liste les services à la compilation ; le registre n'est plus modifié ensuite. Tests : `go test ./internal/node -run 'Registry'` |
| Le commit du dernier type de nœud ne touche que lui et son enregistrement | ✅ à ce jour | `git show --stat 11897f6` (REAction « commenter une issue » GitHub) : le nœud, son test et une ligne d'enregistrement dans `github.go`, aucun fichier du moteur. À revérifier sur le dernier type ajouté avant M3 |
| `HOWTOCONTRIBUTE.md` reproductible, nœud trivial ajouté en soutenance | ❌ | #109, #110 |
| Une nouvelle Action ou REAction apparaît dans `about.json` sans second catalogue ni changement de forme | ✅ | `GET /api/about.json`, construit depuis le registre (`server/internal/catalogue`, ADR 0012). Test : `go test ./internal/catalogue -run TestBuildShowsANewNodeTypeWithNothingElse` ; ruptures refusées par la CI (`TestAboutHasNoUndeclaredBreak`) |

### ENG-ADR — Architecture decision records (1 point, Guillaume)

| Critère | État | Où l'observer |
|---|---|---|
| Au moins trois ADR significatifs, dont un sur le moteur, chacun dit pourquoi il mérite un ADR | ✅ | 24 ADR dans `docs/adr/`, tous avec le champ « Pourquoi un ADR ». Moteur : ADR 0007 (modèle de workflow), 0010 (exécution des hooks), 0013 (échec d'un nœud) |
| Contexte, vraies alternatives, décision, conséquences acceptées | ✅ | Les 24 ont les sections « Contexte », « Options envisagées », « Décision », « Conséquences » |
| Alternatives rejetées pour ce projet, pas dans l'absolu | ✅ | Règle de rédaction de l'équipe ; relue sur chaque ADR à sa PR. Relecture d'ensemble dans #114 |
| Datés, avec un statut ; décisions remplacées reliées | 🟡 | Tous datés, et les renvois entre ADR sont faits (#185). Mais les 24 portent encore le statut « Proposé » alors qu'ils sont décidés : #114 |
| Tout membre décrit le produit sous une option rejetée | ❌ | Répétition prévue : #120 |

### SEC-DEPS — Dependency scanning (1 point, Thiago)

| Critère | État | Où l'observer |
|---|---|---|
| Scan automatique sur chaque contribution, serveur et deux clients | 🟡 | Serveur seulement : `govulncheck` dans `.github/workflows/server.yml`, à chaque PR qui touche le serveur et chaque lundi sur `main`. Web et mobile : #78 |
| Un seuil de gravité bloque la contribution | 🟡 | Côté serveur, `govulncheck` fait échouer le job quand le code appelle une fonction vulnérable. Seuil de gravité à énoncer et à étendre aux clients : #78 |
| Rapport accessible, finding le plus grave expliqué | ❌ | #105 |
| Findings acceptés justifiés | ❌ | #105 |
| Veille des nouvelles vulnérabilités expliquée | 🟡 | Le scan hebdomadaire du serveur la couvre côté Go ; à documenter pour les trois zones : #105, #106 |

SEC-DEPS n'a ici qu'un critère partiel par zone : elle est comptée en progrès, mais c'est la plus fragile des
cinq.

### SYS-SECRETS — Secrets management (1 point, Lucas)

| Critère | État | Où l'observer |
|---|---|---|
| Scan des secrets du contenu et de l'historique propre | ❌ | #76 |
| `.env.example` complet, chaque variable décrite, valeurs factices | ✅ | `.env.example` (#31), repris par le tableau des variables du README |
| Un clone frais configuré depuis l'exemple démarre le produit | 🟡 | Procédure du README (`cp .env.example .env`, remplacer chaque valeur, `docker compose up -d --wait`). Démonstration à faire : #103 |
| Secrets passés par l'environnement, jamais par des fichiers committés ou des images | ✅ | `compose.yaml` lit les secrets dans `.env`, non versionné ; la clé de signature de l'APK passe par un secret de build du compose |
| Aucun secret dans les logs d'un run complet | 🟡 | Les clés sensibles sont masquées par `server/internal/logging` et `secret.Value` (ADR 0015). La recherche dans les logs d'un run complet reste à faire : #103 |

## 4. Limites de ce bilan

- Les états viennent de `main` au 14/12 et des issues du dépôt `Semedo19/Area`. Une case ✅ est une affirmation que
  l'évaluateur peut demander de rejouer : chaque porteur doit savoir la montrer pour sa feature.
- Les critères « en démonstration » (arrêt du worker, clone frais, ajout d'un nœud en direct) ne comptent qu'une
  fois rejoués devant quelqu'un ; ils sont notés 🟡 ou ❌ tant que ce n'est pas fait.
- Deux Must n'ont aucun progrès observable, SYS-HEALTH et SEC-CRYPTO. Le seuil D ≥ 8 dépend de toutes les Must
  (11 points, 8 sans ENG-ASYNC) : un retard sur l'une d'elles se voit d'abord ici.
- Les pages par feature (`docs/features/<ID>.md`, une issue chacune) prendront le relais de ce document à M3 ; il
  reste un instantané de M2.
