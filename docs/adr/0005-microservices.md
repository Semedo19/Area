# 0005. Découpage du serveur en microservices et accès à la base

- **Statut :** Accepté le 2026-12-04 (#139) ; modifié par l'ADR 0010 (droits en base : le planificateur crée aussi les runs) et par
  l'ADR 0016 (le client termine la liaison OAuth2) ; droits précisés par les ADR 0013, 0014 et 0017 ;
  authentification des appels internes tranchée par l'ADR 0022 (un jeton par service appelant) ; précisé par
  l'ADR 0029 : l'API parle elle-même au fournisseur OIDC, sans garder aucun de ses jetons
- **Date :** 2026-12-03
- **Décideurs :** Guillaume (proposition), à valider par Orion et Thiago (backend), et Orion et Lucas (base de données)
- **Pourquoi un ADR :** le découpage fixe les programmes à développer, les échanges entre eux, les droits en base, le
  Docker Compose et la CI. Déplacer une frontière plus tard voudrait dire réécrire ces échanges et migrer des données.

## Contexte

- L'équipe a retenu des microservices en Go (ADR 0001) et PostgreSQL 17 (ADR 0002). Il reste à fixer la liste des
  services et leur accès à la base.
- Les hooks tournent sans client ouvert, et une même occurrence ne doit pas être retraitée indéfiniment.
- ENG-ASYNC demande un worker séparé, SEC-CRYPTO des jetons délégués chiffrés, SYS-HEALTH un état de santé par
  dépendance, ENG-ADMIN la désactivation d'un utilisateur ou d'un service.
- Supprimer un compte touche ses workflows, ses abonnements et ses runs.
- Équipe de 4 débutants en Go, MVP le 14/12 et produit final le 18/01.

## Options envisagées

### Découpage

| Option | Pour | Contre |
| ------ | ---- | ------ |
| Un seul programme (monolithe) | le plus simple à écrire, à tester et à déployer | ne sépare pas le worker, demandé par ENG-ASYNC ; tout le code a accès aux jetons |
| 2 services : API, worker | correspond aux deux images du plan (#34) | détection et exécution restent dans le même programme, avec des besoins de réplication opposés |
| 3 services : API, planificateur, worker | sépare répondre, détecter et exécuter, pour peu de travail | le planificateur et le worker ont tous deux accès aux jetons |
| **4 services : API, planificateur, worker, connecteurs** | un seul service déchiffre les jetons et parle aux services tiers | un appel réseau de plus, et une API interne à maintenir |
| 5 services : les mêmes et comptes | isole les mots de passe | l'API dépend de ce service à chaque requête, et l'administration traverse deux services |

### Accès à la base

| Option | Pour | Contre |
| ------ | ---- | ------ |
| **Une base partagée, un rôle PostgreSQL par service** | clés étrangères et transactions conservées ; droits limités table par table | services couplés par le schéma ; la base est un point de panne commun |
| Une base, un schéma et un rôle par service | frontières plus visibles | sans clé étrangère entre schémas, la cohérence est à coder ; avec, le couplage revient |
| Une base par service | isolation la plus forte | cohérence à coder, quatre bases à surveiller et à sauvegarder |

## Décision

> Nous découpons le serveur en **quatre services Go** : API, planificateur, worker et connecteurs. Ils partagent **une
> base PostgreSQL**, avec **un rôle par service** limité aux données dont il a besoin.

| Service | Responsabilité | Données en base | Exemplaires |
| ------- | -------------- | --------------- | ----------- |
| **API** | seul point d'entrée des clients : comptes, workflows, administration, `about.json`, OpenAPI | comptes et workflows en lecture et écriture ; runs en lecture, et leur statut quand l'utilisateur en rejoue un ; tâches River en insertion, pour le rejeu ; abonnements en lecture, **sans les jetons** | un ou plusieurs |
| **Planificateur** | interroge les Actions à intervalle régulier et enregistre les nouvelles occurrences | workflows actifs en lecture ; surveillances et occurrences en lecture et écriture ; création des runs, et statut des runs en attente ; tâches River en insertion ; état des abonnements en lecture, **sans les jetons** | un seul |
| **Worker** | exécute les workflows : condition, key paths, réactions | workflows en lecture ; runs en lecture et écriture ; tâches River en lecture et écriture | un ou plusieurs |
| **Connecteurs** | parle aux services tiers, déclare le catalogue, échange et renouvelle les jetons OAuth2 | abonnements et jetons en lecture et écriture | un ou plusieurs |

La colonne « Données en base » suit l'ADR 0010, qui a modifié ce tableau : le planificateur crée les runs et leurs
tâches River dans la même transaction que les occurrences, et le worker n'a plus besoin de lire les occurrences.
L'ADR 0013 ajoute le statut des runs rejoués par l'API. Les droits exacts, table par table, sont dans le tableau de
l'ADR 0010, corrigé par l'ADR 0017 pour les tâches River (`INSERT`, `SELECT`, `UPDATE` et la séquence).

Échanges :
- l'API, le planificateur et le worker appellent les connecteurs en HTTP sur le réseau interne du Docker Compose ;
- le travail passe du planificateur au worker par la file River, stockée dans PostgreSQL (ADR 0010) ;
- seule l'API sert les clients. L'API reçoit le retour OAuth2 et redirige vers le client, qui termine la liaison
  auprès de l'API avec sa propre session ; l'API transmet alors le code et le vérificateur PKCE aux connecteurs
  (ADR 0016) ;
- l'API mène elle-même la connexion OIDC avec le fournisseur d'identité : elle échange le code et vérifie le jeton
  d'identité, puis jette les jetons du fournisseur sans les garder (ADR 0029) ;
- seuls les connecteurs reçoivent la clé de chiffrement des jetons, et ils ne renvoient jamais de jeton.

Raisons qui ont tranché :
- **Sécurité** : un seul service peut déchiffrer les jetons délégués.
- **Besoins d'exécution différents** : un planificateur, mais plusieurs workers si la charge augmente.
- **Cohérence** : la base partagée garde les clés étrangères de l'ADR 0002. La suppression d'un compte reste une
  seule transaction.

Options écartées, pour ce projet :
- **Monolithe** : l'alternative la plus simple, mais il ne sépare ni le worker ni l'accès aux jetons.
- **2 services** : lancer plusieurs workers lancerait aussi plusieurs planificateurs, qui interrogeraient chaque
  service tiers en double.
- **3 services** : le moins de travail supplémentaire, mais deux services manipuleraient les jetons.
- **5 services** : un service de comptes ajoute un appel à chaque requête, pour un gain faible à notre échelle.
- **Un schéma par service** : les droits par table limitent déjà les accès, sans perdre les clés étrangères.
- **Une base par service** : la cohérence à coder et quatre sauvegardes ne tiennent pas dans nos délais.

### Preuve

PoC à deux services, `comptes` et `workflows` (`spikes/microservices/POC.md`), lancé trois fois par mode le 03/12 :

| Test | Base partagée | Base par service |
| ---- | ------------- | ---------------- |
| Supprimer un utilisateur | ses workflows disparaissent | ses workflows disparaissent |
| Désactiver un utilisateur | lancement refusé | lancement refusé |
| Supprimer pendant que `workflows` est arrêté | supprimé, 0 workflow restant | refusé (502), 1 workflow restant |
| Arrêter la base (celle de `workflows` si séparée) | les deux services touchés | seul `workflows` touché |
| Lire les jetons sans en avoir le droit | refusé par PostgreSQL | non testé |
| Conteneurs et mémoire | 3 conteneurs, 33 à 42 Mio | 4 conteneurs, 55 à 57 Mio |

Le PoC appuie le choix de la base partagée et des rôles. Il ne prouve pas le découpage en quatre services, et l'option
« un schéma par service » n'a pas été testée : ces deux points reposent sur les arguments ci-dessus.

## Conséquences

- **Positives :**
  - une faille dans l'API ou le worker ne donne pas à elle seule accès à la clé des jetons ;
  - on peut ajouter des workers sans multiplier le polling ;
  - une seule base à sauvegarder, et des suppressions garanties par les clés étrangères.
- **Négatives :**
  - **services couplés par le schéma** : une migration peut toucher plusieurs services, qui ne se déploient donc pas
    tous indépendamment. Les migrations restent au même endroit, une par PR, relues par les zones concernées.
  - **point de panne commun** : si la base s'arrête, les quatre services sont dégradés. SYS-HEALTH doit le signaler.
  - **panne réseau interne** : si les connecteurs s'arrêtent, plus aucune Action ni REAction ne fonctionne. Les appels
    ont un délai maximal, et l'échec suit la sémantique de l'ADR 0013. Après un délai dépassé, une REAction a pu
    aboutir quand même.
  - **isolation partielle** : un attaquant dans l'API ou le worker peut encore demander une opération aux connecteurs.
    Il ne récupère pas les jetons, mais peut agir à travers eux.
  - **plus de travail que le plan** : deux images étaient prévues (#34). Nous gardons un seul module Go, avec un
    exécutable par service, pour partager l'outillage.
- **Neutres :**
  - le script d'init crée un rôle par service, plus `area_migrator` pour les migrations (ADR 0014), au lieu d'un
    utilisateur applicatif unique (ADR 0002, #28) ;
  - l'API interne des connecteurs est décrite dans un contrat séparé de l'API publique,
    `server/contracts/connectors.yaml` (ADR 0011) ;
  - l'authentification des appels internes est tranchée par l'ADR 0022 : un jeton par service appelant, et les
    appelants permis de chaque opération déclarés dans le contrat interne ;
  - si le planificateur est lancé deux fois par erreur, les contraintes `UNIQUE` de l'ADR 0010 refusent les doublons.
