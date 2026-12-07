# 0016. Pilote PostgreSQL, outil de migration et lancement des migrations

- **Statut :** Proposé
- **Date :** 2026-12-07
- **Décideurs :** Thiago (base de données, proposition), à valider par Guillaume (ADR 0011) et Orion (ADR 0015)
- **Pourquoi un ADR :** chaque service ouvre ses connexions avec ce pilote, et chaque PR qui touche au schéma écrit
  ses migrations dans le format de cet outil. En changer plus tard voudrait dire réécrire toutes les migrations et
  reprendre la table de version de chaque base existante.
- **Relations :** cet ADR **précise l'ADR 0002** (pilote et outil laissés à choisir), **l'ADR 0011** (`cmd/migrate`,
  laissé comme piste) et **l'ADR 0014** (outil, lancement, import des migrations de River, renvoyés à #29). Il lit sa
  configuration selon **l'ADR 0015** (#161).

## Contexte

- Le serveur est un module Go à quatre exécutables (ADR 0005, 0011), sur une base PostgreSQL 17 partagée (ADR 0002).
- Les migrations sont dans `server/migrations/` et incluses dans le binaire par `//go:embed` (ADR 0011).
- Elles passent par le rôle `area_migrator`, seul à pouvoir créer des tables. Chaque migration qui crée une table
  donne elle-même ses droits aux services (ADR 0014).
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
| **goose v3** | SQL envoyé tel quel ; migration et version écrites dans une même transaction ; une ligne par migration appliquée, avec sa date ; verrou PostgreSQL contre deux lancements simultanés | passe par `database/sql` ; verrou à activer (`WithSessionLocker`) ; le module déclare des pilotes pour une quinzaine de bases, qui allongent `go.sum` |
| tern v2 | natif pgx ; transaction par migration ; verrou toujours actif | chaque fichier passe par `text/template` : un `{{ … }}` dans le SQL, même en commentaire, est interprété et bloque le démarrage ; un seul numéro de version en base, sans historique |
| golang-migrate v4 | le plus répandu | la version est écrite à part du fichier : après un échec, la base reste marquée *dirty* et il faut `migrate force` à la main |

**Lancement au démarrage**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Conteneur `migrate` qui s'arrête une fois fini** (`cmd/migrate`) | seul à connaître le mot de passe d'`area_migrator` ; les services attendent sa réussite | un service de plus dans le compose et une image à construire |
| L'API migre à son démarrage | rien de plus à lancer | l'API reçoit les droits d'`area_migrator` et peut créer ou modifier des tables : contraire à l'ADR 0014 |
| Chaque service migre à son démarrage | aucun ordre à gérer | les quatre services auraient les droits d'`area_migrator`, et migreraient en même temps |

**Migrations de River**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **SQL de `river migrate-get` copié dans nos migrations** | un seul système de version ; les `GRANT` dans le même fichier que la table (ADR 0014) | à refaire à chaque version de River qui change son schéma |
| Bibliothèque `rivermigrate` appelée par `cmd/migrate` | rien à copier ; les mises à jour de River suivent seules | deux tables de version ; les `GRANT` dans une migration à part, à jouer après celles de River |
| Question reportée à #45 | moins de travail dans #29 | la question de l'ADR 0014 resterait ouverte |

## Décision

> Les services se connectent avec **`pgx` v5 et `pgxpool`**. Les migrations sont écrites pour **goose v3** et jouées
> par **`cmd/migrate`**, un conteneur lancé avec `area_migrator` qui s'arrête une fois fini. Les services ne
> démarrent qu'après sa réussite. Les migrations de River sont **copiées depuis `river migrate-get`** dans les nôtres.

Mise en œuvre :

- **fichiers** : `server/migrations/NNNNN_<slug>.sql`, numérotés à la suite (`goose create -s`), avec une section
  `-- +goose Up`. Une fonction ou un bloc `DO $$ … $$`, qui contient des `;`, est entouré de
  `-- +goose StatementBegin` et `-- +goose StatementEnd`. Une migration mergée ne se modifie jamais ; en cas de
  collision de numéro, la PR la plus récente renumérote la sienne au rebase ;
- **`cmd/migrate`** : ouvre `database/sql` par l'adaptateur `pgx/v5/stdlib`, puis
  `goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(…))` et `Up`. Il sort avec le
  code 0 si tout est appliqué, 1 sinon ;
