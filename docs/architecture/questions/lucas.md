# Lucas : quel mécanisme d'accès choisir pour chaque service, pour que les workflows tournent sans utilisateur connecté, avec le moins de permissions et de secrets possible ?

## M1 : la question

- **Pourquoi elle compte** :
  - elle fixe ce que l'utilisateur doit faire pour connecter un service, et les permissions qu'on lui demande ;
  - elle fixe ce qu'on stocke dans une Subscription : un jeton utilisateur, un identifiant d'installation ou de
    serveur Discord, et la durée de vie de chacun ;
  - elle fixe les secrets de l'application : secret OAuth, clé privée d'une GitHub App, jeton d'un bot ;
  - elle touche le flux de connexion du client web, le serveur, les hooks et la table des Subscriptions.

  Se tromper coûte cher : passer d'une OAuth App à une GitHub App après coup change le flux de connexion, le
  format des jetons stockés et le code des connecteurs, et oblige chaque utilisateur à reconnecter son compte.
- **Options envisagées à ce stade** :
  - **GitHub** :
    - *OAuth App* : un jeton par utilisateur, sans expiration. Pour agir sur des dépôts privés, il faut le
      scope `repo`, qui donne un accès complet à tous ses dépôts privés ;
    - *GitHub App* : des permissions fines (issues, actions…), installée dépôt par dépôt. Le serveur signe ses
      appels avec une clé privée, et obtient des jetons d'installation qui expirent au bout d'une heure.
  - **Discord** :
    - *bot partagé* : l'utilisateur ajoute notre bot à son serveur par un lien d'invitation, et on enregistre
      l'identifiant du serveur dans sa Subscription. C'est la seule option qui permet l'Action « nouveau message » ;
    - *webhook de salon* (scope `webhook.incoming`) : aucun bot à héberger, mais il ne permet que d'envoyer des
      messages, donc la REAction seule.
- **Comment je vais trancher** : un PoC par option, sur un dépôt et un serveur Discord de test. Pour chacun, je
  relève :
  - les permissions demandées à l'utilisateur à la connexion ;
  - le nombre de secrets côté application, et leur durée de vie ;
  - si les Actions et REActions du socle (`planning/services-actions-reactions.md`) marchent sans utilisateur
    connecté, et ce qui se passe après une heure, puis après la révocation de l'accès ;
  - le nombre d'étapes pour connecter le service depuis le client web.
- **Livrable et échéance** : ADR D11 (#92), avant le 04/12. Il tranche les questions 2 (GitHub) et 4 (Discord)
  de `planning/services-actions-reactions.md`.
- **Lien avec mes features** :
  - **SYS-SECRETS** : la clé privée d'une GitHub App et le jeton du bot sont des secrets de l'application, à
    passer par l'environnement et à garder hors des logs comme de l'historique ;
  - **SYS-BACKUP** : ce qui est stocké dans la Subscription se retrouve dans les sauvegardes ;
  - **connecteurs des 5 services** (épopée E8) : c'est moi qui les écris, sur le mécanisme choisi ici.
- **Questions voisines** :
  - le stockage, le chiffrement et le renouvellement des jetons relèvent de D8 (Orion) : cette question lui dit
    quels jetons il aura à gérer ;
  - la réception des événements relève de D7 (Thiago) : une GitHub App rend les webhooks natifs plus simples,
    mais le Docker Compose local n'a pas d'URL publique, donc le polling reste nécessaire.

## M3 : la décision (à compléter)

- **Décision et preuves** :
- **Compromis accepté** :
- **Résultat observé** :
