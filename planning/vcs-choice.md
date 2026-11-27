# Gestion de versions : pourquoi git

Livrable M1 : « les outils choisis par l'équipe », avec des choix « professionnellement justifiés » (`area-project.pdf`, jalon M1).

Ce document sépare ce qui nous est **imposé** de ce que nous **choisissons**. Un choix imposé ne se justifie pas par des critères, il se constate.

## Trois niveaux à ne pas confondre

| Niveau | Question | Statut |
|---|---|---|
| Système de gestion de versions | Quel outil enregistre l'historique ? | git, **imposé de fait** par la forge fournie |
| Forge | Où vit le dépôt partagé, avec revue, CI et suivi ? | GitHub, **imposé** par l'école |
| Usage | Comment s'en sert-on à quatre ? | **choisi** par l'équipe, en partie fixé (voir plus bas) |

## Contraintes imposées

- L'école fournit le dépôt sur GitHub, dans l'organisation `EpitechPGE3-2026`. Le rendu est évalué sur ce dépôt.
- GitHub n'héberge que des dépôts git. Choisir un autre système de versions voudrait dire tenir un second dépôt à côté de celui qui est évalué.

La vraie marge de choix se situe donc sur l'**usage**. Comparer git aux alternatives reste utile pour une autre raison : savoir ce qu'on aurait perdu ou gagné, et pouvoir en parler en soutenance.

## Critères

| Critère | Ce qu'on regarde |
|---|---|
| Contrainte de l'école | Compatible avec le dépôt GitHub fourni et évalué |
| Intégration | CI sur chaque PR (exigée dès M2), outil de gestion de projet, revue de code |
| Travail en parallèle à quatre | Branches légères, worktrees, merge et rebase |
| Modèle distribué ou centralisé | Travail hors ligne, pas de point unique de panne |
| Fichiers binaires | APK, images : faut-il un mécanisme dédié ? |
| Sécurité | Protection de `main`, revue obligatoire, commits signés, détection de secrets |
| Maîtrise dans l'équipe | Ce que les quatre membres savent déjà faire |

## Alternatives au système de versions

| | git | Mercurial | Subversion | Perforce (Helix Core) | Jujutsu |
|---|---|---|---|---|---|
| Modèle | distribué | distribué | centralisé | centralisé | distribué, s'appuie sur un dépôt git |
| Compatible avec le dépôt GitHub fourni | oui | non (dépôt séparé) | non | non | **oui** |
| Branches | légères, locales | légères (bookmarks) | copies de dossiers sur le serveur | streams sur le serveur | légères |
| Hors ligne | commit, branche, historique | idem | lecture seule, pas de commit | pas de commit | idem git |
| Binaires volumineux | faible sans Git LFS | faible | bon | très bon, verrouillage de fichiers | comme git |
| Écosystème (forges, CI, outils) | dominant | réduit : Bitbucket l'a abandonné en 2020 | en recul | industrie du jeu vidéo, licence propriétaire | jeune, versions encore 0.x |

Alternatives écartées **pour ce projet** :

- **Subversion** : le modèle centralisé interdit de commiter hors ligne, et les branches sont des copies côté serveur. Pour quatre personnes qui travaillent en parallèle sur des branches courtes, c'est plus lourd sans rien apporter. Son point fort, la gestion des gros binaires, ne nous concerne pas (voir plus bas).
- **Mercurial** : sur le fond, il est très proche de git, avec une interface en ligne de commande souvent jugée plus cohérente. Il imposerait un dépôt hors de GitHub, donc hors de l'évaluation, et son écosystème d'hébergement s'est fortement réduit.
- **Perforce** : il sert à gérer des dépôts énormes, pleins de binaires, avec verrouillage de fichiers. Ce n'est pas notre besoin, et sa licence est propriétaire.
- **Jujutsu** : ce n'est pas vraiment une alternative, puisqu'il lit et écrit un dépôt git. Un membre peut l'utiliser seul sans rien changer pour les autres. On ne l'impose pas à l'équipe : l'outil est encore jeune et en version 0.x, et le savoir-faire commun est sur git.

## Alternatives de forge

| | GitHub | GitLab | Bitbucket | Forgejo / Gitea |
|---|---|---|---|---|
| Imposé par l'école | oui | non | non | non |
| CI intégrée | GitHub Actions | GitLab CI | Bitbucket Pipelines | Forgejo Actions (proche de GitHub Actions) |
| Suivi de projet | Issues, Projects, Milestones | Issues, Boards, Milestones | via Jira | Issues, Projects basiques |
| Auto-hébergement | non | possible | non | oui, c'est son principe |

