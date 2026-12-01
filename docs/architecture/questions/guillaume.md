# Guillaume : comment découper le serveur en microservices, et chaque service doit-il avoir sa propre base ou partager la même ?

## M1 : la question

- **Pourquoi elle compte** : l'équipe a retenu une architecture en microservices pour le serveur (ADR 0001), mais ni
  la liste des services ni la façon dont ils accèdent aux données ne sont décidées. Ce choix touche tous les
  services, les migrations, le Docker Compose, les sauvegardes et la surveillance de la santé. Il coûte cher à
  défaire : séparer une base partagée après coup oblige à migrer les données et à réécrire les requêtes qui
  traversent plusieurs services. À l'inverse, des bases séparées trop tôt imposent de gérer la cohérence entre
  services, par exemple la suppression d'un utilisateur et de tous ses workflows.
- **Options envisagées à ce stade** :
  - **une base PostgreSQL partagée**, avec un seul schéma pour tous les services : clés étrangères et transactions
    entre toutes les tables, mais les services restent couplés par la base ;
  - **une instance PostgreSQL, un schéma par service**, chaque service n'ayant les droits que sur son schéma : une
    seule base à lancer et à sauvegarder, mais plus de clé étrangère ni de transaction entre deux services ;
  - **une base par service** : l'isolation la plus forte, mais un conteneur, une sauvegarde et un point de santé de
    plus par service, et une cohérence à assurer par des appels ou des événements entre services.
- **Comment je vais trancher** : un PoC à deux services (comptes et workflows) dans le Docker Compose, testé sur
  trois scénarios :
  - supprimer un utilisateur : ses workflows disparaissent-ils, et en combien d'étapes ou de lignes de code ?
  - désactiver un utilisateur : l'effet est-il visible dans l'autre service ?
  - arrêter la base : quels services tombent, et comment l'endpoint de santé le signale-t-il ?

  Critères : cohérence des données, isolation (un service peut-il lire les tables d'un autre ?), coût
  d'exploitation (conteneurs, mémoire, sauvegardes) et effort pour une équipe débutante.
- **Livrable et échéance** : ADR D2 (#83), à partir du numéro 0005, avant le 01/12 dans le plan.
- **Lien avec mes features** :
  - **SYS-HEALTH** : l'endpoint de santé par dépendance (#133) surveille une base ou une par service, et la démo
    « arrêt de la BDD » (#168) n'a pas le même effet selon le choix ;
  - **ENG-ADMIN** : désactiver un utilisateur ou un service (#197) doit couper l'authentification et arrêter ses
    AREA, ce qui traverse plusieurs services ;
  - **ENG-ADR** : la réponse devient un ADR, et le découpage en microservices est la décision dont dépend
    l'ADR 0001.

## M3 : la décision (à compléter)

- **Décision et preuves** :
- **Compromis accepté** :
- **Résultat observé** :
