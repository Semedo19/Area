# 0014. Compte des migrations et droits des services en base

- **Statut :** Accepté le 2026-12-07 (#154) ; ses points renvoyés à #29 sont tranchés par l'ADR 0017 (outil, lancement,
  import des migrations de River) ; précisé par l'ADR 0035 : un droit donné sur toute une table s'étend à ses futures
  colonnes, donc l'`INSERT` de l'API sur `user_account` passe colonne par colonne
- **Date :** 2026-12-07
- **Décideurs :** Thiago (base de données, proposition), à valider par Guillaume (ADR 0005) et Orion
- **Pourquoi un ADR :** les ADR 0002 et 0005 fixent le but, un rôle par service limité aux données dont il a besoin,
  mais pas où s'écrivent ses droits, ni qui peut créer une extension. L'ADR 0002 fait passer les migrations par un compte administrateur et prévoit
  `ALTER DEFAULT PRIVILEGES` ; cet ADR revient sur ces deux points. La réponse s'impose à chaque PR qui crée une table.
- **Relations :** cet ADR **modifie l'ADR 0002** (compte des migrations, `ALTER DEFAULT PRIVILEGES` abandonné) et
  **précise l'ADR 0011** (`cmd/migrate` lancé avec `area_migrator`, pas avec le compte administrateur).

## Contexte

- Une base PostgreSQL 17 partagée, un rôle par service : `area_api`, `area_scheduler`, `area_worker`,
  `area_connectors` (ADR 0005). Les droits table par table sont dans l'ADR 0005, modifié par l'ADR 0010, et l'API
  ne doit pas lire les jetons.
- Un script d'init (`deploy/postgres/initdb/50-roles.sh`, #28) crée les rôles au premier démarrage, avant toute table.
- Une table appartient au rôle qui la crée ; les autres rôles n'ont rien sans `GRANT`.
- Le script d'init ne tourne qu'au premier démarrage, quand le volume `pgdata` est vide. Ce qu'on y ajoute ensuite
  n'atteint pas une base existante sans `docker compose down -v`, qui efface les données.
- Une extension (`citext`, `pg_trgm`…) demande le droit `CREATE` sur la base. Depuis PostgreSQL 13, celles marquées
  *trusted* n'exigent pas de superutilisateur. Aucune n'est nécessaire aujourd'hui : `gen_random_uuid()` est intégré.

## Options envisagées

**Compte des migrations**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Superutilisateur de l'image | rien à créer | une migration a tous les droits, rôles et base compris |
| **Rôle dédié `area_migrator`** | possède les tables sans être superutilisateur | un rôle et un mot de passe de plus |

**Droits des services sur les tables**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **`GRANT` dans chaque migration** | droits par table et par colonne ; un oubli donne `permission denied`, jamais trop de droits | une ligne de plus par table, qu'on peut oublier |
| `ALTER DEFAULT PRIVILEGES` dans le script d'init | rien à écrire par table | chaque service lit toutes les tables, jetons compris : contredit l'ADR 0005 |
| Un fichier de droits central, rejoué après les migrations | toute la matrice sur une page ; retirer un droit revient à supprimer une ligne | exception à la règle « une migration ne se rejoue jamais » ; code en plus dans l'exécutable de migration ; deux fichiers par nouvelle table |

**Création des extensions**

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Le script d'init, en superutilisateur | `area_migrator` n'a aucun droit sur la base elle-même | une extension ajoutée plus tard n'atteint pas les bases existantes : `down -v` (données perdues) ou commande à la main ; le schéma ne se reconstruit plus avec les seules migrations |
| **`CREATE` sur la base pour `area_migrator`** | une migration crée l'extension comme une table, et chaque base la reçoit au démarrage suivant | `area_migrator` peut aussi créer des schémas |
| Aucune extension, décision reportée | rien à accorder | la question revient au premier besoin, et `citext` se remplace à la main par un index sur `lower(…)` |

## Décision

> Les migrations passent par **`area_migrator`**, seul rôle qui peut créer dans la base : tables du schéma `public`,
> schémas et extensions *trusted*. **Chaque
> migration qui crée une table donne elle-même** aux services les droits de l'ADR 0005, modifié par l'ADR 0010, par
> colonne quand une donnée doit rester cachée. Rien n'est accordé par défaut.