GitHub n'est pas un choix de notre part. On en dépend pourtant : GitHub Project, l'outil de gestion de projet, n'existe qu'avec cette forge, et la CI du M2 passera par GitHub Actions.

## Usage choisi par l'équipe

Ce qui est déjà fixé dans nos conventions et appliqué sur ce dépôt :

- **Branches** : jamais de commit direct sur `main`. Une tâche = une branche nommée `<type>/<slug>` (par exemple `docs/vcs`).
- **Commits** : Conventional Commits en anglais, `type(zone): description`.
- **Pull requests** : petites, une seule préoccupation, rattachées à une issue, avec un modèle de description (`.github/pull_request_template.md`). Relue par un autre membre que l'auteur avant le merge.
- **Rebase** sur `origin/main` avant de demander la revue. `git push --force-with-lease` uniquement sur sa propre branche.
- **Worktrees** : un par session de travail quand plusieurs tâches avancent en parallèle sur une même machine.
- **Labels** `type:*` et `zone:*`, milestones par jalon.

Ce qui reste à décider :

- **Stratégie de merge** : squash ou merge commit. Le dépôt autorise aujourd'hui les trois modes (merge, squash, rebase).
- **Protection de `main`** : l'API ne renvoie aucune règle de protection de branche. Soit il n'y en a pas, soit nos droits ne permettent pas de la lire. Il faut vérifier, puis rendre obligatoires une revue approuvée et la CI au vert, dès que la CI existe.
- **Commits signés** : optionnels pour l'instant.

## Binaires : pas de Git LFS

L'APK et les images Docker sont des **produits du build**, pas des sources. On ne les versionne pas :

- l'APK est produit par Docker Compose ;
- s'il est publié, c'est comme artefact de release ou de CI, pas comme fichier du dépôt.

Les seuls binaires versionnés sont les PDF du sujet et, plus tard, quelques images d'interface : leur volume ne justifie pas Git LFS. On réexaminera ce point si un dossier d'assets dépasse quelques dizaines de mégaoctets.

## Maîtrise dans l'équipe

Les quatre membres commitent déjà sur ce dépôt, et le cycle branche → PR → revue → merge tourne depuis le début du projet (7 PR mergées au 27/11/2026). git ne nous coûte donc rien à prendre en main.

Le rebase, la résolution de conflits et l'usage de `--force-with-lease` sont moins homogènes d'un membre à l'autre (voir l'inconvénient 1).

## Inconvénients acceptés

1. **Le rebase et la réécriture d'historique sont piégeux.** Un `push --force` mal placé efface le travail d'un autre membre.
   On vit avec ainsi :
   - `--force-with-lease`, et seulement sur sa propre branche ;
   - jamais sur `main` ;
   - protection de `main` à activer ;
   - en cas d'erreur, le reflog local et la copie distante de chacun permettent de retrouver les commits.
2. **Dépendance à GitHub.** L'historique git est portable : un `git clone --mirror` suffit pour le déplacer. Les issues, les discussions de PR, le Project et la CI ne le sont pas.
   On l'accepte parce que la forge est imposée. Les décisions importantes vivent dans le dépôt (ADR, `planning/`, `decision/`) et pas seulement dans les commentaires de PR.
3. **git gère mal les gros binaires.** On l'accepte en ne versionnant pas les artefacts de build (voir plus haut).
4. **Un secret commité reste dans l'historique**, même après sa suppression du fichier.
   On l'évite en amont : secrets uniquement par variables d'environnement, `.env` non versionné, `.env.example` avec des valeurs factices. Un scan de l'historique est à ajouter à la CI (voir SYS-SECRETS dans le MoSCoW).
   Si une fuite se produit malgré tout, on révoque le secret : réécrire l'historique ne suffit pas, le secret a déjà été publié.

## Décision

**git** comme système de gestion de versions et **GitHub** comme forge : les deux sont imposés par le dépôt fourni, et aucune alternative ne justifierait un second dépôt.

Notre vraie décision porte sur l'**usage** décrit plus haut. La stratégie de merge et la protection de `main` restent à trancher.

Ces choix seront revus si l'école autorise un autre hébergement, ou si un besoin de gros binaires versionnés apparaît.
