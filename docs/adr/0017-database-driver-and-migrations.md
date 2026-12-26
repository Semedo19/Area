# 0017. Pilote PostgreSQL, outil de migration et lancement des migrations

- **Statut :** Accepté le 2026-12-08 (#162)
- **Date :** 2026-12-07
- **Décideurs :** Thiago (base de données, proposition), à valider par Guillaume (ADR 0011) et Orion (ADR 0015)
- **Pourquoi un ADR :** chaque service ouvre ses connexions avec ce pilote, et chaque PR qui touche au schéma écrit
  ses migrations dans le format de cet outil. En changer plus tard voudrait dire réécrire toutes les migrations et
  reprendre la table de version de chaque base existante.
- **Relations :** cet ADR **précise l'ADR 0002** (pilote et outil laissés à choisir), **l'ADR 0011** (`cmd/migrate`,
  laissé comme piste) et **l'ADR 0014** (outil, lancement, import des migrations de River, renvoyés à #29). Il
  **complète l'ADR 0015** (#161) avec les variables de la base, et **corrige le tableau des droits de l'ADR 0010**
  pour les tâches River.

## Contexte

- Le serveur est un module Go à quatre services (ADR 0005, 0011), sur une base PostgreSQL 17 partagée (ADR 0002).
  `cmd/migrate` en serait un cinquième exécutable, qui ne sert aucune requête.
- Les migrations sont dans `server/migrations/` et incluses dans le binaire par `//go:embed` (ADR 0011).
- Elles passent par le rôle `area_migrator`, seul à pouvoir créer des tables. Chaque migration qui crée une table
  donne elle-même ses droits aux services (ADR 0014).
- La configuration est lue dans l'environnement par `config.Load`, et une valeur secrète est un `secret.Value`, jamais
  affiché (ADR 0015).
- La file de travail est River (ADR 0010). Ses workers ne tournent qu'avec le pilote `riverpgxv5`, donc pgx v5.
  River fournit ses propres migrations, qui créent `river_job`, `river_leader`, `river_queue`, `river_client`,
  `river_client_queue` et `river_notification` (v0.51.2).
- Tout le produit se lance par `docker compose up` (sujet). Les services ne doivent pas démarrer sur un schéma en
  retard.
- Les paramètres des nœuds contiennent des key paths écrits `{{ trigger.subject }}` (ADR 0007).
- Personne dans l'équipe n'a utilisé d'outil de migration en Go.

## Options envisagées

**Pilote**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`pgx` v5, avec `pgxpool`** | pilote natif, pool de connexions fourni ; celui qu'exige River | API propre à pgx ; un outil écrit pour `database/sql` passe par son adaptateur `pgx/v5/stdlib` |
| `database/sql` avec `lib/pq` | interface standard de Go | `lib/pq` n'évolue plus ; River demanderait quand même pgx : deux pilotes dans le serveur |

**Outil de migration**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **goose v3** | SQL sans moteur de modèle ; migration et version écrites dans une même transaction ; une ligne par migration appliquée, avec sa date ; verrou PostgreSQL contre deux lancements simultanés | passe par `database/sql` ; verrou à activer (`WithSessionLocker`) ; découpe le fichier aux `;` de fin de ligne, d'où des annotations autour des fonctions et des blocs `DO` ; ne retient que le numéro d'une migration, pas son contenu : une migration modifiée après coup passe inaperçue |
| tern v2 | natif pgx : une seule façon d'ouvrir une connexion ; transaction par migration ; verrou toujours actif | chaque fichier passe par `text/template` : un `{{ … }}` dans le SQL, même en commentaire, doit être échappé (`{{"{{"}}`), sinon la migration échoue ; un seul numéro de version en base, sans historique |
| golang-migrate v4 | le plus répandu | la version est écrite à part du fichier : après un échec, la base reste marquée *dirty* et il faut `migrate force` à la main |

**Configuration de la connexion**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| `DATABASE_URL`, une URL complète | une seule variable | un mot de passe avec `@` ou `/` doit être encodé dans l'URL ; l'URL entière devient un secret |
| Variables `PG*` lues directement par pgx | rien à écrire | passent à côté de `config.Load` et de `secret.Value` : contredit l'ADR 0015 |
| **Variables séparées `DB_*`, lues par `config.Load`** | aucun encodage ; seul le mot de passe est un secret | cinq variables par service au lieu d'une |

**Lancement au démarrage**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Conteneur `migrate` qui s'arrête une fois fini** (`cmd/migrate`) | seul à connaître le mot de passe d'`area_migrator` ; les services attendent sa réussite | un service de plus dans le compose |
| L'API migre à son démarrage | rien de plus à lancer | l'API reçoit les droits d'`area_migrator` et peut créer ou modifier des tables : contraire à l'ADR 0014 |
| Chaque service migre à son démarrage | aucun ordre à gérer | les quatre services auraient les droits d'`area_migrator`, et migreraient en même temps |

**Migrations de River**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **SQL de `river migrate-get` repris dans nos migrations** | un seul système de version ; les `GRANT` dans le même fichier que la table (ADR 0014) | à refaire à chaque version de River qui change son schéma ; annotations goose à ajouter |
| Bibliothèque `rivermigrate` appelée par `cmd/migrate` | rien à copier ; les mises à jour de River suivent seules | deux tables de version ; les `GRANT` dans une migration à part, à jouer après celles de River |
| Question reportée à #45 | moins de travail dans #29 | la question de l'ADR 0014 resterait ouverte |

## Décision

> Les services se connectent avec **`pgx` v5 et `pgxpool`**, configurés par des **variables `DB_*` séparées**. Les
> migrations sont écrites pour **goose v3** et jouées par **`cmd/migrate`**, un conteneur lancé avec `area_migrator`
> qui s'arrête une fois fini. Les services ne démarrent qu'après sa réussite. Les migrations de River sont **reprises
> de `river migrate-get`** dans les nôtres.

Mise en œuvre :

- **paquet** : `internal/database` ouvre les connexions et joue les migrations. `Migrate` reçoit une
  `pgx.ConnConfig` et le système de fichiers des migrations, et ouvre `database/sql` par `stdlib.OpenDB` ;
- **configuration** : `config.Load` lit `DB_HOST`, `DB_PORT` (5432 par défaut), `DB_NAME`, `DB_USER` et
  `DB_PASSWORD`, ce dernier en `secret.Value`. Les quatre autres n'ont pas de valeur par défaut : absentes, le
  service s'arrête avec une erreur qui nomme la variable sans afficher sa valeur. pgx exige une configuration issue
  de `ParseConfig`, et sa documentation déconseille de modifier l'hôte ou le port après coup (les replis TLS de
  `sslmode=prefer` gardent l'hôte d'origine). Le code assemble donc une chaîne `clé=valeur` **sans le mot de passe**
  (`host=… port=… dbname=… user=…`, apostrophes et barres obliques inverses échappées), et la passe à
  `pgxpool.ParseConfig` pour les services et à `pgx.ParseConfig` pour `cmd/migrate`. Il renseigne ensuite le champ
  `Password` de la configuration obtenue avec la valeur de `DB_PASSWORD`. C'est sans risque : un repli TLS ne garde
  que l'hôte, le port et la configuration TLS, et se connecte avec le mot de passe de la configuration principale.
  La chaîne ne contient donc aucun secret, et le mot de passe n'est jamais échappé.
  `ParseConfig` lit encore les variables `PG*` pour les paramètres absents de la chaîne, dont `PGPASSWORD` et le
  fichier `.pgpass` pour le mot de passe, aussitôt remplacé par `DB_PASSWORD` ; le compose n'en fixe aucune.
  Le compose fixe les variables `DB_*` pour chaque
  service, avec son rôle (`DB_USER: area_api`, `DB_PASSWORD: ${DB_API_PASSWORD}`…) : `.env.example` ne change pas.
  Hors Docker (`go run` avec `compose.dev.yaml`), le README explique quelles variables exporter, avec quel rôle ;
