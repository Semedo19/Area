# 0035. Zone d'administration : rôle donné par une commande, services désactivés en base, journal d'audit en table

- **Statut :** Accepté le 2026-12-30 (#311)
- **Date :** 2026-12-30
- **Décideurs :** Guillaume (proposition et choix, ENG-ADMIN, #130 à #133), à valider par Orion et Thiago (API,
  planificateur, worker, base) et Lucas (base, client mobile)
- **Pourquoi un ADR :** le rôle d'administrateur donne accès aux comptes de tous les utilisateurs. La façon de le
  donner fixe qui peut devenir administrateur, et désactiver un service change le comportement du planificateur et du
  worker pour tout le monde. Ces choix touchent trois services et la base, et se défendent en soutenance.
- **Relations :** cet ADR applique l'ADR 0005 : l'API porte l'administration, et son rôle PostgreSQL ne lit toujours pas
  les jetons. Il **complète** :
  - l'ADR 0008 : un compte désactivé perd ses sessions, et n'en ouvre plus ;
  - l'ADR 0010 : la création des runs, le polling, les runs en attente et le tableau des droits ;
  - l'ADR 0013 : le code `service_disabled` s'ajoute à la liste fermée des échecs d'un nœud ;
  - l'ADR 0014 : un droit donné sur toute une table s'étend à ses futures colonnes. L'`INSERT` de l'API sur
    `user_account` passe donc colonne par colonne.

## Contexte

ENG-ADMIN (Should, #130 à #133) demande, selon le sujet :

1. un rôle d'administrateur qui protège une zone d'administration, et un utilisateur normal refusé ;
2. inspecter et désactiver des utilisateurs et des services : un utilisateur désactivé ne s'authentifie plus, et les
   AREA d'un service désactivé ne se déclenchent plus ;
3. inspecter les AREA d'un utilisateur sans apprendre ses jetons de services tiers ;
4. un journal des actions d'administration qui changent un état, avec l'acteur et la date ;
5. des liens vers les traces d'exécution plutôt qu'une copie, si SYS-OBS est retenue. Elle ne l'est pas : ce critère
   ne s'applique pas.

Le client résume : « le support doit administrer le produit sans ouvrir la base ni voler les identifiants des
utilisateurs ».

Ce qui existe déjà :

- le contrat déclare `403 account_disabled` sur la connexion, mais aucune colonne ne permet de désactiver un compte ;
- le rôle PostgreSQL de l'API ne lit pas les jetons (ADR 0005, `TestLinkSchemaKeepsTheTokensToTheConnectors`) ;
- le planificateur crée une surveillance par déclencheur actif, à partir des Subscriptions (ADR 0010) ;
- le programme `migrate` se connecte déjà avec `area_migrator`, le seul rôle qui modifie le schéma. `docker compose up`
  le lance, et le déploiement le lance seul, par `docker compose run --rm migrate` (ADR 0028). `api healthcheck` (#277)
  montre qu'une sous-commande marche dans une image sans shell.

## Options envisagées

### Devenir administrateur

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une commande de l'exploitant** : `migrate admin grant <e-mail>` et `migrate admin revoke <e-mail>`, lancées par `docker compose run --rm migrate …` | rien à configurer ; seul qui exploite le serveur nomme un administrateur ; chaque appel passe dans le journal d'audit | une sous-commande de plus, à tester ; il faut un accès au serveur |
| Une variable `ADMIN_EMAILS` lue au démarrage | le plus simple | changer d'administrateur oblige à redémarrer, et ne laisse aucune trace dans le journal |
| La commande pour le premier, puis un bouton dans la zone d'administration | tout se fait depuis l'interface | un écran et une opération de plus ; une session d'administrateur volée peut créer d'autres administrateurs |

### Désactiver un service

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Pour tous, dans une table d'état des services** | un seul geste coupe un service qui se comporte mal ; les workflows restent et repartent à la réactivation | touche le planificateur et le worker |
| Couper la Subscription d'un utilisateur | réutilise l'état des Subscriptions | ce n'est pas « désactiver un service » ; l'utilisateur peut relier le service à nouveau |
| Une variable `DISABLED_SERVICES` | aucune table | pas depuis la zone d'administration, redémarrage obligatoire : ne remplit pas le critère |

### Journal d'audit

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une table en ajout seul** | lisible dans la zone d'administration ; la base garantit qu'aucun service n'efface rien | une migration et une page de plus |
| Les journaux de l'API | aucune table | il faut un accès au serveur pour le lire ; un journal tourne et se perd |
| La table et une ligne de journal | le plus complet | plus de code, pour une supervision qui n'existe pas |

### Désigner un compte dans le journal

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Son identifiant seul, l'adresse retrouvée à l'affichage** | supprimer un compte ne laisse aucune adresse derrière lui, sans toucher au journal | après la suppression, une ligne ne montre plus qu'un identifiant |
| Une copie de son adresse | le journal se lit toujours | une donnée personnelle reste après la suppression du compte (SEC-GDPR), et aucun service n'a le droit de l'effacer |

## Décision

> Le rôle d'administrateur se donne et se retire par une commande de l'exploitant. Un administrateur désactive des
> comptes et des services depuis la zone d'administration du web ; un service se désactive pour tous, en base. Chaque
> action qui change un état s'inscrit dans une table qu'aucun service ne peut modifier ni effacer.

### Rôle

- `user_account` gagne `is_admin boolean NOT NULL DEFAULT false`. Le rôle de l'API la lit, et ne peut pas l'écrire,
  ni sur un compte existant ni à sa création : son `INSERT` sur `user_account` se limite aux colonnes qu'il remplit.
- La commande vit dans le programme `migrate`, qui a déjà le rôle `area_migrator` : le conteneur de l'API n'a jamais
  ses identifiants. `docker compose run --rm migrate admin grant <e-mail>` (ou `revoke`) sort en `0` si le compte a
  maintenant l'état demandé, en `1` sinon, et inscrit l'action dans le journal sans acteur : c'est l'exploitant.
- `grant` refuse un compte inconnu, jamais confirmé ou désactivé. Sinon, un administrateur désactivé ne se réactiverait
  plus sans perdre son rôle.
- Toutes les opérations sous `/api/admin/` exigent une session d'administrateur : sans session, `401` ; avec une
  session d'un autre utilisateur, `403 forbidden`. Le contrôle se fait une fois, avant le gestionnaire, comme celui de
  la session.
- `GET /me` gagne `is_admin`, pour que le web affiche le lien vers la zone. Le client ne décide de rien : le serveur
  refuse tout de même.

### Utilisateurs

- `user_account` gagne `disabled_at` et `enabled_at` (`timestamptz`). Désactiver un compte supprime toutes ses sessions
  dans la même transaction (ADR 0008).
- **Chaque requête refuse aussi la session d'un compte désactivé** : une connexion commencée juste avant la
  désactivation peut créer sa session juste après. Réactiver le compte supprime de nouveau ses sessions, pour que
  celle-là ne redevienne pas valable.
- Un compte désactivé reçoit `403 account_disabled` à la connexion, par mot de passe comme par OIDC, après la
  vérification du mot de passe, comme le contrat le dit déjà.
- **Ses workflows ne se déclenchent plus** : le planificateur ne crée aucun run pour eux.
- Un administrateur ne peut pas désactiver son propre compte, ni celui d'un autre administrateur (`409
  account_is_admin`) : il faut d'abord retirer le rôle par la commande. Il reste donc toujours un moyen de revenir.

### Services

- Nouvelle table `service_state (service text PRIMARY KEY, disabled_at timestamptz, disabled_by uuid, enabled_at
  timestamptz)`. `disabled_at` rempli veut dire « désactivé ». Pas de ligne : jamais désactivé. La ligne reste après la
  réactivation, sinon sa date serait perdue.
- **Un workflow dont un nœud utilise un service désactivé ne se déclenche plus**, que ce nœud soit le trigger ou une
  REAction, même dans une branche qui ne serait pas prise : le planificateur ne crée aucun run. Sans cela, chaque
  événement exécuterait les premières REActions, puis laisserait un run en échec.
- Le worker refuse une REAction d'un service désactivé, avant tout appel, par une erreur définitive `service_disabled`
  (ADR 0013). Ce refus ne concerne que les runs créés avant la désactivation.
- Le catalogue (`about.json`) ne change pas (ADR 0012) : il décrit ce que le produit sait faire, pas ce qui tourne.

### Pendant la désactivation, et à la réactivation

La règle est la même pour un compte et pour un service. Un workflow est **arrêté** si son compte est désactivé, ou si
l'un de ses nœuds utilise un service désactivé.

- **Surveillances** : celles d'un compte désactivé ou d'un service désactivé sont gardées avec leurs occurrences, mais
  ne sont plus interrogées. Celle d'un service actif continue, pour les autres workflows qui la partagent.
- **Seuil** : un élément plus ancien que la dernière réactivation du compte, ou d'un service du workflow, ne crée aucun
  run. `enabled_at` s'applique **quel que soit le réglage de la pause**, comme `activated_at`. C'est la différence avec
  `reconnected_at`, qui ne compte qu'avec « ignorer » (ADR 0010).
- **Polling** : à la réactivation, il reprend au plus récent du curseur et d'`enabled_at`, moins la marge habituelle. Il
  ne relit donc pas toute la coupure.
- **Runs en attente (`held`)** : ceux d'un workflow arrêté restent en attente. À la réactivation, le même seuil les
  marque ignorés, puisque leur élément est plus ancien qu'elle.

### Inspection

- Un administrateur liste les comptes (adresse, dates, confirmé, désactivé, administrateur) et lit les workflows d'un
  compte, avec la même forme que pour leur propriétaire.
- Il liste aussi les services du catalogue avec leur état : actif, ou désactivé, quand et par qui.
- L'API ne lit toujours pas les colonnes des jetons, donc aucune réponse ne peut en contenir.
- Une lecture n'est pas journalisée : seules les actions qui changent un état le sont, comme le demande le sujet.

### Journal

- Nouvelle table `admin_audit (id, at, actor_id uuid, action text, target_user_id uuid, target_service text)`. La cible
  est un compte ou un service, jamais les deux. `actor_id` vide désigne l'exploitant, par la commande.
- **Le journal ne garde aucune adresse.** L'API retrouve celles de l'acteur et de la cible à la lecture. Les
  identifiants n'ont pas de clé étrangère : supprimer un compte ne touche à aucune ligne, et n'y laisse qu'un
  identifiant qui ne mène plus à personne (SEC-GDPR).
- Le rôle de l'API a `SELECT` et `INSERT`, jamais `UPDATE` ni `DELETE`. L'action et son inscription se font dans la
  même transaction : une action sans trace est impossible.
- Actions inscrites : `admin.grant`, `admin.revoke`, `user.disable`, `user.enable`, `service.disable`,
  `service.enable`.

### Droits par service

| Table | API | Planificateur | Worker | Connecteurs |
| ----- | --- | ------------- | ------ | ----------- |
| `user_account` | lecture ; `INSERT` et `UPDATE` par colonne, jamais `is_admin` | lecture de `id`, `disabled_at` et `enabled_at` seulement | — | — |
| `service_state` | lecture, `INSERT`, `UPDATE` | lecture | lecture | — |
| `admin_audit` | lecture, `INSERT` | — | — | — |

### Ordre des PR

1. cet ADR ;
2. contrat : les opérations `/admin/…`, `is_admin` dans `GET /me`, `forbidden`, `account_is_admin` et
   `service_disabled` ;
3. migration : colonnes, tables et droits ;
4. serveur : commande, API, planificateur, worker ;
5. web : la zone d'administration, et `docs/features/ENG-ADMIN.md`.

## Conséquences

- **Positives :**
  - le support administre depuis l'interface, sans ouvrir la base ni voir un jeton ;
  - un service qui se comporte mal se coupe pour tous en un geste, sans redémarrage ;
  - la base, et pas le code, garantit qu'aucun service ne réécrit le journal ;
  - supprimer un compte ne laisse pas d'adresse dans le journal.
- **Négatives :**
  - **un workflow arrêté ne laisse aucune trace** : il n'a pas de run, donc rien n'apparaît dans l'historique de son
    propriétaire, qui ne sait pas pourquoi. L'état du service ne se lit que dans la zone d'administration ;
  - **ce qui arrive pendant la désactivation est perdu**, pour un compte comme pour un service : le seuil est la
    réactivation. Le rejouer pourrait lancer d'un coup des dizaines de workflows ;
  - **le journal perd les noms des comptes supprimés** : une ligne dit encore ce qui a été fait et quand, mais plus sur
    qui, ni par qui si l'administrateur a supprimé son compte ;
  - **un compte désactivé ne peut plus exporter ni supprimer ses données** (SEC-GDPR), faute de session. Son titulaire
    doit écrire au support, qui réactive le compte le temps de la demande ;
  - **un run déjà en file part quand même** après la désactivation d'un compte : le worker ne vérifie que le service ;
  - **nommer un administrateur demande un accès au serveur** : sur la machine de démonstration, il faut le faire avant
    la soutenance ;
  - le web affiche encore un service désactivé dans le builder, puisque le catalogue ne change pas : un utilisateur peut
    créer un workflow qui ne se déclenchera pas ;
  - la requête qui crée les runs s'alourdit encore (ADR 0010), et le worker lit l'état du service avant chaque REAction.
- **Neutres :**
  - SYS-OBS n'est pas retenue : la zone n'a pas de traces d'exécution vers lesquelles renvoyer.

## Sources

- Sujet, `area-additional_features.pdf`, ENG-ADMIN.
- ADR 0005 (rôles PostgreSQL par service), ADR 0008 (sessions), ADR 0010 (surveillances, runs en attente), ADR 0012
  (catalogue), ADR 0013 (erreurs définitives), ADR 0014 (droits), ADR 0028 (lancement de `migrate`).
