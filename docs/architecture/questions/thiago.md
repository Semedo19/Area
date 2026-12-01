# Thiago : où stocker la file de travail des runs, dans PostgreSQL ou dans un broker dédié ?

## M1 : la question

- **Pourquoi elle compte** :
  - ENG-ASYNC (Must) exige qu'une file ou un broker **existants** portent le travail en attente. Il exige aussi
    un worker séparé du serveur, qu'on peut arrêter puis redémarrer sans perdre ce qui attendait.
  - L'ADR 0001 prévoit des goroutines pour les tâches de fond, sans file externe. Une goroutine vit en mémoire :
    si le processus s'arrête, le travail en attente est perdu. Il faut donc une file stockée hors du worker.
  - Le choix touche plusieurs composants : le Docker Compose (un service de plus ou non), le serveur (mise en
    file), le worker (consommation, accusé de réception), SYS-HEALTH (ce qu'il faut surveiller) et la
    sauvegarde (ce qui doit être sauvegardé).
  - Se tromper coûte cher : l'API de mise en file et la façon dont le worker acquitte une tâche sont reprises
    par tout le moteur d'exécution. En changer après M2 oblige à réécrire le worker et l'exécution des hooks.

- **Options envisagées à ce stade** :
  - **PostgreSQL comme file**, via une bibliothèque Go existante (River, qui s'appuie sur
    `SELECT … FOR UPDATE SKIP LOCKED`). Aucun service en plus, et la mise en file peut se faire dans la même
    transaction que l'écriture du run. En contrepartie, la base porte aussi la charge de la file.
  - **NATS JetStream** : broker léger, flux persistants, accusé de réception explicite et redélivrance après
    un délai. En contrepartie, c'est un service de plus à déployer, surveiller et sauvegarder. La mise en
    file et l'écriture en base ne sont pas atomiques.
  - **RabbitMQ** : broker de files classique, files durables et accusé de réception manuel. Il a les mêmes
    contreparties que NATS, avec une image et une configuration plus lourdes.

- **Comment je vais trancher** :
  - Un PoC par option, avec le même scénario, qui est aussi celui de la démo d'ENG-ASYNC :
    1. arrêter le worker ;
    2. mettre N runs en file ;
    3. redémarrer le worker ;
    4. compter les runs exécutés.
  - Mesures et critères :
    - aucun run perdu ;
    - aucun run exécuté deux fois ;
    - comportement si le worker est tué au milieu d'un run ;
    - nombre de workers en parallèle réglé par une variable d'environnement ;
    - coût ajouté au compose (services, volumes, health check) ;
    - effort de prise en main en Go.

- **Livrable et échéance** : ADR D7 (#88), avant le 02/12.

- **Lien avec mes features** :
  - ENG-ASYNC (Must) dépend directement de ce choix.
  - ENG-RETRY (Could) exige que les relances ne dépendent pas d'un broker. Si on retient un broker, la logique
    de relance doit donc vivre dans le moteur, pas dans le mécanisme de redélivrance du broker.
  - SYS-HEALTH (porté par Guillaume) doit surveiller la file et le worker.

## M3 : la décision (à compléter)

- **Décision et preuves** :
- **Compromis accepté** :
- **Résultat observé** :
