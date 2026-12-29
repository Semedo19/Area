# ENG-ADR : décisions d'architecture

« Laissez les raisons des choix d'architecture importants, pas un roman. »

Les ADR sont dans `docs/adr/`, numérotés à partir de `0001`. Tickets : #114 (statuts, page), #120 (répétition).

## 1. Critères et où les observer

| Critère du sujet | Où l'observer | État |
| ---------------- | ------------- | ---- |
| Au moins trois ADR significatifs, dont un sur le moteur de workflow, chacun disant pourquoi il mérite un ADR | 32 ADR mergés, dont 30 acceptés (§3). Moteur de workflow : 0007 (modèle et validation), 0009 (valeur manquante), 0010 (exécution des hooks), 0013 (échec d'un nœud). Chacun a sa ligne « Pourquoi un ADR » en tête | fait |
| Chacun donne le contexte, de vraies alternatives, la décision et les conséquences acceptées | les parties « Contexte », « Options envisagées », « Décision » et « Conséquences » de chaque ADR ; chaque ADR a au moins une conséquence négative | fait |
| Les alternatives sont rejetées pour ce projet, pas déclarées mauvaises en général | « Options écartées, pour ce projet » dans la décision (tableau « Écarté, et pourquoi » pour l'ADR 0013) | fait |
| Les ADR sont datés, ont un statut, et une décision remplacée pointe vers la suivante | chaque ADR : « Date », « Statut » avec la date de la demande de relecture et la PR (la date du merge pour les 26 ADR acceptés par cette page) ; les renvois dans la ligne de statut (§2) | fait |
| Chaque membre peut dire à quoi ressemblerait le produit avec une option rejetée choisie par l'évaluateur | répétition #120, le 11/01 | à faire |

Vérification faite le 23/12/2026 sur les 28 ADR de `main`, puis sur l'ADR 0030 le 27/12, les ADR 0031 et 0032 le 28/12
et l'ADR 0034 le 29/12 : chacun a la ligne « Pourquoi un ADR », les parties « Contexte », « Options envisagées » et
« Décision », et au moins une conséquence négative.

## 2. Règles

- **Statut.** Un ADR est accepté quand sa PR est mergée avec l'approbation d'un autre membre : c'est la validation
  de l'équipe. Sa PR l'écrit donc déjà « Accepté le <date de la demande de relecture> (#N) », et met à jour l'index
  et les totaux de cette page : changer le statut après l'approbation l'annulerait, et le faire après le merge
  demanderait une seconde PR. Une PR refusée n'est pas mergée, son ADR n'est donc jamais accepté par erreur. Les 26
  ADR acceptés par cette page portent la date de leur merge, retrouvée dans l'historique. Un ADR qui en remplace un
  autre passe l'ancien en « Remplacé par NNNN » ; l'ancien n'est jamais supprimé.
- **Décideurs.** La ligne « à valider par… » liste les membres sollicités en relecture à la rédaction. Une
  approbation suffit pour l'acceptation : tous les membres cités n'ont pas forcément approuvé la PR.
- **Renvois.** Un ADR qui modifie, précise ou complète un ADR plus ancien ajoute le renvoi dans la ligne de statut de
  l'ancien, dans la même PR, et corrige les passages devenus faux. On cite un ADR par son numéro, jamais par son
  ticket.
- **Coût.** Une décision sans conséquence négative acceptée n'est pas une décision : chaque ADR en a au moins une.
- **Conditions écrites dans l'ADR.** Un ADR qui fixe lui-même ce qui doit être montré ou tranché avant son
  acceptation reste « Proposé » après le merge, jusqu'à ce que ce soit fait. Deux sont dans ce cas :
  - **0010** : un point reste à montrer, le rejeu après la suppression de la tâche River (#281), et son passage en
    « Accepté » se décide en équipe. La forme canonique des paramètres est montrée depuis #219 ;
  - **0028** : l'hébergeur, le TLS et le nom de domaine, les secrets de production et la clé de signature de l'APK
    pour la CI restent à trancher, suivis dans #113.

Aucun ADR n'est remplacé en entier aujourd'hui. Les décisions changées en partie le sont par des renvois, par exemple
l'ADR 0004 corrigé par l'ADR 0024 sur le HTTP en clair. L'ADR 0025 (identité visuelle, pas encore mergé) remplacera la
partie « couleurs » de l'ADR 0021.

## 3. Index

| ADR | Décision | Statut | PR |
| --- | -------- | ------ | -- |
| [0001](../adr/0001-backend-stack.md) | Langage du serveur d'application | Accepté le 2026-11-30 | PR #59 du dépôt de rendu |
| [0002](../adr/0002-persistence.md) | Base de données du serveur d'application | Accepté le 2026-11-30 | PR #61 du dépôt de rendu |
| [0003](../adr/0003-web-stack.md) | Framework du client web | Accepté le 2026-11-30 | PR #62 du dépôt de rendu |
| [0004](../adr/0004-mobile-stack.md) | Framework du client mobile Android | Accepté le 2026-11-30 | PR #58 du dépôt de rendu |
| [0005](../adr/0005-microservices.md) | Découpage du serveur en microservices et accès à la base | Accepté le 2026-12-04 | #139 |
| [0006](../adr/0006-api-contract.md) | Contrat API et génération du code | Accepté le 2026-12-04 | #140 |
| [0007](../adr/0007-workflow-model.md) | Modèle de workflow et validation à l'enregistrement | Accepté le 2026-12-05 | #141 |
| [0008](../adr/0008-auth-sessions-and-delegated-tokens.md) | Sessions, liaison OIDC et cycle de vie des jetons délégués | Accepté le 2026-12-05 | #142 |
| [0009](../adr/0009-missing-key-path-value.md) | Valeur manquante à l'exécution d'un key path | Accepté le 2026-12-07 | #143 |
| [0010](../adr/0010-hooks-execution.md) | Exécution des hooks : file de travail et déduplication des événements | Proposé, mergé le 2026-12-07 | #144 |
| [0011](../adr/0011-monorepo-layout-and-tooling.md) | Arborescence du monorepo, lint, format et tests par zone | Accepté le 2026-12-07 | #145 |
| [0012](../adr/0012-about-json-schema-and-versioning.md) | Schéma de `about.json` et politique de version | Accepté le 2026-12-07 | #147 |
| [0013](../adr/0013-node-failure-semantics.md) | Échec d'un nœud en cours de run : nouvel essai, arrêt et rejeu | Accepté le 2026-12-07 | #150 |
| [0014](../adr/0014-database-roles-and-grants.md) | Compte des migrations et droits des services en base | Accepté le 2026-12-07 | #154 |
| [0015](../adr/0015-server-router-logs-and-config.md) | Routeur, journalisation et configuration du serveur | Accepté le 2026-12-08 | #161 |
| [0016](../adr/0016-oauth2-link-completed-by-the-client.md) | Liaison OAuth2 d'un service terminée par le client, avec sa session | Accepté le 2026-12-08 | #163 |
| [0017](../adr/0017-database-driver-and-migrations.md) | Pilote PostgreSQL, outil de migration et lancement des migrations | Accepté le 2026-12-08 | #162 |
| [0018](../adr/0018-browsable-api-interface.md) | Interface navigable de l'API : Swagger UI embarqué dans le serveur | Accepté le 2026-12-09 | #175 |
| [0019](../adr/0019-mvp-services-github-oauth-app-and-discord-bot.md) | Services du MVP : OAuth App GitHub limitée à `public_repo`, bot Discord commun | Accepté le 2026-12-09 | #180 |
| [0020](../adr/0020-password-hashing-argon2id.md) | Hachage des mots de passe : Argon2id, paramètres de l'OWASP | Accepté le 2026-12-11 | #189 |
| [0021](../adr/0021-web-ui-angular-material.md) | Composants et thème du client web : Angular Material | Accepté le 2026-12-13 | #195 |
| [0022](../adr/0022-connectors-internal-api-caller-tokens.md) | Appels internes aux connecteurs : un jeton par service appelant | Accepté le 2026-12-11 | #206 |
| [0023](../adr/0023-workflow-validation-by-the-connectors.md) | Validation d'un workflow contre le catalogue : par les connecteurs, à la demande de l'API | Accepté le 2026-12-12 | #218 |
| [0024](../adr/0024-mobile-cleartext-http-local-addresses-only.md) | Client mobile : `http://` seulement vers une adresse locale | Accepté le 2026-12-14 | #237 |
| [0026](../adr/0026-health-endpoint.md) | Endpoint de santé : une vérification par dépendance, bornée dans le temps | Accepté le 2026-12-17 | #256 |
| [0027](../adr/0027-delegated-tokens-encrypted-aes-gcm.md) | Jetons délégués chiffrés au repos : AES-256-GCM, clé dans l'environnement des connecteurs | Accepté le 2026-12-17 | #263 |
| [0028](../adr/0028-continuous-deployment.md) | Déploiement continu : une VM Docker Compose, images GHCR, à chaque merge vert | Proposé, mergé le 2026-12-22 | #265 |
| [0029](../adr/0029-oidc-login-completed-by-the-bound-client.md) | Connexion OIDC terminée par le client qui l'a lancée | Accepté le 2026-12-22 | #279 |
| [0030](../adr/0030-account-confirmation-by-email.md) | Confirmation d'un compte par un lien envoyé par e-mail | Accepté le 2026-12-26 | #289 |
| [0031](../adr/0031-token-key-rotation-by-a-command.md) | Rotation de la clé des jetons par une commande des connecteurs, avec deux clés pendant la rotation | Accepté le 2026-12-28 | #295 |
| [0032](../adr/0032-attempt-limits-per-address-and-email.md) | Limite des tentatives par adresse du client et par e-mail visé | Accepté le 2026-12-28 | #296 |
| [0034](../adr/0034-oidc-identity-linked-from-the-account.md) | Rattachement d'une identité OIDC à un compte existant, avec sa session et son mot de passe | Accepté le 2026-12-29 | #306 |

Les quatre premiers ont été mergés dans le dépôt de rendu, avant que le travail passe sur `Semedo19/Area` : leurs
numéros de PR sont ceux de ce dépôt.

Pas encore sur `main`, donc encore « Proposé » : 0025 (identité visuelle, branche `feat/web-visual-identity`).