- **fichiers** : `server/migrations/NNNNN_<slug>.sql`, numérotés à la suite (`goose create -s`), avec une section
  `-- +goose Up`. Une fonction ou un bloc `DO $$ … $$`, qui contient des `;`, est entouré de
  `-- +goose StatementBegin` et `-- +goose StatementEnd`. `-- +goose NO TRANSACTION` est interdit, sauf instruction
  que PostgreSQL refuse dans une transaction (`CREATE INDEX CONCURRENTLY`), justifiée dans la PR. `-- +goose ENVSUB`
  reste désactivé : une migration ne lit pas l'environnement ;
- **migrations immuables** : goose ne vérifiant pas le contenu des migrations déjà jouées, une étape de la CI serveur
  (#35) échoue si une PR modifie, renomme ou supprime un fichier déjà présent dans `server/migrations/` sur `main`,
  ou si deux fichiers portent le même numéro. En cas de collision au rebase, la PR la plus récente renumérote la
  sienne ;
- **`cmd/migrate`** : ouvre la base avec `area_migrator`, puis
  `goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(…))` et `Up`. goose ne
  journalise rien (mode verbeux désactivé) ; `cmd/migrate` écrit avec `slog` (ADR 0015) le nombre de migrations
  appliquées, et sort avec le code 0 si tout est appliqué, 1 sinon. Aucune erreur ne contient le mot de passe ;
- **compose** : le service `migrate` dépend de `db` (`service_healthy`), ne redémarre pas, et les quatre services en
  dépendent avec `condition: service_completed_successfully`. Son image est fixée par #34 ;
- **table de version** : `goose_db_version`, propriété d'`area_migrator`. Aucun service n'y reçoit de droit ;
- **River** : `river migrate-get --version N --up` pour chaque version de River sauf la 1 (sa propre table de
  version, inutile ici), **un fichier goose par version de River**, pour que chacune garde sa transaction. Le SQL est
  repris sans changement, avec seulement les annotations goose (`Up`, `StatementBegin` et `StatementEnd`). La version
  de River est notée en tête de chaque fichier. Les fichiers et leurs `GRANT` rôle par rôle sont écrits par #45 ;
- **droits des tâches River** : l'insertion de River renvoie la ligne insérée (`RETURNING`) et met à jour une tâche
  unique déjà présente (`ON CONFLICT … DO UPDATE SET kind = river_job.kind`). Un rôle qui insère des tâches a donc
  besoin de `INSERT` et `SELECT` sur `river_job`, d'`UPDATE` sur sa seule colonne `kind` (droit par colonne, ADR
  0014), que PostgreSQL vérifie à chaque insertion, même sans conflit, plus `USAGE` sur sa séquence, et pas seulement de l'« insertion » du tableau de l'ADR 0010. #45 a vérifié
  cette liste avec les rôles du compose : un `UPDATE` sur toute la table laisserait l'API et le planificateur annuler
  ou terminer n'importe quelle tâche. Coût : ce droit dépend du SQL d'insertion de River, et une version qui changerait
  ce `SET` ferait échouer les insertions. Le test d'insertion de #45 le verrait à la montée de version.