```sql
-- exemple, les colonnes réelles viendront des migrations
GRANT SELECT, INSERT, UPDATE, DELETE ON subscription TO area_connectors;
GRANT SELECT (id, user_id, service, state) ON subscription TO area_api;  -- jamais les jetons
```

Nos clés en `uuid` ou `GENERATED … AS IDENTITY`, pas `serial` : une séquence `serial` demande un `GRANT USAGE` de plus
sur la séquence. Les tables d'une bibliothèque n'ont pas ce choix : River crée `river_job` avec un `bigserial`
(v0.51.2), donc sa migration donne aussi `USAGE` sur `river_job_id_seq` aux rôles qui insèrent des tâches.

Une extension est créée par la migration qui en a besoin (`CREATE EXTENSION`), jamais par le script d'init. Seules
les extensions *trusted* passent ; une autre (`dblink`…) demande un superutilisateur, donc un nouvel ADR.

Options écartées, pour ce projet :
- **superutilisateur pour les migrations** : une erreur dans une migration pourrait toucher aux rôles ou à toute la base ;
- **extensions créées par le script d'init** : une extension ajoutée après le premier démarrage n'atteindrait pas les
  bases existantes sans effacer leurs données ou passer une commande à la main ;
- **aucune extension, décision reportée** : rien n'en demande aujourd'hui, mais la question reviendrait au premier
  besoin, au milieu d'une PR de fonctionnalité ;
- **`ALTER DEFAULT PRIVILEGES`** : ne sait ni limiter par table ni cacher une colonne, donc ne tient pas l'ADR 0005 ;
- **fichier de droits central** : sa matrice sur une page est un vrai atout, mais elle ajoute un deuxième modèle à
  une équipe qui découvre les migrations : un fichier rejoué à chaque démarrage, à côté de fichiers joués une seule
  fois. Nous gardons un seul modèle, au prix de droits répartis dans les migrations.

## Preuve

Sur le compose de #28, avec des tables d'essai. Les commandes et leurs sorties sont dans `spikes/db-roles/POC.md`, à
rejouer telles quelles :

| Test | Résultat |
| ---- | -------- |
| `area_api` se connecte à une autre base que `area` (`postgres`, `template1`) | refusé |
| `area_api` crée une table, même temporaire | refusé |
| `area_migrator` crée une table | accepté |
| `area_api` lit une table sans `GRANT` | refusé |
| `area_api` avec `GRANT SELECT (id, service)` : `id`, `service` / jetons / `SELECT *` | accepté / refusé / refusé |
| `INSERT` avec le seul `GRANT INSERT` : clé `IDENTITY` / clé `serial` | accepté / refusé sur la séquence |
| `area_migrator` crée l'extension `citext` (*trusted*) / `dblink` (non *trusted*) | accepté / refusé |
| `area_api` crée l'extension `citext` | refusé |
| `area_migrator` crée un schéma / un rôle / une base | accepté / refusé / refusé |

## Conséquences

- **Positives :**
  - la règle de l'ADR 0005 sur les jetons est tenue par la base, par colonne ;
  - un oubli échoue au premier test, du côté sûr ;
  - une PR de migration montre dans le même diff la table et qui y accède.
- **Négatives :**
  - **un `GRANT` à écrire pour chaque table**, et à relire. Les droits réels se vérifient par `\dp` ou
    `has_table_privilege`, en attendant un test automatique ;
  - **pas de vue d'ensemble dans les fichiers** : la matrice de référence reste celle de l'ADR 0005, modifié par
    l'ADR 0010 ;
  - **`area_migrator` peut créer des schémas et des extensions *trusted*** : une migration fautive peut en ajouter.
    Elle ne peut toujours pas toucher aux rôles ni aux autres bases.
- **Neutres :**
  - l'outil de migration et son lancement, renvoyés à #29, sont tranchés par l'ADR 0017 : goose, joué par
    `cmd/migrate` avec `area_migrator`, avant les autres services ;
  - **les tables de River** suivent la règle de cet ADR (`GRANT` dans la migration, `USAGE` sur les séquences
    compris). L'ADR 0017 a tranché l'import de leurs migrations : le SQL de `river migrate-get`, repris dans nos
    fichiers goose. Leurs droits rôle par rôle sont écrits avec ces fichiers (#45).
