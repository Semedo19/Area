# PoC file de travail : River (file stockée dans PostgreSQL)

Question : `docs/architecture/questions/thiago.md`. Décision : `docs/adr/0007-hooks-execution.md`.

Après avoir comparé River, NATS JetStream et RabbitMQ sur leur documentation (tableau de l'ADR 0007), ce PoC vérifie
que l'option retenue, River, tient ce qu'on attend d'elle sur le scénario de la démo d'ENG-ASYNC. Les deux brokers
n'ont pas été prototypés.

Un faux producteur (le futur planificateur) met des runs en file, un faux worker les exécute. Le producteur et le
worker ne connaissent que l'interface `internal/queue/queue.go` ; River est derrière, dans `internal/queue/river.go`.

Chaque run est une ligne de la table `runs`, avec deux compteurs tenus par le worker :
- `started_count` : combien de fois le run a été pris ;
- `executions` : combien de fois il est allé au bout.

Un run est **perdu** si `executions = 0` à la fin, **exécuté deux fois** si `executions > 1`, **repris** si
`started_count > 1`.

## Limites

- Pas de vrai planificateur ni de connecteurs : un run ne fait qu'attendre `WORK_DURATION`.
- La déduplication des occurrences (surveillances, seuil d'activation) n'est pas testée ici.
- Le PoC se connecte à PostgreSQL en superutilisateur, sans les rôles de l'ADR 0005.
- Seul le worker est arrêté : l'arrêt de la base n'est pas testé.
- Un lancement ne mesure pas les performances : la mémoire donne un ordre de grandeur.

## Réglages de River

Par défaut, River attend **1 h** avant de reprendre une tâche dont le worker a été tué en plein travail. Le PoC
règle ce délai (`RescueStuckJobsAfter`) à 15 s, et la durée maximale d'un run (`JobTimeout`) à 10 s : River impose
que le premier soit supérieur au second. River cherche les tâches abandonnées toutes les 30 s, donc la reprise arrive
entre 15 et 45 s après l'arrêt brutal.

## Lancer

```bash
cp .env.example .env
./test.sh
```

Le script supprime les conteneurs et les données du PoC à la fin. `N` (nombre de runs, 20 par défaut) et `TIMEOUT`
(attente maximale, 120 s par défaut) se règlent par variable d'environnement.

## Résultats

Date : à remplir. Machine : à remplir.

| Mesure | River |
| ------ | ----- |
| 4. Runs perdus après arrêt et relance du worker | |
| 4. Runs exécutés deux fois | |
| 5. Worker tué en plein run : runs repris, et après combien de temps | |
| 5. Worker tué en plein run : runs exécutés deux fois | |
| Run et mise en file validés dans la même transaction | oui, par construction (`InsertTx`) |
| Conteneurs et mémoire | |

## Ce que j'en conclus

À rédiger.