Options écartées, pour ce projet :

- **`lib/pq`** : il faudrait pgx de toute façon pour River ; deux pilotes pour une base, c'est deux façons de
  configurer et de tester les connexions ;
- **tern** : le plus cohérent avec pgx, il nous aurait évité deux façons d'ouvrir une connexion. Mais ses modèles
  réservent `{{ }}`, la syntaxe de nos key paths : chaque migration qui en contient, même en commentaire ou en donnée
  de test, doit l'échapper. L'oubli serait attrapé par les tests, mais c'est une règle de plus à connaître pour chaque
  migration, sans gain qui la compense ;
- **golang-migrate** : un échec demande une réparation à la main, que nous voulons éviter au démarrage d'un
  `docker compose up` ;
- **`DATABASE_URL`** : un mot de passe généré peut contenir des caractères à encoder, et l'URL entière devient un
  secret à masquer ;
- **variables `PG*`** : pgx les lit seul, sans passer par `config.Load` ni `secret.Value` (ADR 0015) ;
- **migrations jouées par l'API ou par chaque service** : ils recevraient les droits d'`area_migrator`, que l'ADR 0014
  réserve aux migrations ;
- **`rivermigrate`** : il éviterait la copie, mais nous aurions deux systèmes de version, et les droits sur les tables
  de River seraient écrits ailleurs que leur création ;
- **report à #45** : la méthode d'import se décide ici, avec l'outil ; seuls les fichiers et leurs droits attendent
  River.

## Preuve

