# Orion : qui renouvelle les jetons délégués, et quand, pour que les hooks ne s'arrêtent jamais en silence ?

## M1 : la question

- **Pourquoi elle compte** :
  - Le sujet impose des hooks qui tournent sans utilisateur connecté, avec des jetons stockés, et demande de
    documenter le cycle de vie de ces jetons (`area-project.pdf`, « Authentication and delegated access »).
  - Les durées de vie diffèrent d'un service à l'autre :
    - Google (Gmail, Calendar) : jeton d'accès d'1 h. Tant que l'app est en statut « Test », le refresh token
      expire 7 jours après le consentement (`planning/services-actions-reactions.md`, §5) ;
    - Spotify : jeton d'accès d'1 h. Le refresh token expire 6 mois après le consentement, et le renouveler ne
      repousse pas cette date ;
    - GitHub : pas d'expiration avec une OAuth App. Avec une GitHub App, le jeton d'accès dure 8 h et chaque
      renouvellement invalide l'ancien refresh token (choix `D11`, #92).
  - Si on se trompe :
    - un hook s'arrête sans que personne ne le voie : le run échoue sur un 401, ou ne part jamais ;
    - deux workers renouvellent le même jeton en même temps. Avec un refresh token à usage unique, le second
      renouvellement est refusé et l'utilisateur doit relier son compte à la main.
  - Elle coûte cher à défaire, parce qu'elle fixe :
    - le schéma de la Subscription (expiration, état, verrou) ;
    - les composants qui détiennent la clé de chiffrement ;
    - l'interface des connecteurs : un connecteur reçoit-il un jeton valide, ou le renouvelle-t-il lui-même ?
    - ce que les clients web et mobile affichent quand un service est à reconnecter.
  - Elle touche le serveur (abonnements, planificateur, worker), la base, les connecteurs et les deux clients.
- **Options envisagées à ce stade** :
  - **A. Renouvellement à l'usage, dans le worker.** Avant d'appeler un service, le worker renouvelle le jeton
    s'il expire bientôt, sous verrou de ligne PostgreSQL (`SELECT … FOR UPDATE`). Un 401 déclenche un
    renouvellement et un seul nouvel essai. Aucun composant de plus, mais chaque worker détient la clé de
    chiffrement, et le renouvellement rallonge les runs.
  - **B. Service de jetons dédié.** Un seul service détient la clé et les refresh tokens. Il renouvelle en
    avance et remet aux workers un jeton d'accès valide. Une seule copie de la clé, un seul endroit où
    sérialiser les renouvellements. En contrepartie : un service de plus dans le compose et la CI, un appel
    réseau par nœud, et sa panne arrête tous les hooks. Dépend du découpage en services (`D2`, #83).
  - **C. Renouvellement anticipé par le planificateur.** Une tâche périodique renouvelle les Subscriptions qui
    expirent dans les N minutes, et les workers ne font que lire. Plus de renouvellement pendant un run, mais
    on renouvelle aussi des jetons que personne n'utilise (quotas), et un jeton révoqué entre deux passages
    fait quand même échouer un run.
  - Commun aux trois : une erreur définitive (`invalid_grant`, accès révoqué) fait passer la Subscription à
    « à reconnecter », visible sur le web et le mobile. Reste à décider si ses workflows sont alors suspendus,
    ou si leurs runs échouent.
- **Comment je vais trancher** :
  - PoC en Go contre un faux fournisseur OAuth2 local : jetons d'accès de 60 s, refresh token à usage unique
    (le cas le plus strict, celui de la GitHub App), révocation à la demande.
  - Plusieurs workers lancent des runs en parallèle sur plusieurs cycles d'expiration, puis on révoque un
    compte.
  - Critères :
    - aucun run en échec pour un jeton expiré alors que le refresh token était encore valide ;
    - aucun refresh token perdu par un renouvellement concurrent ;
    - délai entre une révocation et l'affichage « à reconnecter » ;
    - appels au fournisseur par heure (quotas) ;
    - nombre de composants qui lisent la clé de chiffrement.
  - Vérification réelle : un hook Google tourne au-delà de l'heure de vie du jeton d'accès (critère de #148).
- **Livrable et échéance** : ADR `D8` (#89), prévu le 02/12. Mise en œuvre dans `K4` (#148), prévue le 18/12.
- **Lien avec mes features** :
  - SEC-CRYPTO : chaque renouvellement réécrit un jeton chiffré. L'option retenue fixe qui détient la clé, et
    la rotation de clé (#173) doit fonctionner pendant que des jetons se renouvellent.
  - SEC-GDPR : la suppression du compte révoque les jetons délégués (#194). C'est la dernière étape du cycle de
    vie, sur le même chemin que la déconnexion d'un service.
  - ENG-EXT : l'interface commune des nœuds (#106) dit si un connecteur reçoit un jeton prêt à l'emploi. Ajouter
    un service ne doit pas obliger à réécrire le renouvellement.

## M3 : la décision (à compléter)

- **Décision et preuves** :
- **Compromis accepté** :
- **Résultat observé** :

## Sources

- Spotify, [Introducing refresh token expiration](https://developer.spotify.com/blog/2026-06-18-refresh-token-expiration)
  et [Refreshing tokens](https://developer.spotify.com/documentation/web-api/tutorials/refreshing-tokens)
- GitHub, [Refreshing user access tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens)
- Google : `planning/services-actions-reactions.md`, §5 (vérifié le 29/11/2026)