- **configuration** : l'adresse de la base est lue par `config.Load` (ADR 0015) dans `DATABASE_URL`, comme
  `secret.Value`. Le compose la construit avec `DB_MIGRATOR_PASSWORD` pour `migrate`, et avec le mot de passe du rôle
  de chaque service pour les autres. Aucun log ne contient l'adresse ;
- **compose** : le service `migrate` dépend de `db` (`service_healthy`), ne redémarre pas, et les quatre services en
  dépendent avec `condition: service_completed_successfully`. Son image vient de #34 ;
- **table de version** : `goose_db_version`, propriété d'`area_migrator`. Aucun service n'y reçoit de droit ;
- **River** : `river migrate-get --version N --up` pour chaque version de River sauf la 1 (sa propre table de
  version, inutile ici), **un fichier goose par version de River**, pour que chacune garde sa transaction. La version
  de River est notée en tête de chaque fichier. Les fichiers et leurs `GRANT` rôle par rôle sont écrits par #45, qui
  ajoute River, selon le tableau de l'ADR 0010 et la règle de l'ADR 0014 (`USAGE` sur les séquences de `river_job`
  et `river_notification` compris).

Options écartées, pour ce projet :

- **`lib/pq`** : il faudrait pgx de toute façon pour River ; deux pilotes pour une base, c'est deux façons de
  configurer et de tester les connexions ;
- **tern** : le plus cohérent avec pgx, mais ses modèles réservent la syntaxe `{{ }}`, celle de nos key paths. Un
  commentaire ou une donnée de test qui en contient empêcherait le serveur de démarrer ;
- **golang-migrate** : un échec demande une réparation à la main, que nous voulons éviter au démarrage d'un
  `docker compose up` ;
- **migrations jouées par l'API ou par chaque service** : ils recevraient les droits d'`area_migrator`, que l'ADR 0014
  réserve aux migrations ;
- **`rivermigrate`** : il éviterait la copie, mais nous aurions deux systèmes de version, et les droits sur les tables
  de River seraient écrits ailleurs que leur création ;
- **report à #45** : la méthode d'import se décide ici, avec l'outil ; seuls les fichiers et leurs droits attendent
  River.

## Preuve

À compléter avec la PR de #29. Les tests tournent sur le compose de #28, avec des migrations d'essai, et leurs
commandes et sorties seront dans `spikes/db-migrations/POC.md`, à rejouer telles quelles :

| Test | Résultat attendu | Résultat |
| ---- | ---------------- | -------- |
| `migrate` sur une base vide | migrations appliquées, code 0 | |
| `migrate` relancé | rien d'appliqué, code 0 | |
| migration dont la 2e instruction échoue | rien de la migration appliqué, version inchangée, code 1 | |
| deux `migrate` lancés en même temps | le second attend le premier, aucun échec | |
| `migrate` lancé avec `area_api` | refusé par PostgreSQL | |
| commentaire `{{ trigger.subject }}` dans une migration | appliquée sans erreur | |
| `docker compose up` avec une migration fautive | `migrate` échoue, les services ne démarrent pas | |

## Conséquences

- **Positives :**
  - une migration échoue en entier ou réussit en entier : rien à réparer à la main, le lancement suivant reprend ;
  - aucun service ne démarre sur un schéma en retard, et seul `migrate` peut changer le schéma ;
  - le SQL des migrations est relu tel qu'il sera joué, et les droits des tables de River sont dans le même diff que
    leur création.
- **Négatives :**
  - **deux façons d'ouvrir une connexion** : `pgxpool` dans les services, `database/sql` dans `cmd/migrate`. Nous
    l'acceptons parce que seul `cmd/migrate` utilise `database/sql`, en une dizaine de lignes ;
  - **le SQL de River est copié** : une montée de version de River qui change son schéma oublie la migration si
    personne ne relit ses notes de version. Rien ne le détecte automatiquement, en attendant un test qui compare nos
    fichiers à `river migrate-get` ;
  - **le mot de passe est dans une URL** : un caractère comme `@` ou `/` doit y être encodé. `.env.example` propose
    des mots de passe sans caractère spécial, et le README le signale ;
  - **un conteneur de plus** au démarrage, et quelques secondes avant que les services se lancent ;
  - **`go.sum` plus long** à cause des pilotes que déclare goose sans que nous les compilions : SEC-DEPS peut en
    signaler, à trier.
- **Neutres :**
  - les migrations de retour (`-- +goose Down`) ne sont pas exigées : en cas d'erreur sur une base partagée, nous
    écrivons une nouvelle migration.