Les preuves sont des tests Go, dans `server/internal/database/migrate_test.go`, avec des migrations d'essai dans
`testdata/`. Chaque test qui applique des migrations travaille dans un schéma vide créé pour lui, puis supprimé. Sans base, les tests sont sautés ;
la CI serveur (#35) leur fournira un conteneur `postgres:17`. Pour les rejouer sur le compose de #28 :

```bash
docker compose -f compose.yaml -f compose.dev.yaml up -d --wait db
export TEST_DATABASE_URL="postgres://area_migrator:<mot de passe>@127.0.0.1:5432/area"
export TEST_API_DATABASE_URL="postgres://area_api:<mot de passe>@127.0.0.1:5432/area"
cd server && go test -count=1 -v ./internal/database
```

Ces URL ne servent qu'aux tests ; les services lisent les variables `DB_*`.

| Test | Résultat attendu | Résultat (2026-12-08) |
| ---- | ---------------- | --------------------- |
| migrations sur un schéma vide, puis relancées | 1 appliquée, puis 0, sans erreur | conforme |
| migration contenant `{{ trigger.subject }}` en commentaire | appliquée sans erreur | conforme |
| migration dont la 2e instruction échoue, lancée deux fois | rien d'appliqué ni de noté, erreur à chaque fois, aucune réparation | conforme |
| deux lancements simultanés d'une migration lente (`pg_sleep(1)`) | une seule application, aucune erreur | conforme ; **sans le verrou**, le même test échoue sur `relation "probe_slow" already exists` |
| migrations lancées avec `area_api` | refusé par PostgreSQL (`42501`) | conforme |
| connexion avec un mauvais mot de passe | erreur sans le mot de passe essayé ni le vrai | conforme |
| `docker compose up --wait` avec `migrate` sorti en code 0 | pas d'échec signalé, services démarrés | conforme (2026-12-09, #34) : code 0, `applied 1`, API démarrée |
| `docker compose up` avec une migration fautive | `migrate` échoue, les services ne démarrent pas | conforme (2026-12-09, #34) : code 1, API restée à l'état `created`, migration annulée |

## Conséquences

- **Positives :**
  - une migration échoue en entier ou réussit en entier : rien à réparer à la main, le lancement suivant reprend ;
  - aucun service ne démarre sur un schéma en retard, et seul `migrate` peut changer le schéma ;
  - le SQL des migrations est relu tel qu'il sera joué, et les droits des tables de River sont dans le même diff que
    leur création ;
  - aucun mot de passe dans une URL ni dans une chaîne de connexion : il passe du `secret.Value` au champ `Password`
    de pgx, sans échappement, et c'est le seul secret de la configuration.
- **Négatives :**
  - **goose ne voit pas une migration modifiée** : seul le numéro compte. Une migration mergée puis corrigée ne serait
    pas rejouée sur les bases existantes, et le schéma divergerait sans erreur. L'étape de CI qui interdit de modifier
    une migration existante (#35) couvre ce risque ; elle reste à écrire ;
  - **renuméroter au rebase casse une base locale** : une migration jouée en local sous un numéro pris ensuite par
    `main` fait croire à goose que la migration de `main` est déjà jouée. La migration renumérotée échoue alors, et
    la seule sortie est `docker compose down -v` ;
  - **deux façons d'ouvrir une connexion** : `pgxpool` dans les services, `database/sql` dans `cmd/migrate`. Nous
    l'acceptons parce que seul `cmd/migrate` utilise `database/sql`, en une dizaine de lignes ;
  - **le SQL de River est repris** : une montée de version de River qui change son schéma oublie la migration si
    personne ne relit ses notes de version. Rien ne le détecte automatiquement, en attendant un test qui compare nos
    fichiers à `river migrate-get`, annotations goose ignorées ;
  - **cinq variables de base par service**, à tenir à jour dans le compose et le README ;
  - **un conteneur de plus** au démarrage, et quelques secondes avant que les services se lancent.
- **Neutres :**
  - goose déclare des pilotes pour d'autres bases, mais aucun n'entre dans notre `go.mod` ni dans le binaire.
    `go.sum` garde en plus les empreintes de `modernc.org/sqlite` et de ses dépendances, qui servent aux tests de
    goose, et `govulncheck` n'analyse que le code appelé ;
  - les migrations de retour (`-- +goose Down`) ne sont pas exigées : en cas d'erreur sur une base partagée, nous
    écrivons une nouvelle migration.
