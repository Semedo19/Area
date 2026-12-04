# PoC modèle de workflow : ce que la base refuse elle-même

Décision : `docs/adr/0007-workflow-model.md`. Code : branche `spike/workflow-model` (`schema.sql`, `cases.sql`,
`test.sh`), qui n'est pas mergée dans `main`.

Le schéma de l'ADR (`schema.sql`) est appliqué sur un PostgreSQL 17 jetable. Ensuite, `cases.sql` y insère des workflows
valides et des formes interdites. On vérifie ainsi la répartition annoncée par l'ADR : les règles que la base garantit
seule, même si le serveur a un bug, et celles qui restent au code du serveur.

## Limites

- Aucune ligne de Go : la validation du serveur (key paths, types, paramètres, catalogue) n'est pas testée ici.
- Le schéma est indicatif. Les types d'identifiants et les colonnes hors du modèle (utilisateur, dates) viendront de
  la migration.
- Pas de mesure de performance, ni de test de concurrence entre l'API et le worker.

## Lancer

```bash
git fetch origin
git switch spike/workflow-model
spikes/workflow-model/test.sh
```

Il faut Docker et l'image `postgres:17-alpine`. Le conteneur est supprimé à la fin, et aucun port n'est exposé. Le
script sort en erreur dès qu'un cas ne se comporte pas comme annoncé.

## Résultats

Date : 04/12/2026. Machine : AMD Ryzen 7 7735U, 14 Go de RAM, Docker 29.8.1, PostgreSQL 17.11.

| Cas | Résultat | Garanti par |
| --- | -------- | ----------- |
| MVP : condition juste après le trigger, deux branches | accepté | |
| Démo : quatre réactions sans condition | accepté | |
| Filtre : branche « sinon » vide | accepté | |
| AREA : une seule réaction | accepté | |
| Second trigger | refusé | `trigger_comes_first` |
| Trigger ailleurs qu'en tête, ou réaction à sa place | refusé | `trigger_comes_first` |
| Seconde condition | refusé | `one_condition_per_workflow` |
| Condition dans une branche (imbrication) | refusé | `branches_hold_reactions` |
| Condition avec un type du catalogue, réaction sans type | refusé | `only_condition_untyped` |
| Deux nœuds à la même place | refusé | `UNIQUE (workflow_id, branch, position)` |
| Identifiant mal formé (`node_0`) ou déjà pris | refusé | `CHECK` sur `node_id`, clé primaire |
| Réaction sur la chaîne principale après la condition | **accepté par la base** | serveur |
| Branche sans condition | **accepté par la base** | serveur |
| Trou dans les positions | **accepté par la base** | serveur |
| Supprimer un workflow | ses nœuds disparaissent | `ON DELETE CASCADE` |

Contrôle négatif : sans l'index `one_condition_per_workflow`, le script s'arrête sur « accepté à tort : seconde
condition », avec le code de sortie 3.

## Ce que j'en conclus

La base refuse seule les formes que le sujet interdit explicitement : deux triggers, deux conditions, une condition
imbriquée. Le stockage en lignes tient donc la promesse de l'ADR 0002 : une donnée incohérente est refusée même si le
serveur a un bug.

Trois règles portent sur plusieurs lignes à la fois et ne s'écrivent pas en `CHECK` : rien après la condition sur la
chaîne principale, pas de branche sans condition, des positions continues. Elles restent au serveur, avec un test
chacune. C'est le coût accepté de cette option : un document JSONB n'aurait rien vérifié du tout en base, mais un
graphe de nœuds et d'arêtes aurait laissé toutes ces règles au code.
