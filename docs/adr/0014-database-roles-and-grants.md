# 0014. Compte des migrations et droits des services en base

- **Statut :** Proposé
- **Date :** 2026-12-07
- **Décideurs :** Thiago (proposition), à valider par Guillaume (ADR 0005), Orion et Lucas (base de données)
- **Pourquoi un ADR :** les ADR 0002 et 0005 fixent le but, un rôle par service limité aux données dont il a besoin,
  mais pas où s'écrivent ses droits ni avec quel compte passent les migrations. La réponse s'impose à chaque PR qui
  crée une table.

## Contexte

- Une base PostgreSQL 17 partagée, un rôle par service : `area_api`, `area_scheduler`, `area_worker`,
  `area_connectors` (ADR 0005). Les droits table par table sont dans l'ADR 0010, et l'API ne doit pas lire les jetons.
- Un script d'init (`deploy/postgres/initdb/50-roles.sh`, #28) crée les rôles au premier démarrage, avant toute table.
- Une table appartient au rôle qui la crée ; les autres rôles n'ont rien sans `GRANT`.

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

## Décision

> Les migrations passent par **`area_migrator`**, seul rôle qui peut créer dans le schéma `public`. **Chaque
> migration qui crée une table donne elle-même** aux services les droits de l'ADR 0010, par colonne quand une donnée
> doit rester cachée. Rien n'est accordé par défaut.

```sql
-- exemple, les colonnes réelles viendront des migrations
GRANT SELECT, INSERT, UPDATE, DELETE ON subscriptions TO area_connectors;
GRANT SELECT (id, user_id, service, state) ON subscriptions TO area_api;  -- jamais les jetons
```

Les clés en `uuid` ou `GENERATED … AS IDENTITY`, pas `serial` : une séquence `serial` demande un `GRANT` de plus.

Options écartées, pour ce projet :
- **superutilisateur pour les migrations** : une erreur dans une migration pourrait toucher aux rôles ou à toute la base ;
- **`ALTER DEFAULT PRIVILEGES`** : ne sait ni limiter par table ni cacher une colonne, donc ne tient pas l'ADR 0005 ;
- **fichier de droits central** : sa matrice sur une page est un vrai atout, mais elle ajoute un deuxième modèle à
  une équipe qui découvre les migrations : un fichier rejoué à chaque démarrage, à côté de fichiers joués une seule
  fois. Nous gardons un seul modèle, au prix de droits répartis dans les migrations.

## Preuve

Sur le compose de #28, avec des tables d'essai :

| Test | Résultat |
| ---- | -------- |
| `area_api` crée une table, même temporaire | refusé |
| `area_migrator` crée une table | accepté |
| `area_api` lit une table sans `GRANT` | refusé |
| `area_api` avec `GRANT SELECT (id, service)` : `id`, `service` / jetons / `SELECT *` | accepté / refusé / refusé |
| `INSERT` avec le seul `GRANT INSERT` : clé `IDENTITY` / clé `serial` | accepté / refusé sur la séquence |

## Conséquences

- **Positives :**
  - la règle de l'ADR 0005 sur les jetons est tenue par la base, par colonne ;
  - un oubli échoue au premier test, du côté sûr ;
  - une PR de migration montre dans le même diff la table et qui y accède.
- **Négatives :**
  - **un `GRANT` à écrire pour chaque table**, et à relire. Les droits réels se vérifient par `\dp` ou
    `has_table_privilege`, en attendant un test automatique ;
  - **pas de vue d'ensemble dans les fichiers** : la matrice de référence reste celle de l'ADR 0010 ;
  - **les tables de River** sont créées par `area_migrator` aussi, et une migration doit leur donner leurs droits.
- **Neutres :**
  - l'outil de migration et son lancement restent à #29.
