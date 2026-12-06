# PoC file de travail : River (file stockée dans PostgreSQL)

Question : `docs/architecture/questions/thiago.md`. Décision : `docs/adr/0010-hooks-execution.md`.

Après avoir comparé River, NATS JetStream et RabbitMQ sur leur documentation (tableau de l'ADR 0010), ce PoC vérifie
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
que le premier soit supérieur au second. River cherche les tâches abandonnées à son démarrage puis toutes les 30 s :
la reprise arrive donc au plus 45 s après le début du run interrompu. Mesurée : environ 15 s (voir les résultats).

L'arrêt du worker (`docker compose stop`) est propre : River ne prend plus de tâches et laisse 8 s aux runs en cours
pour finir, avant le SIGKILL de Docker à 10 s.

## Lancer

```bash
cp .env.example .env
./test.sh
```

Le script supprime les conteneurs et les données du PoC à la fin. `N` (nombre de runs, 20 par défaut) et `TIMEOUT`
(attente maximale, 120 s par défaut) se règlent par variable d'environnement.

## Résultats

Date : 06/12/2026, trois lancements identiques. Machine : Windows 11, Docker Desktop (moteur 29.10.1), 16 Go de RAM.
Réglages : 20 runs, 4 en parallèle, 2 s par run.

| Mesure | River |
| ------ | ----- |
| 4. Runs perdus après arrêt et relance du worker | 0 sur 20, aux trois lancements |
| 4. Runs exécutés deux fois | 0 sur 20 |
| 5. Worker tué en plein run : runs repris, et après combien de temps | 4 sur 4, repris 13 à 14 s après la relance du worker |
| 5. Worker tué en plein run : runs exécutés deux fois | 0 sur 4 |
| Run et mise en file validés dans la même transaction | oui, par construction (`InsertTx`) |
| 6. Worker arrêté (SIGTERM) en plein run, sans relance : runs terminés avant l'arrêt | 4 sur 4, arrêt en 1 à 2 s, « worker arrêté » dans le journal |
| 6. Même étape avec `Start(ctx)` au lieu de `WithoutCancel` (contrôle, un lancement) | 0 sur 4 : les runs sont coupés et attendent la relance |
| Conteneurs et mémoire | 2 conteneurs : PostgreSQL 44 à 71 Mio, worker 7 Mio. Aucun pour la file |

Un lancement complet du script prend moins d'une minute. À l'étape 6 du contrôle, le script compte les runs coupés
comme « perdus » : ils restent en fait dans `river_job` et seraient repris à la relance du worker, mais refaits
depuis le début.

## Ce que j'en conclus

River est réalisable pour ce projet et tient le scénario de la démo d'ENG-ASYNC : le travail mis en file survit à
l'arrêt du worker, un worker arrêté en plein run laisse finir les runs en cours, et un worker tué en plein run ne
fait perdre aucun run. Le run et sa tâche sont validés dans la même transaction, sans aucun conteneur en plus.

L'arrêt propre ne vient pas tout seul : si le contexte annulé au SIGTERM est passé tel quel à River
(`client.Start(ctx)`), River coupe les runs en cours. Le contrôle de l'étape 6 le montre.

Deux points sont à reporter dans le vrai serveur :
- **régler les délais de River** : avec la valeur par défaut, un run interrompu par un crash ne serait repris
  qu'au bout d'une heure. `JobTimeout` et `RescueStuckJobsAfter` dépendront de la REAction la plus lente ;
- **une reprise refait le run depuis le début** : dans le PoC, le worker est tué avant la fin du run, donc rien n'est
  compté deux fois. Avec de vraies REActions, une reprise après un effet de bord le répéterait. C'est ce que
  l'idempotence des REActions doit éviter (ADR, conséquences négatives).

Non mesuré : un run plus long que les 8 s de l'arrêt propre, l'arrêt de la base, et la déduplication des
occurrences.
